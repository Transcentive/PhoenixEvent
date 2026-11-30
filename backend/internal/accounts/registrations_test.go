package accounts

import (
	"context"
	"errors"
	"testing"
)

// Register for event (feature 6): opens once the board is formed; approval by
// the event board where O3 asks, first answer counts; three attempts; a seat
// holder does not cancel; full stations do not stop it; participants only see
// the participants list.
func TestRegistration(t *testing.T) {
	s, box := newTestService(t)
	ctx := context.Background()
	org, _ := s.CreateOrganization(ctx, "Lincoln Elementary PTA", "lincolnpta", "admin@example.org")
	admin := adminOf(t, s, org)
	lead := confirmed(t, s, org, "lead@example.org", "lead")
	dana := confirmed(t, s, org, "dana@example.org", "dreyes")
	lee := confirmed(t, s, org, "lee@example.org", "lee")
	sam := confirmed(t, s, org, "sam@example.org", "sam")
	kim := confirmed(t, s, org, "kim@example.org", "kim")
	if err := s.SetRoles(ctx, org, admin, lead.ID, []string{RoleLeadership}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetPolicies(ctx, org, admin, Policies{ApproveRegistrations: true, Participation: "both"}); err != nil {
		t.Fatal(err)
	}
	e, _ := s.CreateEvent(ctx, org, admin, NewEvent{Name: "Halloween Bash", BoardCapacity: "3", BoardOrder: "chair_first"})

	if err := s.RegisterForEvent(ctx, org, sam.ID, e.ID); fieldOf(err) != "registration" {
		t.Errorf("registered before the board was formed: %v", err)
	}
	if err := s.Appoint(ctx, org, lead.ID, e.ID, dana.ID, PositionChair); err != nil {
		t.Fatal(err)
	}
	if err := s.Appoint(ctx, org, dana.ID, e.ID, lee.ID, PositionMember); err != nil {
		t.Fatal(err)
	}
	// Its one station is full; registration goes through all the same (5H).
	if _, err := s.CreateStation(ctx, org, dana.ID, e.ID, NewStation{Name: "Cake Walk", Capacity: "1", Chair: dana.ID}); err != nil {
		t.Fatal(err)
	}
	if err := s.RegisterForEvent(ctx, org, sam.ID, e.ID); err != nil {
		t.Fatal(err)
	}
	st, err := s.Registration(ctx, org, sam.ID, e.ID)
	if err != nil || st.Registration.Status != RegPending || st.Participant || !st.CanCancel || !st.EveryStationFull {
		t.Fatalf("after registering: %+v %v", st, err)
	}
	if err := s.RegisterForEvent(ctx, org, sam.ID, e.ID); fieldOf(err) != "registration" {
		t.Errorf("registered twice: %v", err)
	}
	if _, err := s.ApprovalQueue(ctx, org, sam.ID, e.ID); !errors.Is(err, ErrForbidden) {
		t.Errorf("an applicant opened the queue: %v", err)
	}
	if _, err := s.EventParticipants(ctx, org, sam.ID, e.ID); !errors.Is(err, ErrForbidden) {
		t.Errorf("a waiting applicant opened the participants list: %v", err)
	}
	// Organization Administrators and Organization Leadership open it too
	// (owner's ruling of November 30, 2026).
	for _, who := range []string{admin, lead.ID} {
		if _, err := s.EventParticipants(ctx, org, who, e.ID); err != nil {
			t.Errorf("officer refused the participants list: %v", err)
		}
		if st, _ := s.Registration(ctx, org, who, e.ID); !st.CanSeeParticipants {
			t.Errorf("officer not offered the participants list")
		}
	}
	q, err := s.ApprovalQueue(ctx, org, lee.ID, e.ID)
	if err != nil || len(q.Waiting) != 1 {
		t.Fatalf("queue: %+v %v", q, err)
	}
	sent := len(box.sent)
	if err := s.DecideRegistration(ctx, org, lee.ID, e.ID, q.Waiting[0].ID, true); err != nil {
		t.Fatal(err)
	}
	if len(box.sent) != sent+1 || box.sent[len(box.sent)-1].To != "sam@example.org" {
		t.Error("no email on approval")
	}
	if err := s.DecideRegistration(ctx, org, dana.ID, e.ID, q.Waiting[0].ID, false); err == nil || err.Error() == "" || fieldOf(err) != "registration" {
		t.Errorf("a second answer changed it: %v", err)
	}
	p, err := s.EventParticipants(ctx, org, sam.ID, e.ID)
	if err != nil || len(p.Participants) != 3 {
		t.Fatalf("participants: %+v %v", p, err)
	}
	for _, x := range p.Participants {
		if x.Unassigned != (x.ID == sam.ID) {
			t.Errorf("unassigned pool: %+v", x)
		}
	}
	mine, err := s.MyRegistrations(ctx, org, sam.ID)
	if err != nil || len(mine) != 1 || mine[0].Status != RegApproved || !mine[0].CanCancel {
		t.Fatalf("my registrations: %+v %v", mine, err)
	}
	members, _ := s.Members(ctx, org, admin)
	if len(members) != 3 {
		t.Errorf("Members lists %d, want the board and the registrant", len(members))
	}
	if err := s.CancelRegistration(ctx, org, dana.ID, e.ID); fieldOf(err) != "registration" {
		t.Errorf("a seat holder cancelled: %v", err)
	}

	// Three attempts: two cancellations and a decline, and no fourth.
	if err := s.CancelRegistration(ctx, org, sam.ID, e.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.RegisterForEvent(ctx, org, sam.ID, e.ID); err != nil {
		t.Fatal(err)
	}
	q, _ = s.ApprovalQueue(ctx, org, lee.ID, e.ID)
	if err := s.DecideRegistration(ctx, org, lee.ID, e.ID, q.Waiting[0].ID, false); err != nil {
		t.Fatal(err)
	}
	if err := s.RegisterForEvent(ctx, org, sam.ID, e.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.CancelRegistration(ctx, org, sam.ID, e.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.RegisterForEvent(ctx, org, sam.ID, e.ID); fieldOf(err) != "registration" {
		t.Errorf("a fourth attempt: %v", err)
	}

	// Without approval a registration is approved at once, and its holder
	// signs up for a station; cancelling leaves the station.
	if _, err := s.SetPolicies(ctx, org, admin, Policies{Participation: "registrants"}); err != nil {
		t.Fatal(err)
	}
	ring, _ := s.CreateStation(ctx, org, dana.ID, e.ID, NewStation{Name: "Ring Toss", Capacity: "3", Chair: lee.ID})
	if err := s.RegisterForEvent(ctx, org, kim.ID, e.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.AddToStation(ctx, org, kim.ID, e.ID, ring.ID, kim.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.CancelRegistration(ctx, org, kim.ID, e.ID); err != nil {
		t.Fatal(err)
	}
	d, _ := s.GetStation(ctx, org, lee.ID, e.ID, ring.ID)
	if d.Station.Taken != 1 {
		t.Errorf("cancelled, still in the station: %d", d.Station.Taken)
	}
	// Subscribers only: no registration (7C.4).
	if _, err := s.SetPolicies(ctx, org, admin, Policies{Participation: "subscribers"}); err != nil {
		t.Fatal(err)
	}
	if err := s.RegisterForEvent(ctx, org, kim.ID, e.ID); fieldOf(err) != "registration" {
		t.Errorf("registered with subscribers only: %v", err)
	}
}
