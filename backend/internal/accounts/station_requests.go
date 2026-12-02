package accounts

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Transcentive/PhoenixEvent/backend/internal/email"
)

// Joining a station with approval (16B.2 feature 11; 5B.4, 5B.6, 5B.7;
// screens 7, 8 and 9). A participant sends a request; the Station Chair
// approves or declines it, with an optional reason. A waiting request holds
// no spot, and first come, first served: approving needs an open spot. A
// request lapses when the event board's wait passes with no answer. The
// person may withdraw it, and may ask again after a decline, a lapse or a
// withdrawal. Waiting lists, bypassing, blocking and suspension come later.

const (
	JoinAtOnce       = "at_once"
	JoinWithApproval = "with_approval"

	ReqPending   = "pending"
	ReqApproved  = "approved"
	ReqDeclined  = "declined"
	ReqLapsed    = "lapsed"
	ReqWithdrawn = "withdrawn"
)

// StationApproval is the event-level setting (5B.7) and the lapse (5B.6).
type StationApproval struct {
	Approval  bool `json:"approval"`
	LapseDays int  `json:"lapse_days"`
	CanEdit   bool `json:"can_edit"`
}

func stationApproval(ctx context.Context, db execQuerier, org *Organization, eventID string) (*StationApproval, error) {
	a := &StationApproval{}
	err := db.QueryRow(ctx, `SELECT stations_need_approval, signup_lapse_days FROM events WHERE organization_id = $1 AND id::text = $2`,
		org.ID, eventID).Scan(&a.Approval, &a.LapseDays)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	return a, err
}

// GetStationApproval: every member may read it; the event board edits it.
func (s *Service) GetStationApproval(ctx context.Context, org *Organization, actorID, eventID string) (*StationApproval, error) {
	a, err := stationApproval(ctx, s.db, org, eventID)
	if err != nil {
		return nil, err
	}
	a.CanEdit, err = onEventBoard(ctx, s.db, eventID, actorID)
	return a, err
}

// NewStationApproval arrives as typed, so a wrong number is answered under
// its field.
type NewStationApproval struct {
	Approval  bool   `json:"approval"`
	LapseDays string `json:"lapse_days"`
}

// SetStationApproval: changing the event-level checkbox sets every station's
// approval to match, including stations set one by one (5B.7, ruled November
// 30, 2026). Changing only the lapse leaves the stations as they are.
func (s *Service) SetStationApproval(ctx context.Context, org *Organization, actorID, eventID string, in NewStationApproval) (*StationApproval, error) {
	days, err := strconv.Atoi(strings.TrimSpace(in.LapseDays))
	if err != nil || days < 1 || days > 60 {
		return nil, FieldErrors{{"lapse_days", "Enter a number of days from 1 to 60."}}
	}
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	before, err := stationApproval(ctx, tx, org, eventID)
	if err != nil {
		return nil, err
	}
	if ok, err := onEventBoard(ctx, tx, eventID, actorID); err != nil || !ok {
		return nil, orForbidden(err)
	}
	if _, err := tx.Exec(ctx, `UPDATE events SET stations_need_approval = $1, signup_lapse_days = $2 WHERE id::text = $3`,
		in.Approval, days, eventID); err != nil {
		return nil, err
	}
	if in.Approval != before.Approval {
		mode := JoinAtOnce
		if in.Approval {
			mode = JoinWithApproval
		}
		if _, err := tx.Exec(ctx, `UPDATE stations SET join_mode = $1 WHERE event_id::text = $2`, mode, eventID); err != nil {
			return nil, err
		}
	}
	if err := audit(ctx, tx, org.ID, actorID, "event.station_approval_set", map[string]any{
		"event": eventID, "approval": in.Approval, "lapse_days": days,
	}); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return &StationApproval{Approval: in.Approval, LapseDays: days, CanEdit: true}, nil
}

// lapse marks every waiting request whose time has passed. It runs before a
// request is read or acted on, so no background worker is needed.
func (s *Service) lapse(ctx context.Context, db execQuerier, stationID string) error {
	_, err := db.Exec(ctx, `UPDATE station_requests SET status = 'lapsed', decided_at = expires_at
		WHERE status = 'pending' AND expires_at <= $1 AND ($2 = '' OR station_id::text = $2)`, s.now(), stationID)
	return err
}

// StationRequest is a request as its sender (screen 8) or the Station Chair
// (screen 9) sees it.
type StationRequest struct {
	ID        string     `json:"id"`
	PersonID  string     `json:"person_id"`
	Name      string     `json:"name"`
	Status    string     `json:"status"`
	Reason    *string    `json:"reason"`
	SentAt    time.Time  `json:"sent_at"`
	ExpiresAt time.Time  `json:"expires_at"`
	DecidedBy *string    `json:"decided_by"`
	DecidedAt *time.Time `json:"decided_at"`
	// For the Station Chair: how many other stations of the event the person
	// is in, and how many times this station declined them before.
	OtherStations  int `json:"other_stations"`
	DeclinedBefore int `json:"declined_before"`
}

func (s *Service) requestsWhere(ctx context.Context, org *Organization, where string, args ...any) ([]StationRequest, error) {
	rows, err := s.db.Query(ctx, `
		SELECT r.id, r.account_id, r.status, r.reason, r.sent_at, r.expires_at, r.decided_by, r.decided_at,
		       (SELECT count(*) FROM station_members m JOIN stations o ON o.id = m.station_id
		         WHERE m.account_id = r.account_id AND o.event_id = st.event_id AND o.id <> st.id),
		       (SELECT count(*) FROM station_requests d
		         WHERE d.station_id = r.station_id AND d.account_id = r.account_id AND d.status = 'declined' AND d.sent_at < r.sent_at)
		FROM station_requests r JOIN stations st ON st.id = r.station_id
		WHERE r.organization_id = $1 AND `+where+` ORDER BY r.sent_at`, append([]any{org.ID}, args...)...)
	if err != nil {
		return nil, err
	}
	list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (StationRequest, error) {
		var x StationRequest
		var decider *string
		err := r.Scan(&x.ID, &x.PersonID, &x.Status, &x.Reason, &x.SentAt, &x.ExpiresAt, &decider, &x.DecidedAt, &x.OtherStations, &x.DeclinedBefore)
		x.DecidedBy = decider
		return x, err
	})
	if err != nil {
		return nil, err
	}
	for i := range list {
		p, err := s.GetProfile(ctx, org, list[i].PersonID)
		if err != nil {
			return nil, err
		}
		list[i].Name = p.Name
		if d := list[i].DecidedBy; d != nil {
			q, err := s.GetProfile(ctx, org, *d)
			if err != nil {
				return nil, err
			}
			list[i].DecidedBy = &q.Name
		}
	}
	if list == nil {
		list = []StationRequest{}
	}
	return list, nil
}

// MyStationRequest is the requester's latest request for a station, or nil.
func (s *Service) MyStationRequest(ctx context.Context, org *Organization, actorID, stationID string) (*StationRequest, error) {
	if err := s.lapse(ctx, s.db, stationID); err != nil {
		return nil, err
	}
	list, err := s.requestsWhere(ctx, org, `r.station_id::text = $2 AND r.account_id = $3`, stationID, actorID)
	if err != nil || len(list) == 0 {
		return nil, err
	}
	return &list[len(list)-1], nil
}

// RequestToJoin is screen 7's Request to join.
func (s *Service) RequestToJoin(ctx context.Context, org *Organization, actorID, eventID, stationID string) error {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	capacity, taken, chair, name, err := lockStation(ctx, tx, org, eventID, stationID)
	if err != nil {
		return err
	}
	if err := s.lapse(ctx, tx, stationID); err != nil {
		return err
	}
	var mode string
	var lapseDays int
	if err := tx.QueryRow(ctx, `SELECT s.join_mode, e.signup_lapse_days FROM stations s JOIN events e ON e.id = s.event_id WHERE s.id::text = $1`,
		stationID).Scan(&mode, &lapseDays); err != nil {
		return err
	}
	switch {
	case mode != JoinWithApproval:
		return FieldErrors{{"person", "This station is joined at once. Use Join station."}}
	case chair == nil:
		return FieldErrors{{"person", "This station is closed until it has a Station Chair."}}
	}
	ok, err := isParticipant(ctx, tx, eventID, actorID)
	if err != nil {
		return err
	}
	if !ok {
		return FieldErrors{{"person", "Only participants of the event join its stations."}}
	}
	var in, waiting bool
	if err := tx.QueryRow(ctx, `SELECT
		EXISTS (SELECT 1 FROM station_members WHERE station_id::text = $1 AND account_id = $2),
		EXISTS (SELECT 1 FROM station_requests WHERE station_id::text = $1 AND account_id = $2 AND status = 'pending')`,
		stationID, actorID).Scan(&in, &waiting); err != nil {
		return err
	}
	switch {
	case in:
		return FieldErrors{{"person", "You are already in this station."}}
	case waiting:
		return FieldErrors{{"person", "Your request is already waiting."}}
	case taken >= capacity:
		return errStationFull
	}
	now := s.now()
	var id string
	if err := tx.QueryRow(ctx, `INSERT INTO station_requests (organization_id, station_id, account_id, sent_at, expires_at)
		VALUES ($1, $2, $3, $4, $5) RETURNING id`, org.ID, stationID, actorID, now, now.AddDate(0, 0, lapseDays)).Scan(&id); err != nil {
		return err
	}
	if err := audit(ctx, tx, org.ID, actorID, "station_request.sent", map[string]any{"event": eventID, "station": stationID, "request": id}); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	// The Station Chair learns there is a request to decide.
	sender, err := s.GetProfile(ctx, org, actorID)
	if err != nil {
		return err
	}
	c, err := s.GetProfile(ctx, org, *chair)
	if err != nil {
		return err
	}
	return s.mail.Send(ctx, email.Message{
		To:      c.Email,
		Subject: sender.Name + " asks to join " + name,
		Text: sender.Name + " asks to join " + name + ". You decide as its Station Chair:\n" +
			s.site.OrgURL(org.Slug) + "events/" + eventID + "/stations/" + stationID + "/requests\n\n" +
			"With no answer, the request lapses after " + strconv.Itoa(lapseDays) + " days.\n",
	})
}

// WithdrawRequest: the person withdraws their waiting request (5B.4).
func (s *Service) WithdrawRequest(ctx context.Context, org *Organization, actorID, eventID, stationID string) error {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, _, _, _, err := lockStation(ctx, tx, org, eventID, stationID); err != nil {
		return err
	}
	if err := s.lapse(ctx, tx, stationID); err != nil {
		return err
	}
	tag, err := tx.Exec(ctx, `UPDATE station_requests SET status = 'withdrawn', decided_at = $3
		WHERE station_id::text = $1 AND account_id = $2 AND status = 'pending'`, stationID, actorID, s.now())
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return FieldErrors{{"person", "You have no waiting request for this station."}}
	}
	if err := audit(ctx, tx, org.ID, actorID, "station_request.withdrawn", map[string]any{"event": eventID, "station": stationID}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// StationRequests is screen 9: the requests for one station, for its Station
// Chair.
type StationRequests struct {
	Event   Event            `json:"event"`
	Station Station          `json:"station"`
	Waiting []StationRequest `json:"waiting"`
	Decided []StationRequest `json:"decided"`
}

func (s *Service) isStationChair(ctx context.Context, db execQuerier, stationID, actorID string) (bool, error) {
	var ok bool
	err := db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM stations WHERE id::text = $1 AND chair_account_id = $2)`, stationID, actorID).Scan(&ok)
	return ok, err
}

// GetStationRequests opens screen 9, for the Station Chair only.
func (s *Service) GetStationRequests(ctx context.Context, org *Organization, actorID, eventID, stationID string) (*StationRequests, error) {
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
	if ok, err := s.isStationChair(ctx, s.db, stationID, actorID); err != nil || !ok {
		return nil, orForbidden(err)
	}
	if err := s.lapse(ctx, s.db, stationID); err != nil {
		return nil, err
	}
	out := &StationRequests{Event: *e, Station: list[0]}
	if out.Waiting, err = s.requestsWhere(ctx, org, `r.station_id::text = $2 AND r.status = 'pending'`, stationID); err != nil {
		return nil, err
	}
	if out.Decided, err = s.requestsWhere(ctx, org, `r.station_id::text = $2 AND r.status IN ('approved', 'declined')`, stationID); err != nil {
		return nil, err
	}
	// Most recently decided first.
	for i, j := 0, len(out.Decided)-1; i < j; i, j = i+1, j-1 {
		out.Decided[i], out.Decided[j] = out.Decided[j], out.Decided[i]
	}
	return out, nil
}

// DecideRequest is screen 9's Approve request and Decline request. Approving
// adds the person and needs an open spot; declining may carry a reason. The
// person is told by email, with the chair's name and any reason (5B.4).
func (s *Service) DecideRequest(ctx context.Context, org *Organization, actorID, eventID, stationID, requestID string, approve bool, reason string) error {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	capacity, taken, _, name, err := lockStation(ctx, tx, org, eventID, stationID)
	if err != nil {
		return err
	}
	if ok, err := s.isStationChair(ctx, tx, stationID, actorID); err != nil || !ok {
		return orForbidden(err)
	}
	if err := s.lapse(ctx, tx, stationID); err != nil {
		return err
	}
	var person, status string
	err = tx.QueryRow(ctx, `SELECT account_id, status FROM station_requests WHERE id::text = $1 AND station_id::text = $2 FOR UPDATE`,
		requestID, stationID).Scan(&person, &status)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if status != ReqPending {
		return FieldErrors{{"request", "This request is no longer waiting: it was " + status + "."}}
	}
	reason = strings.TrimSpace(reason)
	var why *string
	if !approve && reason != "" {
		why = &reason
	}
	newStatus := ReqDeclined
	if approve {
		if taken >= capacity {
			return errStationFull
		}
		if _, err := tx.Exec(ctx, `INSERT INTO station_members (station_id, organization_id, account_id, added_by) VALUES ($1, $2, $3, $4)`,
			stationID, org.ID, person, actorID); err != nil {
			return err
		}
		newStatus = ReqApproved
	}
	if _, err := tx.Exec(ctx, `UPDATE station_requests SET status = $1, reason = $2, decided_by = $3, decided_at = $4 WHERE id::text = $5`,
		newStatus, why, actorID, s.now(), requestID); err != nil {
		return err
	}
	if err := audit(ctx, tx, org.ID, actorID, "station_request."+newStatus, map[string]any{
		"event": eventID, "station": stationID, "request": requestID, "person": person,
	}); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	chair, err := s.GetProfile(ctx, org, actorID)
	if err != nil {
		return err
	}
	p, err := s.GetProfile(ctx, org, person)
	if err != nil {
		return err
	}
	link := s.site.OrgURL(org.Slug) + "events/" + eventID + "/stations/" + stationID
	msg := email.Message{To: p.Email}
	if approve {
		msg.Subject = "You are in " + name
		msg.Text = chair.Name + ", Station Chair, approved your request. You are a member of " + name + ".\n\n" + link + "\n"
	} else {
		msg.Subject = "Your request to join " + name
		body := "Request was declined."
		if why != nil {
			body = "Reason: " + *why
		}
		msg.Text = chair.Name + ", Station Chair, declined your request to join " + name + ".\n\n" + body + "\n\nYou may ask again:\n" + link + "\n"
	}
	return s.mail.Send(ctx, msg)
}
