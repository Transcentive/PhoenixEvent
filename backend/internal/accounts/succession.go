package accounts

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Transcentive/PhoenixEvent/backend/internal/email"
)

// Filling a vacant Station Chair seat (5D.3), at the owner's rulings of
// December 3, 2026:
//
//   - The officer who may appoint (the event board, 7B.6) offers the seat in
//     PhoenixEvent to the station's members, one at a time: the next is
//     offered only after a refusal.
//   - Once every station member has declined, the seat opens to the event's
//     other participants: the officer offers it to one at a time, and
//     participants may also volunteer, the officer appointing one of them.
//   - At any time the station's members may elect a chair among themselves:
//     an officer or a station member records the result of an election held
//     in person, or the members vote in PhoenixEvent.
//
// The details of the vote are Proposed: a station member or an officer starts
// it; each member casts one vote and may change it until it closes; whoever
// started it, or an officer, closes it; the most votes wins; a tie elects no
// one.

// ChairOffer is one offer of the seat, or one participant volunteering.
type ChairOffer struct {
	ID         string     `json:"id"`
	PersonID   string     `json:"person_id"`
	Name       string     `json:"name"`
	Kind       string     `json:"kind"`
	Status     string     `json:"status"`
	MadeAt     time.Time  `json:"made_at"`
	AnsweredAt *time.Time `json:"answered_at"`
}

// SuccessionMember is a station member and where they stand on the offer.
type SuccessionMember struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Declined bool   `json:"declined"`
	Offered  bool   `json:"offered"`
}

// Tally is a candidate's votes.
type Tally struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Votes int    `json:"votes"`
}

// ChairElection is the vote among the station's members.
type ChairElection struct {
	ID        string    `json:"id"`
	StartedBy string    `json:"started_by"`
	StartedAt time.Time `json:"started_at"`
	Voted     int       `json:"voted"`
	Tally     []Tally   `json:"tally"`
	MyVote    *string   `json:"my_vote"`
	CanClose  bool      `json:"can_close"`
}

// Succession is the vacant seat and what the person asking may do.
type Succession struct {
	// Phase: "members" while a station member has yet to decline;
	// "participants" once every one has.
	Phase    string             `json:"phase"`
	Members  []SuccessionMember `json:"members"`
	Offers   []ChairOffer       `json:"offers"`
	Pending  *ChairOffer        `json:"pending"`
	MyOffer  *ChairOffer        `json:"my_offer"`
	Election *ChairElection     `json:"election"`
	// Officer: on the event board. OfferTo: whom the officer may offer the
	// seat now. Volunteers: participants asking for the seat.
	Officer       bool         `json:"officer"`
	OfferTo       []Candidate  `json:"offer_to"`
	Volunteers    []ChairOffer `json:"volunteers"`
	CanVolunteer  bool         `json:"can_volunteer"`
	Volunteered   bool         `json:"volunteered"`
	CanRecord     bool         `json:"can_record"`
	CanStartVote  bool         `json:"can_start_vote"`
	CanVote       bool         `json:"can_vote"`
	StationMember bool         `json:"station_member"`
}

// joinAsChair gives a new chair from outside the station a spot, when one is
// open.
func joinAsChair(ctx context.Context, tx pgx.Tx, org *Organization, stationID, person, actorID string, capacity, taken int) error {
	if taken >= capacity {
		return FieldErrors{{"person", "Every spot in this station is taken. Raise its capacity first."}}
	}
	_, err := tx.Exec(ctx, `INSERT INTO station_members (station_id, organization_id, account_id, added_by) VALUES ($1, $2, $3, $4)`,
		stationID, org.ID, person, actorID)
	return err
}

// vacancy is a locked vacant seat.
type vacancy struct {
	capacity, taken int
	name            string
	since           time.Time
	members         []string
	declined        map[string]bool
}

func (s *Service) lockVacancy(ctx context.Context, tx pgx.Tx, org *Organization, eventID, stationID string) (*vacancy, error) {
	capacity, taken, chair, name, err := lockStation(ctx, tx, org, eventID, stationID)
	if err != nil {
		return nil, err
	}
	if chair != nil {
		return nil, FieldErrors{{"person", "This station has a Station Chair."}}
	}
	v := &vacancy{capacity: capacity, taken: taken, name: name, declined: map[string]bool{}}
	if err := tx.QueryRow(ctx, `SELECT coalesce(chair_vacated_at, created_at) FROM stations WHERE id::text = $1`, stationID).Scan(&v.since); err != nil {
		return nil, err
	}
	if err := v.load(ctx, tx, stationID); err != nil {
		return nil, err
	}
	return v, nil
}

func (v *vacancy) load(ctx context.Context, db execQuerier, stationID string) error {
	rows, err := db.Query(ctx, `SELECT account_id::text FROM station_members WHERE station_id::text = $1 ORDER BY joined_at`, stationID)
	if err != nil {
		return err
	}
	if v.members, err = pgx.CollectRows(rows, pgx.RowTo[string]); err != nil {
		return err
	}
	rows, err = db.Query(ctx, `
		SELECT account_id::text FROM station_chair_offers
		WHERE station_id::text = $1 AND kind = 'offer' AND status = 'declined' AND made_at >= $2`, stationID, v.since)
	if err != nil {
		return err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return err
	}
	for _, id := range ids {
		v.declined[id] = true
	}
	return nil
}

// open: every station member has declined, so the event's other
// participants are considered.
func (v *vacancy) open() bool {
	for _, m := range v.members {
		if !v.declined[m] {
			return false
		}
	}
	return true
}

// fillChair seats the new chair, closes the offers and volunteers still
// waiting and any open vote, and records it.
func (s *Service) fillChair(ctx context.Context, tx pgx.Tx, org *Organization, actorID, eventID, stationID, person, how string, v *vacancy, keepElection string) error {
	if !slices.Contains(v.members, person) {
		if err := joinAsChair(ctx, tx, org, stationID, person, actorID, v.capacity, v.taken); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(ctx, `UPDATE stations SET chair_account_id = $1, chair_vacated_at = NULL WHERE id::text = $2`, person, stationID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `
		UPDATE station_chair_offers SET status = CASE WHEN account_id::text = $2 THEN 'accepted' ELSE 'closed' END, answered_at = now()
		WHERE station_id::text = $1 AND status = 'pending'`, stationID, person); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `
		UPDATE station_chair_elections SET status = 'cancelled', closed_by = $2, closed_at = now()
		WHERE station_id::text = $1 AND status = 'open' AND id::text <> $3`, stationID, actorID, keepElection); err != nil {
		return err
	}
	return audit(ctx, tx, org.ID, actorID, "station.chair_filled", map[string]any{
		"event": eventID, "station": stationID, "person": person, "how": how,
	})
}

// tellNewChair emails the new chair.
func (s *Service) tellNewChair(ctx context.Context, org *Organization, eventID, stationID, stationName, person string) error {
	e, err := s.event(ctx, s.db, org, eventID)
	if err != nil {
		return err
	}
	p, err := s.GetProfile(ctx, org, person)
	if err != nil {
		return err
	}
	return s.mail.Send(ctx, email.Message{
		To:      p.Email,
		Subject: "You are Station Chair of " + stationName + " at " + e.Name,
		Text: "You are now Station Chair of " + stationName + ", " + e.Name + ", " + org.Name + ".\n\n" +
			"See the station at " + s.site.OrgURL(org.Slug) + "events/" + e.ID + "/stations/" + stationID + "\n",
	})
}

// isOfficer: on the event board, which appoints Station Chairs (7B.6).
func isOfficer(ctx context.Context, db execQuerier, eventID, accountID string) (bool, error) {
	return onEventBoard(ctx, db, eventID, accountID)
}

// GetSuccession is the vacant seat for the Station page and roster.
func (s *Service) GetSuccession(ctx context.Context, org *Organization, actorID, eventID, stationID string) (*Succession, error) {
	if _, err := s.event(ctx, s.db, org, eventID); err != nil {
		return nil, err
	}
	var chair *string
	var since time.Time
	err := s.db.QueryRow(ctx, `
		SELECT chair_account_id::text, coalesce(chair_vacated_at, created_at) FROM stations
		WHERE organization_id = $1 AND event_id::text = $2 AND id::text = $3`, org.ID, eventID, stationID).Scan(&chair, &since)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if chair != nil {
		return nil, ErrNotFound
	}
	v := &vacancy{since: since, declined: map[string]bool{}}
	if err := v.load(ctx, s.db, stationID); err != nil {
		return nil, err
	}
	out := &Succession{Phase: "members", Members: []SuccessionMember{}, Offers: []ChairOffer{}, Volunteers: []ChairOffer{}}
	if v.open() {
		out.Phase = "participants"
	}
	if out.Officer, err = isOfficer(ctx, s.db, eventID, actorID); err != nil {
		return nil, err
	}
	participant, err := isParticipant(ctx, s.db, eventID, actorID)
	if err != nil {
		return nil, err
	}
	out.StationMember = slices.Contains(v.members, actorID)
	if !out.Officer && !participant {
		return nil, ErrNotFound
	}
	name := func(id string) (string, error) {
		p, err := s.GetProfile(ctx, org, id)
		if err != nil {
			return "", err
		}
		return p.Name, nil
	}
	rows, err := s.db.Query(ctx, `
		SELECT id::text, account_id::text, kind, status, made_at, answered_at FROM station_chair_offers
		WHERE station_id::text = $1 AND made_at >= $2 ORDER BY made_at`, stationID, since)
	if err != nil {
		return nil, err
	}
	offers, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (ChairOffer, error) {
		var o ChairOffer
		return o, r.Scan(&o.ID, &o.PersonID, &o.Kind, &o.Status, &o.MadeAt, &o.AnsweredAt)
	})
	if err != nil {
		return nil, err
	}
	for i := range offers {
		o := &offers[i]
		if o.Name, err = name(o.PersonID); err != nil {
			return nil, err
		}
		if o.Kind == "volunteer" {
			if o.Status == "pending" {
				out.Volunteers = append(out.Volunteers, *o)
				if o.PersonID == actorID {
					out.Volunteered = true
				}
			}
			continue
		}
		if o.Status == "pending" {
			out.Pending = o
			if o.PersonID == actorID {
				out.MyOffer = o
			}
		}
		if out.Officer {
			out.Offers = append(out.Offers, *o)
		}
	}
	for _, m := range v.members {
		n, err := name(m)
		if err != nil {
			return nil, err
		}
		out.Members = append(out.Members, SuccessionMember{ID: m, Name: n, Declined: v.declined[m], Offered: out.Pending != nil && out.Pending.PersonID == m})
	}
	if out.Officer && out.Pending == nil {
		if out.Phase == "members" {
			for _, m := range out.Members {
				if !m.Declined {
					out.OfferTo = append(out.OfferTo, Candidate{ID: m.ID, Name: m.Name})
				}
			}
		} else {
			list, err := s.participantsNotIn(ctx, org, eventID, stationID)
			if err != nil {
				return nil, err
			}
			for _, c := range list {
				if !v.declined[c.ID] {
					out.OfferTo = append(out.OfferTo, c)
				}
			}
		}
	}
	out.CanVolunteer = out.Phase == "participants" && participant && !out.StationMember && !out.Volunteered && !v.declined[actorID]
	out.CanRecord = len(v.members) > 0 && (out.Officer || out.StationMember)
	var el ChairElection
	var starter string
	err = s.db.QueryRow(ctx, `SELECT id::text, started_by::text, started_at FROM station_chair_elections WHERE station_id::text = $1 AND status = 'open'`,
		stationID).Scan(&el.ID, &starter, &el.StartedAt)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		out.CanStartVote = out.CanRecord
	case err != nil:
		return nil, err
	default:
		if el.StartedBy, err = name(starter); err != nil {
			return nil, err
		}
		el.CanClose = out.Officer || starter == actorID
		tally := map[string]int{}
		rows, err := s.db.Query(ctx, `SELECT voter::text, candidate::text FROM station_chair_votes WHERE election_id::text = $1`, el.ID)
		if err != nil {
			return nil, err
		}
		type vote struct{ voter, candidate string }
		votes, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (vote, error) {
			var x vote
			return x, r.Scan(&x.voter, &x.candidate)
		})
		if err != nil {
			return nil, err
		}
		for _, x := range votes {
			if !slices.Contains(v.members, x.voter) {
				continue
			}
			tally[x.candidate]++
			el.Voted++
			if x.voter == actorID {
				c := x.candidate
				el.MyVote = &c
			}
		}
		for _, m := range out.Members {
			el.Tally = append(el.Tally, Tally{ID: m.ID, Name: m.Name, Votes: tally[m.ID]})
		}
		out.Election = &el
		out.CanVote = out.StationMember
	}
	return out, nil
}

// OfferStationChair: the officer offers the seat to one person.
func (s *Service) OfferStationChair(ctx context.Context, org *Organization, actorID, eventID, stationID, personID string) error {
	if ok, err := isOfficer(ctx, s.db, eventID, actorID); err != nil || !ok {
		return orForbidden(err)
	}
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	v, err := s.lockVacancy(ctx, tx, org, eventID, stationID)
	if err != nil {
		return err
	}
	var waiting bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM station_chair_offers WHERE station_id::text = $1 AND kind = 'offer' AND status = 'pending')`,
		stationID).Scan(&waiting); err != nil {
		return err
	}
	if waiting {
		return FieldErrors{{"person", "An offer is waiting for an answer. The next person is offered the seat after a refusal."}}
	}
	if v.declined[personID] {
		return FieldErrors{{"person", "This person declined the seat."}}
	}
	if !slices.Contains(v.members, personID) {
		if !v.open() {
			return FieldErrors{{"person", "The station's members are offered the seat first. Offer it to a station member."}}
		}
		if ok, err := isParticipant(ctx, tx, eventID, personID); err != nil {
			return err
		} else if !ok {
			return FieldErrors{{"person", "Choose a participant of the event."}}
		}
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO station_chair_offers (organization_id, station_id, account_id, kind, status, made_by)
		VALUES ($1, $2, $3, 'offer', 'pending', $4)`, org.ID, stationID, personID, actorID); err != nil {
		return err
	}
	if err := audit(ctx, tx, org.ID, actorID, "station.chair_offered", map[string]any{"event": eventID, "station": stationID, "person": personID}); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	e, err := s.event(ctx, s.db, org, eventID)
	if err != nil {
		return err
	}
	p, err := s.GetProfile(ctx, org, personID)
	if err != nil {
		return err
	}
	return s.mail.Send(ctx, email.Message{
		To:      p.Email,
		Subject: "You are offered the Station Chair of " + v.name + " at " + e.Name,
		Text: "The event board of " + e.Name + ", " + org.Name + ", offers you the seat of Station Chair of " + v.name + ".\n\n" +
			"Accept or decline it on the station's page: " + s.site.OrgURL(org.Slug) + "events/" + e.ID + "/stations/" + stationID + "\n",
	})
}

// WithdrawChairOffer: the officer withdraws the offer waiting for an answer.
func (s *Service) WithdrawChairOffer(ctx context.Context, org *Organization, actorID, eventID, stationID string) error {
	if ok, err := isOfficer(ctx, s.db, eventID, actorID); err != nil || !ok {
		return orForbidden(err)
	}
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err := s.lockVacancy(ctx, tx, org, eventID, stationID); err != nil {
		return err
	}
	tag, err := tx.Exec(ctx, `UPDATE station_chair_offers SET status = 'withdrawn', answered_at = now()
		WHERE station_id::text = $1 AND kind = 'offer' AND status = 'pending'`, stationID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	if err := audit(ctx, tx, org.ID, actorID, "station.chair_offer_withdrawn", map[string]any{"event": eventID, "station": stationID}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// AnswerChairOffer: the person offered the seat accepts or declines it.
func (s *Service) AnswerChairOffer(ctx context.Context, org *Organization, actorID, eventID, stationID string, accept bool) error {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	v, err := s.lockVacancy(ctx, tx, org, eventID, stationID)
	if err != nil {
		return err
	}
	var id string
	err = tx.QueryRow(ctx, `SELECT id::text FROM station_chair_offers WHERE station_id::text = $1 AND kind = 'offer' AND status = 'pending' AND account_id::text = $2`,
		stationID, actorID).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if !accept {
		if _, err := tx.Exec(ctx, `UPDATE station_chair_offers SET status = 'declined', answered_at = now() WHERE id::text = $1`, id); err != nil {
			return err
		}
		if err := audit(ctx, tx, org.ID, actorID, "station.chair_declined", map[string]any{"event": eventID, "station": stationID}); err != nil {
			return err
		}
		return tx.Commit(ctx)
	}
	if err := s.fillChair(ctx, tx, org, actorID, eventID, stationID, actorID, "offer accepted", v, ""); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	return s.tellNewChair(ctx, org, eventID, stationID, v.name, actorID)
}

// VolunteerForChair: once every station member has declined, a participant
// of the event asks for the seat; WithdrawVolunteer takes it back.
func (s *Service) VolunteerForChair(ctx context.Context, org *Organization, actorID, eventID, stationID string) error {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	v, err := s.lockVacancy(ctx, tx, org, eventID, stationID)
	if err != nil {
		return err
	}
	if !v.open() || slices.Contains(v.members, actorID) || v.declined[actorID] {
		return FieldErrors{{"person", "The seat is not open to volunteers."}}
	}
	if ok, err := isParticipant(ctx, tx, eventID, actorID); err != nil || !ok {
		return orForbidden(err)
	}
	var already bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM station_chair_offers WHERE station_id::text = $1 AND kind = 'volunteer' AND status = 'pending' AND account_id::text = $2)`,
		stationID, actorID).Scan(&already); err != nil {
		return err
	}
	if already {
		return nil
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO station_chair_offers (organization_id, station_id, account_id, kind, status, made_by)
		VALUES ($1, $2, $3, 'volunteer', 'pending', $3)`, org.ID, stationID, actorID); err != nil {
		return err
	}
	if err := audit(ctx, tx, org.ID, actorID, "station.chair_volunteered", map[string]any{"event": eventID, "station": stationID}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *Service) WithdrawVolunteer(ctx context.Context, org *Organization, actorID, eventID, stationID string) error {
	tag, err := s.db.Exec(ctx, `
		UPDATE station_chair_offers o SET status = 'withdrawn', answered_at = now() FROM stations s
		WHERE s.id = o.station_id AND s.organization_id = $1 AND s.event_id::text = $2 AND o.station_id::text = $3
		  AND o.kind = 'volunteer' AND o.status = 'pending' AND o.account_id::text = $4`, org.ID, eventID, stationID, actorID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// AppointVolunteer: the officer appoints a participant who volunteered.
func (s *Service) AppointVolunteer(ctx context.Context, org *Organization, actorID, eventID, stationID, personID string) error {
	if ok, err := isOfficer(ctx, s.db, eventID, actorID); err != nil || !ok {
		return orForbidden(err)
	}
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	v, err := s.lockVacancy(ctx, tx, org, eventID, stationID)
	if err != nil {
		return err
	}
	var ok bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM station_chair_offers WHERE station_id::text = $1 AND kind = 'volunteer' AND status = 'pending' AND account_id::text = $2)`,
		stationID, personID).Scan(&ok); err != nil {
		return err
	}
	if !ok {
		return FieldErrors{{"person", "Choose a participant who volunteered."}}
	}
	if err := s.fillChair(ctx, tx, org, actorID, eventID, stationID, personID, "volunteer appointed", v, ""); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	return s.tellNewChair(ctx, org, eventID, stationID, v.name, personID)
}

// mayElect: an officer or a member of the station.
func (s *Service) mayElect(ctx context.Context, tx pgx.Tx, eventID, actorID string, v *vacancy) (bool, error) {
	if slices.Contains(v.members, actorID) {
		return true, nil
	}
	return isOfficer(ctx, tx, eventID, actorID)
}

// RecordElection: an officer or a station member records the member the
// station's members elected in person.
func (s *Service) RecordElection(ctx context.Context, org *Organization, actorID, eventID, stationID, personID string) error {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	v, err := s.lockVacancy(ctx, tx, org, eventID, stationID)
	if err != nil {
		return err
	}
	if ok, err := s.mayElect(ctx, tx, eventID, actorID, v); err != nil || !ok {
		return orForbidden(err)
	}
	if !slices.Contains(v.members, personID) {
		return FieldErrors{{"person", "The station's members elect a chair from among themselves."}}
	}
	if err := s.fillChair(ctx, tx, org, actorID, eventID, stationID, personID, "election recorded", v, ""); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	return s.tellNewChair(ctx, org, eventID, stationID, v.name, personID)
}

// StartVote opens a vote among the station's members.
func (s *Service) StartVote(ctx context.Context, org *Organization, actorID, eventID, stationID string) error {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	v, err := s.lockVacancy(ctx, tx, org, eventID, stationID)
	if err != nil {
		return err
	}
	if ok, err := s.mayElect(ctx, tx, eventID, actorID, v); err != nil || !ok {
		return orForbidden(err)
	}
	if len(v.members) == 0 {
		return FieldErrors{{"vote", "No one is in this station to vote."}}
	}
	var open bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM station_chair_elections WHERE station_id::text = $1 AND status = 'open')`, stationID).Scan(&open); err != nil {
		return err
	}
	if open {
		return FieldErrors{{"vote", "A vote is already open."}}
	}
	if _, err := tx.Exec(ctx, `INSERT INTO station_chair_elections (organization_id, station_id, status, started_by) VALUES ($1, $2, 'open', $3)`,
		org.ID, stationID, actorID); err != nil {
		return err
	}
	if err := audit(ctx, tx, org.ID, actorID, "station.chair_vote_started", map[string]any{"event": eventID, "station": stationID}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// CastVote: a station member votes for a station member, and may change the
// vote until the vote closes.
func (s *Service) CastVote(ctx context.Context, org *Organization, actorID, eventID, stationID, candidate string) error {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	v, err := s.lockVacancy(ctx, tx, org, eventID, stationID)
	if err != nil {
		return err
	}
	if !slices.Contains(v.members, actorID) {
		return ErrForbidden
	}
	if !slices.Contains(v.members, candidate) {
		return FieldErrors{{"vote", "Vote for a member of this station."}}
	}
	var id string
	err = tx.QueryRow(ctx, `SELECT id::text FROM station_chair_elections WHERE station_id::text = $1 AND status = 'open'`, stationID).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return FieldErrors{{"vote", "No vote is open."}}
	}
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO station_chair_votes (election_id, voter, candidate) VALUES ($1, $2, $3)
		ON CONFLICT (election_id, voter) DO UPDATE SET candidate = EXCLUDED.candidate, cast_at = now()`, id, actorID, candidate); err != nil {
		return err
	}
	if err := audit(ctx, tx, org.ID, actorID, "station.chair_vote_cast", map[string]any{"event": eventID, "station": stationID, "election": id}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// CloseVote: whoever started the vote, or an officer, closes it. The most
// votes wins; a tie, or no votes, elects no one.
func (s *Service) CloseVote(ctx context.Context, org *Organization, actorID, eventID, stationID string) (elected string, err error) {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return "", err
	}
	defer tx.Rollback(ctx)
	v, err := s.lockVacancy(ctx, tx, org, eventID, stationID)
	if err != nil {
		return "", err
	}
	var id, starter string
	err = tx.QueryRow(ctx, `SELECT id::text, started_by::text FROM station_chair_elections WHERE station_id::text = $1 AND status = 'open'`, stationID).Scan(&id, &starter)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", err
	}
	if starter != actorID {
		if ok, err := isOfficer(ctx, tx, eventID, actorID); err != nil || !ok {
			return "", orForbidden(err)
		}
	}
	rows, err := tx.Query(ctx, `SELECT voter::text, candidate::text FROM station_chair_votes WHERE election_id::text = $1`, id)
	if err != nil {
		return "", err
	}
	type vote struct{ voter, candidate string }
	votes, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (vote, error) {
		var x vote
		return x, r.Scan(&x.voter, &x.candidate)
	})
	if err != nil {
		return "", err
	}
	tally := map[string]int{}
	for _, x := range votes {
		if slices.Contains(v.members, x.voter) && slices.Contains(v.members, x.candidate) {
			tally[x.candidate]++
		}
	}
	best, tied := 0, false
	for c, n := range tally {
		switch {
		case n > best:
			best, elected, tied = n, c, false
		case n == best:
			tied = true
		}
	}
	if best == 0 || tied {
		if _, err := tx.Exec(ctx, `UPDATE station_chair_elections SET status = 'tied', closed_by = $2, closed_at = now() WHERE id::text = $1`, id, actorID); err != nil {
			return "", err
		}
		if err := audit(ctx, tx, org.ID, actorID, "station.chair_vote_tied", map[string]any{"event": eventID, "station": stationID, "election": id}); err != nil {
			return "", err
		}
		return "", tx.Commit(ctx)
	}
	if _, err := tx.Exec(ctx, `UPDATE station_chair_elections SET status = 'elected', elected = $2, closed_by = $3, closed_at = now() WHERE id::text = $1`,
		id, elected, actorID); err != nil {
		return "", err
	}
	if err := s.fillChair(ctx, tx, org, actorID, eventID, stationID, elected, "vote", v, id); err != nil {
		return "", err
	}
	if err := tx.Commit(ctx); err != nil {
		return "", err
	}
	return elected, s.tellNewChair(ctx, org, eventID, stationID, v.name, elected)
}
