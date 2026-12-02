package accounts

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

// Joining a station with approval (feature 11): the event-level checkbox sets
// every station and new stations follow it (5B.7); a request holds no spot and
// approving needs one (5B.6); the Station Chair decides, with an email and an
// optional reason (5B.4); a request may be withdrawn, lapses after the event
// board's wait, and may be sent again.
func TestStationRequests(t *testing.T) {
	s, box := newTestService(t)
	ctx := context.Background()
	org, _ := s.CreateOrganization(ctx, "Lincoln Elementary PTA", "lincolnpta", "admin@example.org")
	admin := adminOf(t, s, org)
	lead := confirmed(t, s, org, "lead@example.org", "lead")
	dana := confirmed(t, s, org, "dana@example.org", "dreyes")
	lee := confirmed(t, s, org, "lee@example.org", "lee")
	sam := confirmed(t, s, org, "sam@example.org", "sam")
	kim := confirmed(t, s, org, "kim@example.org", "kim")
	pat := confirmed(t, s, org, "pat@example.org", "pat")
	if err := s.SetRoles(ctx, org, admin, lead.ID, []string{RoleLeadership}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetPolicies(ctx, org, admin, Policies{ApproveRegistrations: false, Participation: "both"}); err != nil {
		t.Fatal(err)
	}
	e, _ := s.CreateEvent(ctx, org, admin, NewEvent{Name: "Halloween Bash", BoardCapacity: "3", BoardOrder: "chair_first"})
	if err := s.Appoint(ctx, org, lead.ID, e.ID, dana.ID, PositionChair); err != nil {
		t.Fatal(err)
	}
	if err := s.Appoint(ctx, org, dana.ID, e.ID, lee.ID, PositionMember); err != nil {
		t.Fatal(err)
	}
	cake, _ := s.CreateStation(ctx, org, lee.ID, e.ID, NewStation{Name: "Cake Walk", Capacity: "3", Chair: sam.ID})
	for _, p := range []string{kim.ID, pat.ID} {
		if err := s.RegisterForEvent(ctx, org, p, e.ID); err != nil {
			t.Fatal(err)
		}
	}

	// Only the event board sets it; the lapse must be 1 to 60 days.
	if _, err := s.SetStationApproval(ctx, org, kim.ID, e.ID, NewStationApproval{Approval: true, LapseDays: "5"}); !errors.Is(err, ErrForbidden) {
		t.Errorf("a participant set station approval: %v", err)
	}
	if _, err := s.SetStationApproval(ctx, org, lee.ID, e.ID, NewStationApproval{Approval: true, LapseDays: "0"}); fieldOf(err) != "lapse_days" {
		t.Errorf("0 days accepted: %v", err)
	}
	if a, err := s.SetStationApproval(ctx, org, lee.ID, e.ID, NewStationApproval{Approval: true, LapseDays: "2"}); err != nil || !a.Approval {
		t.Fatalf("set: %+v %v", a, err)
	}
	d, _ := s.GetStation(ctx, org, kim.ID, e.ID, cake.ID)
	if d.Station.JoinMode != JoinWithApproval || d.CanJoin || !d.CanRequest {
		t.Fatalf("the event checkbox did not reach Cake Walk: %+v", d)
	}
	// A new station matches the event checkbox; one may be set otherwise.
	bake, _ := s.CreateStation(ctx, org, lee.ID, e.ID, NewStation{Name: "Bake Sale", Capacity: "2", Chair: sam.ID})
	no := false
	ring, _ := s.CreateStation(ctx, org, lee.ID, e.ID, NewStation{Name: "Ring Toss", Capacity: "2", Chair: sam.ID, Approval: &no})
	if bake.JoinMode != JoinWithApproval || ring.JoinMode != JoinAtOnce {
		t.Errorf("new stations: Bake Sale %q, Ring Toss %q", bake.JoinMode, ring.JoinMode)
	}

	// Joining directly is refused; the request holds no spot.
	if err := s.AddToStation(ctx, org, kim.ID, e.ID, cake.ID, kim.ID); fieldOf(err) != "person" {
		t.Errorf("joined an approval station directly: %v", err)
	}
	if err := s.RequestToJoin(ctx, org, kim.ID, e.ID, cake.ID); err != nil {
		t.Fatal(err)
	}
	if got := box.sent[len(box.sent)-1]; got.To != "sam@example.org" || !strings.Contains(got.Subject, "asks to join Cake Walk") {
		t.Errorf("chair's email: %+v", got)
	}
	if err := s.RequestToJoin(ctx, org, kim.ID, e.ID, cake.ID); fieldOf(err) != "person" {
		t.Errorf("a second waiting request: %v", err)
	}
	d, _ = s.GetStation(ctx, org, kim.ID, e.ID, cake.ID)
	if d.Station.Taken != 1 || d.MyRequest == nil || d.MyRequest.Status != ReqPending || d.CanRequest {
		t.Fatalf("waiting: taken %d, %+v", d.Station.Taken, d.MyRequest)
	}
	// Only the Station Chair decides.
	if _, err := s.GetStationRequests(ctx, org, lee.ID, e.ID, cake.ID); !errors.Is(err, ErrForbidden) {
		t.Errorf("a board member opened the requests: %v", err)
	}
	q, err := s.GetStationRequests(ctx, org, sam.ID, e.ID, cake.ID)
	if err != nil || len(q.Waiting) != 1 {
		t.Fatalf("requests: %+v %v", q, err)
	}
	// Declined with a reason; asking again is allowed.
	if err := s.DecideRequest(ctx, org, sam.ID, e.ID, cake.ID, q.Waiting[0].ID, false, "Full of helpers this year"); err != nil {
		t.Fatal(err)
	}
	if got := box.sent[len(box.sent)-1]; got.To != "kim@example.org" || !strings.Contains(got.Text, "Full of helpers this year") {
		t.Errorf("decline email: %+v", got)
	}
	if err := s.DecideRequest(ctx, org, sam.ID, e.ID, cake.ID, q.Waiting[0].ID, true, ""); fieldOf(err) != "request" {
		t.Errorf("decided twice: %v", err)
	}
	if err := s.RequestToJoin(ctx, org, kim.ID, e.ID, cake.ID); err != nil {
		t.Fatal(err)
	}
	q, _ = s.GetStationRequests(ctx, org, sam.ID, e.ID, cake.ID)
	if q.Waiting[0].DeclinedBefore != 1 {
		t.Errorf("declined before: %d", q.Waiting[0].DeclinedBefore)
	}
	if err := s.DecideRequest(ctx, org, sam.ID, e.ID, cake.ID, q.Waiting[0].ID, true, ""); err != nil {
		t.Fatal(err)
	}
	d, _ = s.GetStation(ctx, org, kim.ID, e.ID, cake.ID)
	if !d.Station.YouAreIn || d.Station.Taken != 2 {
		t.Errorf("approved but not in: %+v", d.Station)
	}

	// Withdrawing, then lapsing after the board's 2 days.
	if err := s.RequestToJoin(ctx, org, pat.ID, e.ID, bake.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.WithdrawRequest(ctx, org, pat.ID, e.ID, bake.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.RequestToJoin(ctx, org, pat.ID, e.ID, bake.ID); err != nil {
		t.Fatal(err)
	}
	s.now = func() time.Time { return time.Now().Add(49 * time.Hour) }
	r, _ := s.MyStationRequest(ctx, org, pat.ID, bake.ID)
	if r == nil || r.Status != ReqLapsed {
		t.Fatalf("not lapsed after 2 days: %+v", r)
	}
	s.now = time.Now

	// Approving needs an open spot: Bake Sale has 2, the chair and Lee.
	if err := s.AddToStation(ctx, org, sam.ID, e.ID, bake.ID, lee.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.RequestToJoin(ctx, org, pat.ID, e.ID, bake.ID); fieldOf(err) != "person" {
		t.Errorf("a request to a full station: %v", err)
	}

	// Unchecking the event box sets every station back to joining at once.
	if _, err := s.SetStationApproval(ctx, org, lee.ID, e.ID, NewStationApproval{Approval: false, LapseDays: "5"}); err != nil {
		t.Fatal(err)
	}
	d, _ = s.GetStation(ctx, org, pat.ID, e.ID, cake.ID)
	if d.Station.JoinMode != JoinAtOnce || !d.CanJoin {
		t.Errorf("unchecked: %+v", d.Station)
	}
}
