package accounts

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Transcentive/PhoenixEvent/backend/internal/email"
)

// Stations and their spots (16B.2 feature 7). The event has no limit of its
// own: its limit is derived from its stations' spots (5G.1, owner's ruling of
// November 29, 2026). Each station's capacity includes its Station Chair
// (section 5); a station with no Station Chair is closed (5B.1). The event
// board (Event Board Chair, Event Board Members, Event Administrator) creates
// stations, sets their spots and appoints their chairs; the station's chair
// and the event board assign and remove people (7B.6). A person must be a
// participant of the event to be in one of its stations (5B.8).

// Station is one station as screens 1, 3 and 4 show it.
type Station struct {
	ID          string  `json:"id"`
	Name        string  `json:"name"`
	Description *string `json:"description"`
	Capacity    int     `json:"capacity"`
	Taken       int     `json:"taken"`
	ChairID     *string `json:"chair_id"`
	ChairName   *string `json:"chair_name"`
	// Status: "open", "full", or "closed" when it has no Station Chair.
	Status   string `json:"status"`
	JoinMode string `json:"join_mode"`
	// YouAreIn: the person asking is in this station.
	YouAreIn bool `json:"you_are_in"`
}

// StationMember is one person on the Station roster (S5).
type StationMember struct {
	ID       string    `json:"id"`
	Name     string    `json:"name"`
	Chair    bool      `json:"chair"`
	JoinedAt time.Time `json:"joined_at"`
}

// EventStations is the Stations section of the Event page (screen 1).
type EventStations struct {
	Stations    []Station `json:"stations"`
	CanCreate   bool      `json:"can_create"`
	Participant bool      `json:"participant"`
}

// StationDetail is the Station page (screen 4) and its roster (S5), with
// what the person asking may do.
type StationDetail struct {
	Event       Event           `json:"event"`
	Station     Station         `json:"station"`
	Members     []StationMember `json:"members"`
	Participant bool            `json:"participant"`
	// CanManage: the event board edits the station, its spots and its chair.
	CanManage bool `json:"can_manage"`
	// CanAssign: the station's chair and the event board assign and remove.
	CanAssign bool `json:"can_assign"`
	CanJoin   bool `json:"can_join"`
	CanLeave  bool `json:"can_leave"`
	// Joining with approval (screens 7, 8, 9).
	CanRequest bool            `json:"can_request"`
	MyRequest  *StationRequest `json:"my_request"`
	CanDecide  bool            `json:"can_decide"`
	Waiting    int             `json:"waiting"`
	// Seats (5D.3): the Station Chair resigns; the event board replaces the
	// chair with D2; only the Event Chair terminates.
	CanResign    bool `json:"can_resign"`
	CanReplace   bool `json:"can_replace"`
	CanTerminate bool `json:"can_terminate"`
	// AssignCandidates: participants of the event not in this station (D3).
	AssignCandidates []Candidate `json:"assign_candidates"`
	// ChairCandidates: members of the organization who may be appointed
	// Station Chair; appointment makes the person a participant (5D.1).
	ChairCandidates []Candidate `json:"chair_candidates"`
}

// NewStation is what S3, Create station, and Edit station send. Capacity
// arrives as typed, so that a wrong entry is answered under its field.
type NewStation struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Capacity    string `json:"capacity"`
	Chair       string `json:"chair"`
	// Approval: the station's approval checkbox (5B.7). Left out, a new
	// station matches the event-level checkbox and an edit keeps it.
	Approval *bool `json:"approval"`
}

var errStationFull = FieldErrors{{"person", "Every spot in this station is taken."}}

// onEventBoard: the person holds a seat on the event board, as Event Board
// Chair, Event Board Member or Event Administrator (7B.6).
func onEventBoard(ctx context.Context, db execQuerier, eventID, accountID string) (bool, error) {
	p, err := positionOf(ctx, db, eventID, accountID)
	return p != "", err
}

// isParticipant: a person with an approved registration, a seat on the event
// board or a place in one of its stations is a participant of the event
// (5D.1).
func isParticipant(ctx context.Context, db execQuerier, eventID, accountID string) (bool, error) {
	var ok bool
	err := db.QueryRow(ctx, `
		SELECT EXISTS (SELECT 1 FROM event_board WHERE event_id = $1 AND account_id = $2)
		    OR EXISTS (SELECT 1 FROM station_members m JOIN stations s ON s.id = m.station_id
		               WHERE s.event_id = $1 AND m.account_id = $2)
		    OR EXISTS (SELECT 1 FROM registrations WHERE event_id = $1 AND account_id = $2 AND status = 'approved')`, eventID, accountID).Scan(&ok)
	return ok, err
}

func checkStation(in NewStation) (name string, description *string, capacity int, err error) {
	var fe FieldErrors
	name = strings.TrimSpace(in.Name)
	switch {
	case name == "":
		fe = append(fe, FieldError{"name", "Enter the station's name."})
	case len([]rune(name)) > 120:
		fe = append(fe, FieldError{"name", "Use 120 characters or fewer."})
	}
	if d := strings.TrimSpace(in.Description); d != "" {
		description = &d
	}
	capacity, convErr := strconv.Atoi(strings.TrimSpace(in.Capacity))
	if convErr != nil || capacity < 1 {
		fe = append(fe, FieldError{"capacity", "Enter 1 or more."})
	}
	if len(fe) > 0 {
		return "", nil, 0, fe
	}
	return name, description, capacity, nil
}

func (s *Service) stations(ctx context.Context, org *Organization, eventID, actorID, stationID string) ([]Station, error) {
	rows, err := s.db.Query(ctx, `
		SELECT s.id, s.name, s.description, s.capacity, s.join_mode, s.chair_account_id,
		       (SELECT count(*) FROM station_members m WHERE m.station_id = s.id),
		       EXISTS (SELECT 1 FROM station_members m WHERE m.station_id = s.id AND m.account_id = $3)
		FROM stations s
		WHERE s.organization_id = $1 AND s.event_id::text = $2 AND ($4 = '' OR s.id::text = $4)
		ORDER BY lower(s.name)`, org.ID, eventID, actorID, stationID)
	if err != nil {
		return nil, err
	}
	list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (Station, error) {
		var x Station
		return x, r.Scan(&x.ID, &x.Name, &x.Description, &x.Capacity, &x.JoinMode, &x.ChairID, &x.Taken, &x.YouAreIn)
	})
	if err != nil {
		return nil, err
	}
	for i := range list {
		x := &list[i]
		switch {
		case x.ChairID == nil:
			x.Status = "closed"
		case x.Taken >= x.Capacity:
			x.Status = "full"
		default:
			x.Status = "open"
		}
		if x.ChairID != nil {
			p, err := s.GetProfile(ctx, org, *x.ChairID)
			if err != nil {
				return nil, err
			}
			x.ChairName = &p.Name
		}
	}
	if list == nil {
		list = []Station{}
	}
	return list, nil
}

// EventStations lists an event's stations. Every member may read them (CRUD).
func (s *Service) EventStations(ctx context.Context, org *Organization, actorID, eventID string) (*EventStations, error) {
	e, err := s.event(ctx, s.db, org, eventID)
	if err != nil {
		return nil, err
	}
	out := &EventStations{}
	if out.Stations, err = s.stations(ctx, org, e.ID, actorID, ""); err != nil {
		return nil, err
	}
	if out.CanCreate, err = onEventBoard(ctx, s.db, e.ID, actorID); err != nil {
		return nil, err
	}
	out.Participant, err = isParticipant(ctx, s.db, e.ID, actorID)
	return out, err
}

// GetStation opens the Station page and its roster.
func (s *Service) GetStation(ctx context.Context, org *Organization, actorID, eventID, stationID string) (*StationDetail, error) {
	e, err := s.event(ctx, s.db, org, eventID)
	if err != nil {
		return nil, err
	}
	list, err := s.stations(ctx, org, e.ID, actorID, stationID)
	if err != nil {
		return nil, err
	}
	if len(list) == 0 {
		return nil, ErrNotFound
	}
	d := &StationDetail{Event: *e, Station: list[0]}
	st := &d.Station
	rows, err := s.db.Query(ctx, `SELECT account_id, joined_at FROM station_members WHERE station_id = $1 ORDER BY joined_at`, st.ID)
	if err != nil {
		return nil, err
	}
	type entry struct {
		id     string
		joined time.Time
	}
	entries, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (entry, error) {
		var x entry
		return x, r.Scan(&x.id, &x.joined)
	})
	if err != nil {
		return nil, err
	}
	d.Members = []StationMember{}
	for _, x := range entries {
		p, err := s.GetProfile(ctx, org, x.id)
		if err != nil {
			return nil, err
		}
		m := StationMember{ID: x.id, Name: p.Name, JoinedAt: x.joined, Chair: st.ChairID != nil && *st.ChairID == x.id}
		if m.Chair {
			d.Members = append([]StationMember{m}, d.Members...)
		} else {
			d.Members = append(d.Members, m)
		}
	}
	if d.CanManage, err = onEventBoard(ctx, s.db, e.ID, actorID); err != nil {
		return nil, err
	}
	d.CanAssign = d.CanManage || (st.ChairID != nil && *st.ChairID == actorID)
	if d.Participant, err = isParticipant(ctx, s.db, e.ID, actorID); err != nil {
		return nil, err
	}
	d.CanJoin = d.Participant && !st.YouAreIn && st.Status == "open" && st.JoinMode == "at_once"
	if d.MyRequest, err = s.MyStationRequest(ctx, org, actorID, st.ID); err != nil {
		return nil, err
	}
	pending := d.MyRequest != nil && d.MyRequest.Status == ReqPending
	d.CanRequest = d.Participant && !st.YouAreIn && !pending && st.Status == "open" && st.JoinMode == JoinWithApproval
	d.CanDecide = st.ChairID != nil && *st.ChairID == actorID
	if d.CanDecide {
		if err := s.db.QueryRow(ctx, `SELECT count(*) FROM station_requests WHERE station_id = $1 AND status = 'pending'`, st.ID).Scan(&d.Waiting); err != nil {
			return nil, err
		}
	}
	d.CanResign = st.ChairID != nil && *st.ChairID == actorID
	d.CanReplace = d.CanManage && st.ChairID != nil
	if d.CanReplace {
		p, err := positionOf(ctx, s.db, e.ID, actorID)
		if err != nil {
			return nil, err
		}
		d.CanTerminate = p == PositionChair
	}
	// A Station Chair resigns the seat before leaving the station (5D.3).
	d.CanLeave = st.YouAreIn && (st.ChairID == nil || *st.ChairID != actorID)
	if d.CanAssign {
		if d.AssignCandidates, err = s.participantsNotIn(ctx, org, e.ID, st.ID); err != nil {
			return nil, err
		}
	}
	if d.CanManage && st.ChairID == nil {
		if d.ChairCandidates, err = s.candidates(ctx, org, nil); err != nil {
			return nil, err
		}
	}
	return d, nil
}

// participantsNotIn lists the event's participants who are not in the
// station, by the name each has chosen to show.
func (s *Service) participantsNotIn(ctx context.Context, org *Organization, eventID, stationID string) ([]Candidate, error) {
	rows, err := s.db.Query(ctx, `
		SELECT account_id FROM event_board WHERE event_id = $1
		UNION
		SELECT m.account_id FROM station_members m JOIN stations s ON s.id = m.station_id WHERE s.event_id = $1
		UNION
		SELECT account_id FROM registrations WHERE event_id = $1 AND status = 'approved'
		EXCEPT
		SELECT account_id FROM station_members WHERE station_id = $2`, eventID, stationID)
	if err != nil {
		return nil, err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, err
	}
	out := []Candidate{}
	for _, id := range ids {
		p, err := s.GetProfile(ctx, org, id)
		if err != nil {
			return nil, err
		}
		out = append(out, Candidate{ID: id, Name: p.Name})
	}
	slices.SortFunc(out, func(a, b Candidate) int { return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)) })
	return out, nil
}

// lockStation locks the station for a change to its people or spots.
func lockStation(ctx context.Context, tx pgx.Tx, org *Organization, eventID, stationID string) (capacity, taken int, chair *string, name string, err error) {
	err = tx.QueryRow(ctx, `
		SELECT capacity, chair_account_id, name FROM stations
		WHERE organization_id = $1 AND event_id::text = $2 AND id::text = $3 FOR UPDATE`,
		org.ID, eventID, stationID).Scan(&capacity, &chair, &name)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, 0, nil, "", ErrNotFound
	}
	if err != nil {
		return
	}
	err = tx.QueryRow(ctx, `SELECT count(*) FROM station_members WHERE station_id::text = $1`, stationID).Scan(&taken)
	return
}

// CreateStation is S3's Create station, by the event board (7B.6). The
// Station Chair is optional; a chosen chair takes 1 spot and becomes a
// participant of the event (5D.1, 5F.2).
func (s *Service) CreateStation(ctx context.Context, org *Organization, actorID, eventID string, in NewStation) (*Station, error) {
	e, err := s.event(ctx, s.db, org, eventID)
	if err != nil {
		return nil, err
	}
	if ok, err := onEventBoard(ctx, s.db, e.ID, actorID); err != nil || !ok {
		return nil, orForbidden(err)
	}
	name, description, capacity, err := checkStation(in)
	if err != nil {
		return nil, err
	}
	var chair *string
	if c := strings.TrimSpace(in.Chair); c != "" {
		if _, err := s.GetProfile(ctx, org, c); err != nil {
			if errors.Is(err, ErrNotFound) {
				return nil, FieldErrors{{"chair", "Choose a member."}}
			}
			return nil, err
		}
		chair = &c
	}
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	// A new station starts out matching the event-level checkbox (5B.7).
	ea, err := stationApproval(ctx, tx, org, e.ID)
	if err != nil {
		return nil, err
	}
	approval := ea.Approval
	if in.Approval != nil {
		approval = *in.Approval
	}
	mode := JoinAtOnce
	if approval {
		mode = JoinWithApproval
	}
	var id string
	err = tx.QueryRow(ctx, `
		INSERT INTO stations (organization_id, event_id, name, description, capacity, chair_account_id, created_by, join_mode)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8) RETURNING id`, org.ID, e.ID, name, description, capacity, chair, actorID, mode).Scan(&id)
	if constraintName(err) == "stations_name" {
		return nil, FieldErrors{{"name", e.Name + " already has a station with this name."}}
	}
	if err != nil {
		return nil, err
	}
	if chair != nil {
		if _, err := tx.Exec(ctx, `INSERT INTO station_members (station_id, organization_id, account_id, added_by) VALUES ($1, $2, $3, $4)`,
			id, org.ID, *chair, actorID); err != nil {
			return nil, err
		}
	}
	if err := audit(ctx, tx, org.ID, actorID, "station.created", map[string]any{
		"event": e.ID, "station": id, "name": name, "capacity": capacity, "chair": chair,
	}); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	list, err := s.stations(ctx, org, e.ID, actorID, id)
	if err != nil {
		return nil, err
	}
	return &list[0], nil
}

// UpdateStation is Edit station and Change capacity, by the event board.
// The first release refuses a capacity below the people in the station
// (5C.4), naming how many must leave first.
func (s *Service) UpdateStation(ctx context.Context, org *Organization, actorID, eventID, stationID string, in NewStation) (*Station, error) {
	if _, err := s.event(ctx, s.db, org, eventID); err != nil {
		return nil, err
	}
	if ok, err := onEventBoard(ctx, s.db, eventID, actorID); err != nil || !ok {
		return nil, orForbidden(err)
	}
	name, description, capacity, err := checkStation(in)
	if err != nil {
		return nil, err
	}
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	oldCapacity, taken, _, oldName, err := lockStation(ctx, tx, org, eventID, stationID)
	if err != nil {
		return nil, err
	}
	if capacity < taken {
		people := "people are"
		if taken == 1 {
			people = "person is"
		}
		leave := taken - capacity
		who := "people"
		if leave == 1 {
			who = "person"
		}
		return nil, FieldErrors{{"capacity", fmt.Sprintf("%d %s in %s. Remove %d %s before lowering to %d spots.", taken, people, oldName, leave, who, capacity)}}
	}
	_, err = tx.Exec(ctx, `UPDATE stations SET name = $1, description = $2, capacity = $3 WHERE id::text = $4`, name, description, capacity, stationID)
	if err == nil && in.Approval != nil {
		mode := JoinAtOnce
		if *in.Approval {
			mode = JoinWithApproval
		}
		// Waiting requests stay as they are when a station changes to
		// joining at once; the Station Chair still decides them (5B.7, Open).
		_, err = tx.Exec(ctx, `UPDATE stations SET join_mode = $1 WHERE id::text = $2`, mode, stationID)
	}
	if constraintName(err) == "stations_name" {
		return nil, FieldErrors{{"name", "This event already has a station with this name."}}
	}
	if err != nil {
		return nil, err
	}
	if err := audit(ctx, tx, org.ID, actorID, "station.updated", map[string]any{
		"event": eventID, "station": stationID, "name": name, "capacity": capacity, "old_name": oldName, "old_capacity": oldCapacity,
	}); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	list, err := s.stations(ctx, org, eventID, actorID, stationID)
	if err != nil {
		return nil, err
	}
	return &list[0], nil
}

// AppointStationChair appoints the chair of a station that has none, by the
// event board (7B.6). A person already in the station becomes its chair in
// the spot they hold; anyone else takes 1 spot (5F.2).
func (s *Service) AppointStationChair(ctx context.Context, org *Organization, actorID, eventID, stationID, personID string) error {
	if ok, err := onEventBoard(ctx, s.db, eventID, actorID); err != nil || !ok {
		return orForbidden(err)
	}
	if _, err := s.GetProfile(ctx, org, personID); err != nil {
		if errors.Is(err, ErrNotFound) {
			return FieldErrors{{"person", "Choose a member."}}
		}
		return err
	}
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	capacity, taken, chair, _, err := lockStation(ctx, tx, org, eventID, stationID)
	if err != nil {
		return err
	}
	if chair != nil {
		return FieldErrors{{"person", "This station already has a Station Chair."}}
	}
	if taken > 0 {
		// People are in the station: they are offered the seat first, or
		// elect a chair among themselves (owner's rulings of December 3, 2026).
		return FieldErrors{{"person", "People are in this station. Offer the seat to them first, or they elect a chair."}}
	}
	if err := joinAsChair(ctx, tx, org, stationID, personID, actorID, capacity, taken); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE stations SET chair_account_id = $1, chair_vacated_at = NULL WHERE id::text = $2`, personID, stationID); err != nil {
		return err
	}
	if err := audit(ctx, tx, org.ID, actorID, "station.chair_appointed", map[string]any{
		"event": eventID, "station": stationID, "person": personID,
	}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// AddToStation is D3's Assign member, by the station's chair or the event
// board, and screen 4's Join station, by the person for themselves. Only a
// participant of the event is added (5B.8), and never past capacity.
func (s *Service) AddToStation(ctx context.Context, org *Organization, actorID, eventID, stationID, personID string) error {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	capacity, taken, chair, _, err := lockStation(ctx, tx, org, eventID, stationID)
	if err != nil {
		return err
	}
	self := personID == actorID
	if !self {
		board, err := onEventBoard(ctx, tx, eventID, actorID)
		if err != nil {
			return err
		}
		if !board && (chair == nil || *chair != actorID) {
			return ErrForbidden
		}
	} else if chair == nil {
		// A station with no Station Chair cannot be joined directly (5B.1).
		return FieldErrors{{"person", "This station is closed until it has a Station Chair."}}
	}
	if self {
		var mode string
		if err := tx.QueryRow(ctx, `SELECT join_mode FROM stations WHERE id::text = $1`, stationID).Scan(&mode); err != nil {
			return err
		}
		if mode == JoinWithApproval {
			return FieldErrors{{"person", "This station asks for approval. Use Request to join."}}
		}
	}
	ok, err := isParticipant(ctx, tx, eventID, personID)
	if err != nil {
		return err
	}
	if !ok {
		return FieldErrors{{"person", "Only participants of the event join its stations."}}
	}
	var in bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM station_members WHERE station_id::text = $1 AND account_id = $2)`,
		stationID, personID).Scan(&in); err != nil {
		return err
	}
	if in {
		return FieldErrors{{"person", "This person is already in the station."}}
	}
	if taken >= capacity {
		return errStationFull
	}
	if _, err := tx.Exec(ctx, `INSERT INTO station_members (station_id, organization_id, account_id, added_by) VALUES ($1, $2, $3, $4)`,
		stationID, org.ID, personID, actorID); err != nil {
		return err
	}
	action := "station.assigned"
	if self {
		action = "station.joined"
	}
	if err := audit(ctx, tx, org.ID, actorID, action, map[string]any{"event": eventID, "station": stationID, "person": personID}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// RemoveFromStation is D4's Remove from station, by the station's chair or
// the event board, and Leave station, by the person for themselves. The
// Station Chair is not removed this way: the seat is resigned or replaced
// first (5D.3). The person keeps their place in the event, and one removed by
// someone else gets an email.
func (s *Service) RemoveFromStation(ctx context.Context, org *Organization, actorID, eventID, stationID, personID string) error {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	_, _, chair, stationName, err := lockStation(ctx, tx, org, eventID, stationID)
	if err != nil {
		return err
	}
	self := personID == actorID
	if !self {
		board, err := onEventBoard(ctx, tx, eventID, actorID)
		if err != nil {
			return err
		}
		if !board && (chair == nil || *chair != actorID) {
			return ErrForbidden
		}
	}
	if chair != nil && *chair == personID {
		return FieldErrors{{"person", "The Station Chair resigns or is replaced before leaving the station."}}
	}
	tag, err := tx.Exec(ctx, `DELETE FROM station_members WHERE station_id::text = $1 AND account_id = $2`, stationID, personID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	action := "station.removed"
	if self {
		action = "station.left"
	}
	if err := audit(ctx, tx, org.ID, actorID, action, map[string]any{"event": eventID, "station": stationID, "person": personID}); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	if self {
		return nil
	}
	p, err := s.GetProfile(ctx, org, personID)
	if err != nil {
		return err
	}
	e, err := s.event(ctx, s.db, org, eventID)
	if err != nil {
		return err
	}
	return s.mail.Send(ctx, email.Message{
		To:      p.Email,
		Subject: "You were removed from " + stationName + " at " + e.Name,
		Text: "You are no longer in the station " + stationName + " of " + e.Name + ", " + org.Name + ".\n\n" +
			"You are still a participant of " + e.Name + ". See the event at " + s.site.OrgURL(org.Slug) + "events/" + e.ID + "\n",
	})
}

// DeleteStation is Edit station's Delete station, by those who create
// stations: the Event Board Chair, Event Board Members and Event
// Administrator (owner's ruling of November 29, 2026). Its people leave it.
func (s *Service) DeleteStation(ctx context.Context, org *Organization, actorID, eventID, stationID string) error {
	if _, err := s.event(ctx, s.db, org, eventID); err != nil {
		return err
	}
	if ok, err := onEventBoard(ctx, s.db, eventID, actorID); err != nil || !ok {
		return orForbidden(err)
	}
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	capacity, taken, chair, name, err := lockStation(ctx, tx, org, eventID, stationID)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM stations WHERE id::text = $1`, stationID); err != nil {
		return err
	}
	if err := audit(ctx, tx, org.ID, actorID, "station.deleted", map[string]any{
		"event": eventID, "station": stationID, "name": name, "capacity": capacity, "people": taken, "chair": chair,
	}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
