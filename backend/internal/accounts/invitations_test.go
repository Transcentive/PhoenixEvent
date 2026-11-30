package accounts

import (
	"context"
	"errors"
	"regexp"
	"testing"
)

var inviteLink = regexp.MustCompile(`invitation\?token=(\S+)`)

func lastToken(t *testing.T, box *outbox) string {
	t.Helper()
	m := inviteLink.FindStringSubmatch(box.sent[len(box.sent)-1].Text)
	if m == nil {
		t.Fatalf("no invitation link in %q", box.sent[len(box.sent)-1].Text)
	}
	return m[1]
}

// Invitations (4A.11): who may send, to which events, by member or email;
// accepting registers once registration opens, following the approval
// policy; a link is accepted once.
func TestInvitations(t *testing.T) {
	s, box := newTestService(t)
	ctx := context.Background()
	org, _ := s.CreateOrganization(ctx, "Lincoln Elementary PTA", "lincolnpta", "admin@example.org")
	admin := adminOf(t, s, org)
	lead := confirmed(t, s, org, "lead@example.org", "lead")
	dana := confirmed(t, s, org, "dana@example.org", "dreyes")
	lee := confirmed(t, s, org, "lee@example.org", "lee")
	sam := confirmed(t, s, org, "sam@example.org", "sam")
	if err := s.SetRoles(ctx, org, admin, lead.ID, []string{RoleLeadership}); err != nil {
		t.Fatal(err)
	}
	e, _ := s.CreateEvent(ctx, org, admin, NewEvent{Name: "Halloween Bash", BoardCapacity: "3", BoardOrder: "chair_first"})

	// Sam holds no seat and no role: nothing to invite to.
	o, err := s.InvitationOptions(ctx, org, sam.ID)
	if err != nil || len(o.Events) != 0 || o.CanAccount {
		t.Fatalf("Sam's options: %+v %v", o, err)
	}
	if err := s.SendInvitation(ctx, org, sam.ID, NewInvitation{Kind: InviteJoinEvent, Event: e.ID, Person: lee.ID}); fieldOf(err) != "event" {
		t.Errorf("Sam invited: %v", err)
	}
	// Organization Leadership invites to any event before registration opens.
	if err := s.SendInvitation(ctx, org, lead.ID, NewInvitation{Kind: InviteJoinEvent, Event: e.ID, Person: sam.ID}); err != nil {
		t.Fatal(err)
	}
	if got := box.sent[len(box.sent)-1]; got.To != "sam@example.org" {
		t.Errorf("sent to %q", got.To)
	}
	raw := lastToken(t, box)
	inv, err := s.GetInvitation(ctx, org, raw)
	if err != nil || inv.State != "open" || inv.EventName == nil || *inv.EventName != "Halloween Bash" {
		t.Fatalf("invitation: %+v %v", inv, err)
	}
	if _, err := s.AcceptInvitation(ctx, org, sam.ID, raw); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AcceptInvitation(ctx, org, sam.ID, raw); fieldOf(err) != "invitation" {
		t.Errorf("accepted twice: %v", err)
	}
	st, _ := s.Registration(ctx, org, sam.ID, e.ID)
	if st.Registration != nil {
		t.Fatalf("registered before registration opened: %+v", st.Registration)
	}
	// Forming the board opens registration; Sam's registration waits for
	// approval, the starting policy.
	if err := s.Appoint(ctx, org, lead.ID, e.ID, dana.ID, PositionChair); err != nil {
		t.Fatal(err)
	}
	if err := s.Appoint(ctx, org, dana.ID, e.ID, lee.ID, PositionMember); err != nil {
		t.Fatal(err)
	}
	st, _ = s.Registration(ctx, org, sam.ID, e.ID)
	if st.Registration == nil || st.Registration.Status != RegPending {
		t.Fatalf("not registered once the board formed: %+v", st)
	}
	// A board member invites by email someone with no account, to the event
	// and to set up an account; the account invitation refuses an existing
	// member.
	if err := s.SendInvitation(ctx, org, lee.ID, NewInvitation{Kind: InviteJoinEvent, Event: e.ID, Email: "kim@example.org"}); err != nil {
		t.Fatal(err)
	}
	if err := s.SendInvitation(ctx, org, lee.ID, NewInvitation{Kind: InviteAccount, Email: "Sam@Example.org"}); fieldOf(err) != "email" {
		t.Errorf("account invitation to an existing member: %v", err)
	}
	if err := s.SendInvitation(ctx, org, lee.ID, NewInvitation{Kind: InviteAccount, Email: "pat@example.org"}); err != nil {
		t.Fatal(err)
	}
	// Another organization does not reach the link.
	other, _ := s.CreateOrganization(ctx, "Maple Grove Swim Club", "maplegrove", "admin@example.org")
	if _, err := s.GetInvitation(ctx, other, raw); !errors.Is(err, ErrNotFound) {
		t.Errorf("reached across organizations: %v", err)
	}
}
