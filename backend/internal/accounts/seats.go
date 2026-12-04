package accounts

import (
	"context"
	"errors"
	"slices"

	"github.com/jackc/pgx/v5"

	"github.com/Transcentive/PhoenixEvent/backend/internal/email"
)

// Resigning a seat and replacing a Station Chair (5D.3), built December 3,
// 2026 at the owner's direction.

// ReplaceTermination: the fourth reason for replacing a seat holder
// (5D.3, owner's ruling of November 11, 2026).
const ReplaceTermination = "termination"

// Seats a person resigns from themselves.
const (
	SeatBoard   = "board"
	SeatStation = "station"
)

// keepParticipant: a person who resigns a seat stays a participant of the
// event (5D.3). When the seat was all that made them one, their place is
// kept by an approved registration, recorded as kept on resigning.
func keepParticipant(ctx context.Context, tx pgx.Tx, org *Organization, eventID, personID string) error {
	ok, err := isParticipant(ctx, tx, eventID, personID)
	if err != nil || ok {
		return err
	}
	tag, err := tx.Exec(ctx, `
		UPDATE registrations SET status = 'approved', decided_by = $3, decided_position = 'kept on resigning a seat', decided_at = now()
		WHERE event_id::text = $1 AND account_id::text = $2 AND status = 'pending'`, eventID, personID, personID)
	if err != nil || tag.RowsAffected() > 0 {
		return err
	}
	_, err = tx.Exec(ctx, `
		INSERT INTO registrations (organization_id, event_id, account_id, status, decided_by, decided_position, decided_at)
		VALUES ($1, $2, $3, 'approved', $3, 'kept on resigning a seat', now())`, org.ID, eventID, personID)
	return err
}

// ResignSeat: a person resigns a seat they hold and stays a participant
// (5D.3). Board Members, the Deputy Board Chair and the Event Administrator
// leave the board. A Station Chair keeps their spot in the station, which is
// then closed, marked "No Station Chair", until it has a chair (5B.1). The
// Event Chair resigns through Replace chair (D2), which Organization
// Leadership records, so the board is never left without a chair
// (Proposed).
func (s *Service) ResignSeat(ctx context.Context, org *Organization, actorID, eventID, seat, stationID string) error {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err := lockEvent(ctx, tx, org, eventID); err != nil {
		return err
	}
	detail := map[string]any{"event": eventID}
	switch seat {
	case SeatBoard:
		p, err := positionOf(ctx, tx, eventID, actorID)
		if err != nil {
			return err
		}
		switch p {
		case "":
			return ErrNotFound
		case PositionChair:
			return FieldErrors{{"seat", "To resign as Event Chair, tell Organization Leadership. They record it with Replace chair, and you stay on the board as a Board Member."}}
		}
		if _, err := tx.Exec(ctx, `DELETE FROM event_board WHERE event_id::text = $1 AND account_id::text = $2`, eventID, actorID); err != nil {
			return err
		}
		detail["position"] = p
	case SeatStation:
		_, _, chair, _, err := lockStation(ctx, tx, org, eventID, stationID)
		if err != nil {
			return err
		}
		if chair == nil || *chair != actorID {
			return ErrNotFound
		}
		if _, err := tx.Exec(ctx, `UPDATE stations SET chair_account_id = NULL, chair_vacated_at = now() WHERE id::text = $1`, stationID); err != nil {
			return err
		}
		detail["position"] = "station_chair"
		detail["station"] = stationID
	default:
		return ErrNotFound
	}
	if err := keepParticipant(ctx, tx, org, eventID, actorID); err != nil {
		return err
	}
	if err := audit(ctx, tx, org.ID, actorID, "seat.resigned", detail); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// VacateStationChair is D2, Replace chair, for a Station Chair (5D.3): the
// event board records why the chair leaves (resignation, an illness that
// leaves the chair unable to resign, or death; termination is the Event
// Chair's alone, as "every other position associated with an event"). The
// seat then opens, and is filled by offers or an election among the
// station's members (owner's rulings of December 3, 2026). A chair who
// resigns or is terminated keeps the spot (Proposed for termination); one
// replaced because of illness or death is no longer a participant of the
// event, unless another seat keeps them one.
func (s *Service) VacateStationChair(ctx context.Context, org *Organization, actorID, eventID, stationID, why string) error {
	if !slices.Contains([]string{ReplaceResigned, ReplaceTermination, ReplaceIllness, ReplaceDeath}, why) {
		return FieldErrors{{"why", "Choose why the chair is replaced."}}
	}
	p, err := positionOf(ctx, s.db, eventID, actorID)
	if err != nil {
		return err
	}
	if p == "" {
		return ErrForbidden
	}
	if why == ReplaceTermination && p != PositionChair {
		return FieldErrors{{"why", "Only the Event Chair terminates a Station Chair."}}
	}
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	_, _, chair, stationName, err := lockStation(ctx, tx, org, eventID, stationID)
	if err != nil {
		return err
	}
	if chair == nil {
		return FieldErrors{{"why", "This station has no Station Chair."}}
	}
	previous := *chair
	if _, err := tx.Exec(ctx, `UPDATE stations SET chair_account_id = NULL, chair_vacated_at = now() WHERE id::text = $1`, stationID); err != nil {
		return err
	}
	if why == ReplaceIllness || why == ReplaceDeath {
		// The person replaced does not keep their place as a participant.
		if _, err := tx.Exec(ctx, `
			DELETE FROM station_members m USING stations s
			WHERE s.id = m.station_id AND s.event_id::text = $1 AND m.account_id::text = $2`, eventID, previous); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			UPDATE registrations SET status = 'cancelled', cancelled_at = now()
			WHERE event_id::text = $1 AND account_id::text = $2 AND status IN ('pending', 'approved')`, eventID, previous); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			UPDATE station_requests r SET status = 'withdrawn', decided_at = now() FROM stations s
			WHERE s.id = r.station_id AND s.event_id::text = $1 AND r.account_id::text = $2 AND r.status = 'pending'`, eventID, previous); err != nil {
			return err
		}
	} else if err := keepParticipant(ctx, tx, org, eventID, previous); err != nil {
		return err
	}
	if err := audit(ctx, tx, org.ID, actorID, "station.chair_vacated", map[string]any{
		"event": eventID, "station": stationID, "previous": previous, "why": why,
	}); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	if why != ReplaceTermination {
		return nil
	}
	e, err := s.event(ctx, s.db, org, eventID)
	if err != nil {
		return err
	}
	op, err := s.GetProfile(ctx, org, previous)
	if errors.Is(err, ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	return s.mail.Send(ctx, email.Message{
		To:      op.Email,
		Subject: "You are no longer Station Chair of " + stationName + " at " + e.Name,
		Text: "The Event Chair of " + e.Name + ", " + org.Name + ", ended your seat as Station Chair of " + stationName + ".\n\n" +
			"You keep your spot in the station and are still a participant of " + e.Name + ". See the station at " +
			s.site.OrgURL(org.Slug) + "events/" + e.ID + "/stations/" + stationID + "\n",
	})
}
