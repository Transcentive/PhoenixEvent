package accounts

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Transcentive/PhoenixEvent/backend/internal/email"
	"github.com/Transcentive/PhoenixEvent/backend/internal/token"
)

// Invitations (4A.11; D6, Invite member). Two types: an invitation to join an
// event, and an invitation to set up an organization member account. It may
// go to anyone in the organization; a person O2 does not list is invited by
// email. Accepting an invitation to join an event registers the person, at
// once if registration is open, otherwise once it opens; the registration
// follows the organization's approval policy like any other. An invitation
// never counts toward the limit. The link works until it is accepted and
// expires after 7 days (8A.2).

const (
	InviteJoinEvent = "join_event"
	InviteAccount   = "account"

	InvitationLifetime = 7 * 24 * time.Hour
)

// InviteOptions is what D6 offers the person sending.
type InviteOptions struct {
	// Events: those the sender may invite to (4A.11, 7B.6).
	Events     []Candidate `json:"events"`
	CanAccount bool        `json:"can_invite_account"`
	// Members: the people O2 lists, to choose from.
	Members []Candidate `json:"members"`
}

// mayInviteTo: once registration is open, any participant, the Event
// Administrator, Event Board Chair and Event Board Members; before it opens,
// only those holding a seat. Organization Leadership and Organization
// Administrators may invite to any event (4A.11).
func (s *Service) mayInviteTo(ctx context.Context, db execQuerier, org *Organization, actorID, eventID string, officer bool) (bool, error) {
	if officer {
		return true, nil
	}
	seat, err := onEventBoard(ctx, db, eventID, actorID)
	if err != nil || seat {
		return seat, err
	}
	open, err := boardFormed(ctx, db, eventID)
	if err != nil || !open {
		return false, err
	}
	return isParticipant(ctx, db, eventID, actorID)
}

func (s *Service) isOfficer(ctx context.Context, org *Organization, actorID string) (bool, error) {
	roles, err := s.RolesOf(ctx, org, actorID)
	if err != nil {
		return false, err
	}
	return len(roles) > 0, nil
}

// InvitationOptions opens D6.
func (s *Service) InvitationOptions(ctx context.Context, org *Organization, actorID string) (*InviteOptions, error) {
	officer, err := s.isOfficer(ctx, org, actorID)
	if err != nil {
		return nil, err
	}
	events, err := s.Events(ctx, org, actorID)
	if err != nil {
		return nil, err
	}
	out := &InviteOptions{Events: []Candidate{}, Members: []Candidate{}, CanAccount: officer}
	for _, e := range events {
		ok, err := s.mayInviteTo(ctx, s.db, org, actorID, e.ID, officer)
		if err != nil {
			return nil, err
		}
		if ok {
			out.Events = append(out.Events, Candidate{ID: e.ID, Name: e.Name})
		}
		// The Event Board and any event participant also invite to set up an
		// account (4A.11).
		if !out.CanAccount {
			if out.CanAccount, err = isParticipant(ctx, s.db, e.ID, actorID); err != nil {
				return nil, err
			}
		}
	}
	members, err := s.Members(ctx, org, actorID)
	if err != nil {
		return nil, err
	}
	for _, m := range members {
		if m.ID != actorID {
			out.Members = append(out.Members, Candidate{ID: m.ID, Name: m.Name})
		}
	}
	return out, nil
}

// NewInvitation is what D6 sends: a person O2 lists, or an email address.
type NewInvitation struct {
	Kind   string `json:"kind"`
	Event  string `json:"event"`
	Person string `json:"person"`
	Email  string `json:"email"`
}

// SendInvitation is D6's Send invitation.
func (s *Service) SendInvitation(ctx context.Context, org *Organization, actorID string, in NewInvitation) error {
	opts, err := s.InvitationOptions(ctx, org, actorID)
	if err != nil {
		return err
	}
	var fe FieldErrors
	var eventID *string
	eventName := ""
	switch in.Kind {
	case InviteJoinEvent:
		for _, e := range opts.Events {
			if e.ID == in.Event {
				eventID, eventName = &e.ID, e.Name
			}
		}
		if eventID == nil {
			fe = append(fe, FieldError{"event", "Choose an event."})
		}
	case InviteAccount:
		if !opts.CanAccount {
			return ErrForbidden
		}
	default:
		fe = append(fe, FieldError{"kind", "Choose the invitation."})
	}
	var recipient *string
	addr := ""
	switch {
	case strings.TrimSpace(in.Person) != "":
		p, err := s.GetProfile(ctx, org, in.Person)
		if errors.Is(err, ErrNotFound) {
			fe = append(fe, FieldError{"person", "Choose a member."})
		} else if err != nil {
			return err
		} else {
			recipient, addr = &p.ID, p.Email
		}
	default:
		a, err := normalizeEmail(in.Email)
		if err != nil {
			fe = append(fe, FieldError{"email", "Enter an email address, such as dana@example.org."})
		}
		addr = a
		if err == nil {
			var id string
			err := s.db.QueryRow(ctx, `SELECT id FROM accounts WHERE organization_id = $1 AND lower(email) = lower($2)`, org.ID, a).Scan(&id)
			if err == nil {
				recipient = &id
			} else if !errors.Is(err, pgx.ErrNoRows) {
				return err
			}
		}
	}
	if len(fe) == 0 && in.Kind == InviteAccount && recipient != nil {
		fe = append(fe, FieldError{"email", "This person already has an account at " + org.Name + "."})
	}
	if len(fe) > 0 {
		return fe
	}
	raw, err := token.Secret()
	if err != nil {
		return err
	}
	sender, err := s.GetProfile(ctx, org, actorID)
	if err != nil {
		return err
	}
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	now := s.now()
	var id string
	if err := tx.QueryRow(ctx, `
		INSERT INTO invitations (organization_id, kind, event_id, sent_by, recipient_account, email, token_hash, created_at, expires_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9) RETURNING id`,
		org.ID, in.Kind, eventID, actorID, recipient, addr, token.Hash(raw), now, now.Add(InvitationLifetime)).Scan(&id); err != nil {
		return err
	}
	if err := audit(ctx, tx, org.ID, actorID, "invitation.sent", map[string]any{"invitation": id, "kind": in.Kind, "event": eventID, "email": addr}); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	link := s.site.OrgURL(org.Slug) + "invitation?token=" + raw
	subject := sender.Name + " invites you to set up your account at " + org.Name
	what := "to set up an organization member account on the " + org.Name + " website"
	if in.Kind == InviteJoinEvent {
		subject = sender.Name + " invites you to join " + eventName
		what = "to join " + eventName + ", an event of " + org.Name
	}
	return s.mail.Send(ctx, email.Message{
		To:      addr,
		Subject: subject,
		Text: sender.Name + " invites you " + what + " on PhoenixEvent.\n\n" +
			"Open this link to accept:\n" + link + "\n\n" +
			"The link works until you accept and expires after 7 days.\n",
	})
}

// Invitation is what the invitation page shows, signed in or not.
type Invitation struct {
	Kind      string  `json:"kind"`
	EventID   *string `json:"event_id"`
	EventName *string `json:"event_name"`
	Sender    string  `json:"sender"`
	Email     string  `json:"email"`
	// State: "open", "accepted" or "expired".
	State string `json:"state"`
}

func (s *Service) invitationByToken(ctx context.Context, db execQuerier, org *Organization, raw string, lock bool) (id string, inv *Invitation, sender string, err error) {
	q := `SELECT i.id, i.kind, i.event_id, e.name, i.sent_by, i.email, i.expires_at, i.accepted_at IS NOT NULL
		FROM invitations i LEFT JOIN events e ON e.id = i.event_id
		WHERE i.organization_id = $1 AND i.token_hash = $2`
	if lock {
		q += ` FOR UPDATE OF i`
	}
	inv = &Invitation{}
	var expires time.Time
	var accepted bool
	err = db.QueryRow(ctx, q, org.ID, token.Hash(raw)).Scan(&id, &inv.Kind, &inv.EventID, &inv.EventName, &sender, &inv.Email, &expires, &accepted)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil, "", ErrNotFound
	}
	if err != nil {
		return "", nil, "", err
	}
	switch {
	case accepted:
		inv.State = "accepted"
	case s.now().After(expires):
		inv.State = "expired"
	default:
		inv.State = "open"
	}
	p, err := s.GetProfile(ctx, org, sender)
	if err != nil {
		return "", nil, "", err
	}
	inv.Sender = p.Name
	return id, inv, sender, nil
}

// GetInvitation opens the invitation page.
func (s *Service) GetInvitation(ctx context.Context, org *Organization, raw string) (*Invitation, error) {
	_, inv, _, err := s.invitationByToken(ctx, s.db, org, raw, false)
	return inv, err
}

// AcceptInvitation accepts for the signed-in person. An invitation to join an
// event registers them now if registration is open, or once it opens.
func (s *Service) AcceptInvitation(ctx context.Context, org *Organization, actorID, raw string) (*Invitation, error) {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	id, inv, _, err := s.invitationByToken(ctx, tx, org, raw, true)
	if err != nil {
		return nil, err
	}
	if inv.State != "open" {
		return nil, FieldErrors{{"invitation", "This invitation was already accepted or has expired."}}
	}
	if _, err := tx.Exec(ctx, `UPDATE invitations SET accepted_by = $1, accepted_at = $2 WHERE id = $3`, actorID, s.now(), id); err != nil {
		return nil, err
	}
	if err := audit(ctx, tx, org.ID, actorID, "invitation.accepted", map[string]any{"invitation": id}); err != nil {
		return nil, err
	}
	if inv.EventID != nil {
		if err := s.registerAccepted(ctx, tx, org, *inv.EventID); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	inv.State = "accepted"
	return inv, nil
}

// registerAccepted registers everyone who accepted an invitation to the event
// and is yet to be registered, once registration is open (4A.11). Each
// registration follows the approval policy; a person already a participant,
// already registered or out of attempts is left as they are.
func (s *Service) registerAccepted(ctx context.Context, tx pgx.Tx, org *Organization, eventID string) error {
	open, err := boardFormed(ctx, tx, eventID)
	if err != nil || !open {
		return err
	}
	rows, err := tx.Query(ctx, `SELECT id, accepted_by FROM invitations WHERE event_id = $1 AND accepted_at IS NOT NULL AND registered_at IS NULL`, eventID)
	if err != nil {
		return err
	}
	type entry struct{ id, person string }
	list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (entry, error) {
		var x entry
		return x, r.Scan(&x.id, &x.person)
	})
	if err != nil {
		return err
	}
	for _, x := range list {
		st, err := s.registrationState(ctx, tx, org, x.person, eventID)
		if err != nil {
			return err
		}
		if st.CanRegister {
			status := RegApproved
			if st.ApprovalRequired {
				status = RegPending
			}
			if _, err := tx.Exec(ctx, `INSERT INTO registrations (organization_id, event_id, account_id, status) VALUES ($1, $2, $3, $4)`,
				org.ID, eventID, x.person, status); err != nil {
				return err
			}
			if err := audit(ctx, tx, org.ID, x.person, "registration.sent", map[string]any{"event": eventID, "invitation": x.id, "status": status}); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `UPDATE invitations SET registered_at = now() WHERE id = $1`, x.id); err != nil {
			return err
		}
	}
	return nil
}
