package accounts

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Transcentive/PhoenixEvent/backend/internal/email"
)

// Register for event (16B.2 feature 6): screens 1, 2, 6 and S4, and the Event
// participants list. Registration opens once the event board is formed
// (5E.4), where the organization takes registrants (7C.4). Where O3 asks for
// it, the event board approves each registration and the first answer counts
// (4A.11, 7B.6). Full stations do not stop registration: the person joins the
// pool of unassigned participants (5H). A person has three attempts; the
// third decline or cancellation is final (owner's ruling of November 29,
// 2026). A seat holder resigns before cancelling (5D.3).

const registrationAttempts = 3

const (
	RegPending   = "pending"
	RegApproved  = "approved"
	RegDeclined  = "declined"
	RegCancelled = "cancelled"
)

// RegistrationEntry is one registration, the latest of a person's attempts.
type RegistrationEntry struct {
	ID     string    `json:"id"`
	Status string    `json:"status"`
	SentAt time.Time `json:"sent_at"`
}

// RegistrationState is what the Event page's registration panel shows.
type RegistrationState struct {
	// Open: the board is formed. TakesRegistrants: O3's choice of who
	// participates includes registrants.
	Open             bool `json:"open"`
	TakesRegistrants bool `json:"takes_registrants"`
	ApprovalRequired bool `json:"approval_required"`
	Participant      bool `json:"participant"`
	// CanSeeParticipants: the event's participants, Organization
	// Administrators and Organization Leadership (16B.6).
	CanSeeParticipants bool               `json:"can_see_participants"`
	SeatHolder         bool               `json:"seat_holder"`
	Registration       *RegistrationEntry `json:"registration"`
	AttemptsLeft       int                `json:"attempts_left"`
	CanRegister        bool               `json:"can_register"`
	CanCancel          bool               `json:"can_cancel"`
	// EveryStationFull: the event has stations and none has an open spot.
	EveryStationFull bool `json:"every_station_full"`
	// CanDecide: the person approves or declines registrations (S4).
	CanDecide bool `json:"can_decide"`
	Pending   int  `json:"pending"`
}

// seatHolder: on the event board or the chair of one of its stations.
func seatHolder(ctx context.Context, db execQuerier, eventID, accountID string) (bool, error) {
	var ok bool
	err := db.QueryRow(ctx, `
		SELECT EXISTS (SELECT 1 FROM event_board WHERE event_id = $1 AND account_id = $2)
		    OR EXISTS (SELECT 1 FROM stations WHERE event_id = $1 AND chair_account_id = $2)`, eventID, accountID).Scan(&ok)
	return ok, err
}

func boardFormed(ctx context.Context, db execQuerier, eventID string) (bool, error) {
	var formed bool
	err := db.QueryRow(ctx, `
		SELECT bool_or(position = 'chair') IS TRUE AND bool_or(position = 'member') IS TRUE
		FROM event_board WHERE event_id = $1`, eventID).Scan(&formed)
	return formed, err
}

// Registration reports where the person stands with the event.
func (s *Service) Registration(ctx context.Context, org *Organization, actorID, eventID string) (*RegistrationState, error) {
	e, err := s.event(ctx, s.db, org, eventID)
	if err != nil {
		return nil, err
	}
	return s.registrationState(ctx, s.db, org, actorID, e.ID)
}

func (s *Service) registrationState(ctx context.Context, db execQuerier, org *Organization, actorID, eventID string) (*RegistrationState, error) {
	st := &RegistrationState{}
	var err error
	if st.Open, err = boardFormed(ctx, db, eventID); err != nil {
		return nil, err
	}
	pol, err := s.policies(ctx, db, org)
	if err != nil {
		return nil, err
	}
	st.TakesRegistrants = pol.Participation != "subscribers"
	st.ApprovalRequired = pol.ApproveRegistrations
	if st.Participant, err = isParticipant(ctx, db, eventID, actorID); err != nil {
		return nil, err
	}
	if st.CanSeeParticipants, err = s.maySeeParticipants(ctx, db, org, eventID, actorID); err != nil {
		return nil, err
	}
	if st.SeatHolder, err = seatHolder(ctx, db, eventID, actorID); err != nil {
		return nil, err
	}
	var latest RegistrationEntry
	err = db.QueryRow(ctx, `
		SELECT id, status, sent_at FROM registrations WHERE event_id = $1 AND account_id = $2
		ORDER BY sent_at DESC LIMIT 1`, eventID, actorID).Scan(&latest.ID, &latest.Status, &latest.SentAt)
	switch {
	case err == nil:
		st.Registration = &latest
	case !errors.Is(err, pgx.ErrNoRows):
		return nil, err
	}
	var used int
	if err := db.QueryRow(ctx, `SELECT count(*) FROM registrations WHERE event_id = $1 AND account_id = $2 AND status IN ('declined', 'cancelled')`,
		eventID, actorID).Scan(&used); err != nil {
		return nil, err
	}
	st.AttemptsLeft = max(0, registrationAttempts-used)
	live := st.Registration != nil && (st.Registration.Status == RegPending || st.Registration.Status == RegApproved)
	st.CanRegister = st.Open && st.TakesRegistrants && !st.Participant && !live && st.AttemptsLeft > 0
	st.CanCancel = live && !st.SeatHolder
	if err := db.QueryRow(ctx, `
		SELECT count(*) > 0 AND bool_and(s.chair_account_id IS NOT NULL AND
		       (SELECT count(*) FROM station_members m WHERE m.station_id = s.id) >= s.capacity) IS TRUE
		FROM stations s WHERE s.event_id = $1`, eventID).Scan(&st.EveryStationFull); err != nil {
		return nil, err
	}
	if st.CanDecide, err = onEventBoard(ctx, db, eventID, actorID); err != nil {
		return nil, err
	}
	if st.CanDecide {
		if err := db.QueryRow(ctx, `
			SELECT count(*) FROM registrations r WHERE r.event_id = $1 AND r.status = 'pending'
			  AND NOT EXISTS (SELECT 1 FROM event_board b WHERE b.event_id = r.event_id AND b.account_id = r.account_id)`,
			eventID).Scan(&st.Pending); err != nil {
			return nil, err
		}
	}
	return st, nil
}

func lockEvent(ctx context.Context, tx pgx.Tx, org *Organization, eventID string) (string, error) {
	var name string
	err := tx.QueryRow(ctx, `SELECT name FROM events WHERE organization_id = $1 AND id::text = $2 FOR UPDATE`, org.ID, eventID).Scan(&name)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNotFound
	}
	return name, err
}

// RegisterForEvent is Register for event. It is approved at once unless O3
// asks for approval.
func (s *Service) RegisterForEvent(ctx context.Context, org *Organization, actorID, eventID string) error {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	name, err := lockEvent(ctx, tx, org, eventID)
	if err != nil {
		return err
	}
	st, err := s.registrationState(ctx, tx, org, actorID, eventID)
	if err != nil {
		return err
	}
	if !st.CanRegister {
		why := "You are already registered for " + name + "."
		switch {
		case !st.Open:
			why = "Registration for " + name + " opens once the board is formed."
		case !st.TakesRegistrants:
			why = name + " does not take registrations."
		case st.AttemptsLeft == 0:
			why = "You have used your three attempts to register for " + name + "."
		}
		return FieldErrors{{"registration", why}}
	}
	status := RegApproved
	if st.ApprovalRequired {
		status = RegPending
	}
	var id string
	if err := tx.QueryRow(ctx, `INSERT INTO registrations (organization_id, event_id, account_id, status) VALUES ($1, $2, $3, $4) RETURNING id`,
		org.ID, eventID, actorID, status).Scan(&id); err != nil {
		return err
	}
	if err := audit(ctx, tx, org.ID, actorID, "registration.sent", map[string]any{"event": eventID, "registration": id, "status": status}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// CancelRegistration cancels the person's own registration, waiting or
// approved. They leave the event's stations with it (5B.8).
func (s *Service) CancelRegistration(ctx context.Context, org *Organization, actorID, eventID string) error {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err := lockEvent(ctx, tx, org, eventID); err != nil {
		return err
	}
	if held, err := seatHolder(ctx, tx, eventID, actorID); err != nil {
		return err
	} else if held {
		return FieldErrors{{"registration", "Resign your seat before cancelling your registration."}}
	}
	var id string
	err = tx.QueryRow(ctx, `
		UPDATE registrations SET status = 'cancelled', cancelled_at = now()
		WHERE event_id = $1 AND account_id = $2 AND status IN ('pending', 'approved') RETURNING id`, eventID, actorID).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `
		DELETE FROM station_members m USING stations s
		WHERE s.id = m.station_id AND s.event_id = $1 AND m.account_id = $2`, eventID, actorID); err != nil {
		return err
	}
	// Waiting requests to join its stations are withdrawn with it.
	if _, err := tx.Exec(ctx, `
		UPDATE station_requests r SET status = 'withdrawn', decided_at = now() FROM stations s
		WHERE s.id = r.station_id AND s.event_id = $1 AND r.account_id = $2 AND r.status = 'pending'`, eventID, actorID); err != nil {
		return err
	}
	if err := audit(ctx, tx, org.ID, actorID, "registration.cancelled", map[string]any{"event": eventID, "registration": id}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// QueueEntry is one registration on the Approval queue (S4).
type QueueEntry struct {
	ID              string     `json:"id"`
	PersonID        string     `json:"person_id"`
	Name            string     `json:"name"`
	Status          string     `json:"status"`
	SentAt          time.Time  `json:"sent_at"`
	DecidedBy       *string    `json:"decided_by"`
	DecidedPosition *string    `json:"decided_position"`
	DecidedAt       *time.Time `json:"decided_at"`
}

// Queue is S4, Approval queue: waiting oldest first, then those decided.
type Queue struct {
	Event   Event        `json:"event"`
	Waiting []QueueEntry `json:"waiting"`
	Decided []QueueEntry `json:"decided"`
}

// ApprovalQueue opens S4 for those who may decide (7B.6). A person appointed
// to the board while waiting is out of the queue: the appointment stands in
// for approval (5D.1).
func (s *Service) ApprovalQueue(ctx context.Context, org *Organization, actorID, eventID string) (*Queue, error) {
	e, err := s.event(ctx, s.db, org, eventID)
	if err != nil {
		return nil, err
	}
	if ok, err := onEventBoard(ctx, s.db, e.ID, actorID); err != nil || !ok {
		return nil, orForbidden(err)
	}
	rows, err := s.db.Query(ctx, `
		SELECT r.id, r.account_id, r.status, r.sent_at, r.decided_by, r.decided_position, r.decided_at
		FROM registrations r WHERE r.event_id = $1 AND (r.status = 'pending' OR r.decided_by IS NOT NULL)
		  AND NOT (r.status = 'pending' AND EXISTS (SELECT 1 FROM event_board b WHERE b.event_id = r.event_id AND b.account_id = r.account_id))
		ORDER BY r.sent_at`, e.ID)
	if err != nil {
		return nil, err
	}
	list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (QueueEntry, error) {
		var x QueueEntry
		return x, r.Scan(&x.ID, &x.PersonID, &x.Status, &x.SentAt, &x.DecidedBy, &x.DecidedPosition, &x.DecidedAt)
	})
	if err != nil {
		return nil, err
	}
	q := &Queue{Event: *e, Waiting: []QueueEntry{}, Decided: []QueueEntry{}}
	for _, x := range list {
		p, err := s.GetProfile(ctx, org, x.PersonID)
		if err != nil {
			return nil, err
		}
		x.Name = p.Name
		if x.DecidedBy != nil {
			by, err := s.GetProfile(ctx, org, *x.DecidedBy)
			if err != nil {
				return nil, err
			}
			x.DecidedBy = &by.Name
			q.Decided = append(q.Decided, x)
		} else {
			q.Waiting = append(q.Waiting, x)
		}
	}
	return q, nil
}

// DecideRegistration approves or declines a waiting registration. The first
// answer counts; a later one is told who decided (7B.6). The person gets an
// email.
func (s *Service) DecideRegistration(ctx context.Context, org *Organization, actorID, eventID, registrationID string, approve bool) error {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	eventName, err := lockEvent(ctx, tx, org, eventID)
	if err != nil {
		return err
	}
	position, err := positionOf(ctx, tx, eventID, actorID)
	if err != nil {
		return err
	}
	if position == "" {
		return ErrForbidden
	}
	var person, status string
	var decidedBy *string
	err = tx.QueryRow(ctx, `SELECT account_id, status, decided_by FROM registrations WHERE event_id = $1 AND id::text = $2`,
		eventID, registrationID).Scan(&person, &status, &decidedBy)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if status != RegPending {
		if decidedBy == nil {
			return FieldErrors{{"registration", "This registration was cancelled."}}
		}
		by, err := s.GetProfile(ctx, org, *decidedBy)
		if err != nil {
			return err
		}
		var was string
		if err := tx.QueryRow(ctx, `SELECT CASE WHEN status = 'declined' THEN 'declined' ELSE 'approved' END FROM registrations WHERE id::text = $1`,
			registrationID).Scan(&was); err != nil {
			return err
		}
		return FieldErrors{{"registration", "Already " + was + " by " + by.Name + "."}}
	}
	next := RegDeclined
	if approve {
		next = RegApproved
	}
	if _, err := tx.Exec(ctx, `UPDATE registrations SET status = $1, decided_by = $2, decided_position = $3, decided_at = now() WHERE id::text = $4`,
		next, actorID, positionLabels[position], registrationID); err != nil {
		return err
	}
	if err := audit(ctx, tx, org.ID, actorID, "registration."+next, map[string]any{"event": eventID, "registration": registrationID, "person": person}); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	p, err := s.GetProfile(ctx, org, person)
	if err != nil {
		return err
	}
	text := "Your registration for " + eventName + ", " + org.Name + ", was " + next + ".\n\n"
	if approve {
		text += "You can now sign up for its stations: "
	} else {
		text += "See the event: "
	}
	return s.mail.Send(ctx, email.Message{
		To:      p.Email,
		Subject: "Your registration for " + eventName + " was " + next,
		Text:    text + s.site.OrgURL(org.Slug) + "events/" + eventID + "\n",
	})
}

// MyStation is a station the person is in, on My registrations.
type MyStation struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Chair bool   `json:"chair"`
}

// MyRegistration is one event on screen 6, My registrations.
type MyRegistration struct {
	Event      Event       `json:"event"`
	Status     string      `json:"status"`
	SeatHolder bool        `json:"seat_holder"`
	CanCancel  bool        `json:"can_cancel"`
	Stations   []MyStation `json:"stations"`
	// Board: the person's position on the event board, or "" (5D.3).
	Board  string `json:"board"`
	Deputy bool   `json:"deputy"`
}

// MyRegistrations lists the person's events in the organization: their
// registrations, and the events where a seat makes them a participant.
func (s *Service) MyRegistrations(ctx context.Context, org *Organization, actorID string) ([]MyRegistration, error) {
	events, err := s.Events(ctx, org, actorID)
	if err != nil {
		return nil, err
	}
	out := []MyRegistration{}
	for _, e := range events {
		st, err := s.registrationState(ctx, s.db, org, actorID, e.ID)
		if err != nil {
			return nil, err
		}
		m := MyRegistration{Event: e, SeatHolder: st.SeatHolder, CanCancel: st.CanCancel, Stations: []MyStation{}}
		switch {
		case st.Participant:
			m.Status = RegApproved
		case st.Registration != nil && st.Registration.Status != RegCancelled:
			m.Status = st.Registration.Status
		default:
			continue
		}
		rows, err := s.db.Query(ctx, `
			SELECT s.id, s.name, s.chair_account_id IS NOT DISTINCT FROM $2::uuid
			FROM station_members m JOIN stations s ON s.id = m.station_id
			WHERE s.event_id = $1 AND m.account_id = $2 ORDER BY lower(s.name)`, e.ID, actorID)
		if err != nil {
			return nil, err
		}
		stations, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (MyStation, error) {
			var x MyStation
			return x, r.Scan(&x.ID, &x.Name, &x.Chair)
		})
		if err != nil {
			return nil, err
		}
		m.Stations = append(m.Stations, stations...)
		if err := s.db.QueryRow(ctx, `SELECT position, deputy FROM event_board WHERE event_id = $1 AND account_id = $2`, e.ID, actorID).
			Scan(&m.Board, &m.Deputy); err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return nil, err
		}
		out = append(out, m)
	}
	return out, nil
}

// maySeeParticipants: every participant of the event (owner's ruling of
// November 28, 2026), and Organization Administrators and Organization
// Leadership (November 30, 2026), 16B.6.
func (s *Service) maySeeParticipants(ctx context.Context, db execQuerier, org *Organization, eventID, actorID string) (bool, error) {
	if ok, err := isParticipant(ctx, db, eventID, actorID); err != nil || ok {
		return ok, err
	}
	roles, err := s.RolesOf(ctx, org, actorID)
	if err != nil {
		return false, err
	}
	return slices.Contains(roles, RoleAdministrator) || slices.Contains(roles, RoleLeadership), nil
}

// Participant is one person on the Event participants list.
type Participant struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	Roles    []string `json:"roles"`
	Stations []string `json:"stations"`
	// Unassigned: a registrant in no station, in the pool (5H).
	Unassigned bool `json:"unassigned"`
}

// Participants is the Event participants list.
type Participants struct {
	Event        Event         `json:"event"`
	Participants []Participant `json:"participants"`
}

// EventParticipants lists the event's participants. Every participant of the
// event may open it (owner's ruling of November 28, 2026).
func (s *Service) EventParticipants(ctx context.Context, org *Organization, actorID, eventID string) (*Participants, error) {
	e, err := s.event(ctx, s.db, org, eventID)
	if err != nil {
		return nil, err
	}
	if ok, err := s.maySeeParticipants(ctx, s.db, org, e.ID, actorID); err != nil || !ok {
		return nil, orForbidden(err)
	}
	byID := map[string]*Participant{}
	add := func(id string) *Participant {
		if byID[id] == nil {
			byID[id] = &Participant{ID: id, Roles: []string{}, Stations: []string{}}
		}
		return byID[id]
	}
	rows, err := s.db.Query(ctx, `
		SELECT account_id, position, '' FROM event_board WHERE event_id = $1
		UNION ALL
		SELECT m.account_id, CASE WHEN s.chair_account_id = m.account_id THEN 'station_chair' ELSE 'station' END, s.name
		FROM station_members m JOIN stations s ON s.id = m.station_id WHERE s.event_id = $1
		UNION ALL
		SELECT account_id, 'registrant', '' FROM registrations WHERE event_id = $1 AND status = 'approved'
		ORDER BY 3`, e.ID)
	if err != nil {
		return nil, err
	}
	type entry struct{ id, kind, station string }
	entries, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (entry, error) {
		var x entry
		return x, r.Scan(&x.id, &x.kind, &x.station)
	})
	if err != nil {
		return nil, err
	}
	registrant := map[string]bool{}
	for _, x := range entries {
		p := add(x.id)
		switch x.kind {
		case "registrant":
			registrant[x.id] = true
		case "station":
			p.Stations = append(p.Stations, x.station)
		case "station_chair":
			// Named once, in the role: "Station Chair, The Turkey Dunk".
			p.Roles = append(p.Roles, "Station Chair, "+x.station)
		default:
			p.Roles = append(p.Roles, positionLabels[x.kind])
		}
	}
	out := &Participants{Event: *e, Participants: []Participant{}}
	for id, p := range byID {
		profile, err := s.GetProfile(ctx, org, id)
		if err != nil {
			return nil, err
		}
		p.Name = profile.Name
		p.Unassigned = registrant[id] && len(p.Stations) == 0 && len(p.Roles) == 0
		out.Participants = append(out.Participants, *p)
	}
	slices.SortFunc(out.Participants, func(a, b Participant) int { return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)) })
	return out, nil
}
