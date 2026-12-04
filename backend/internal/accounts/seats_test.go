package accounts

import (
	"context"
	"errors"
	"testing"
)

// Resigning a seat and replacing a Station Chair (5D.3).
func TestSeats(t *testing.T) {
	s, _ := newTestService(t)
	ctx := context.Background()
	org, _ := s.CreateOrganization(ctx, "Lincoln Elementary PTA", "lincolnpta", "admin@example.org")
	admin := adminOf(t, s, org)
	lead := confirmed(t, s, org, "lead@example.org", "lead")
	dana := confirmed(t, s, org, "dana@example.org", "dreyes")
	lee := confirmed(t, s, org, "lee@example.org", "lee")
	sam := confirmed(t, s, org, "sam@example.org", "sam")
	kim := confirmed(t, s, org, "kim@example.org", "kim")
	ana := confirmed(t, s, org, "ana@example.org", "ana")
	if err := s.SetRoles(ctx, org, admin, lead.ID, []string{RoleLeadership}); err != nil {
		t.Fatal(err)
	}
	e, _ := s.CreateEvent(ctx, org, admin, NewEvent{Name: "Halloween Bash", BoardCapacity: "3", BoardOrder: "chair_first"})
	if err := s.Appoint(ctx, org, lead.ID, e.ID, dana.ID, PositionChair); err != nil {
		t.Fatal(err)
	}
	if err := s.Appoint(ctx, org, dana.ID, e.ID, lee.ID, PositionMember); err != nil {
		t.Fatal(err)
	}
	fp, err := s.CreateStation(ctx, org, dana.ID, e.ID, NewStation{Name: "Face Painting", Capacity: "4", Chair: sam.ID})
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{kim.ID, ana.ID} {
		if err := s.RegisterForEvent(ctx, org, p, e.ID); err != nil {
			t.Fatal(err)
		}
		q, _ := s.ApprovalQueue(ctx, org, dana.ID, e.ID)
		if err := s.DecideRegistration(ctx, org, dana.ID, e.ID, q.Waiting[0].ID, true); err != nil {
			t.Fatal(err)
		}
		if err := s.AddToStation(ctx, org, sam.ID, e.ID, fp.ID, p); err != nil {
			t.Fatal(err)
		}
	}

	// The Event Chair resigns through Replace chair, not by themselves.
	if err := s.ResignSeat(ctx, org, dana.ID, e.ID, SeatBoard, ""); fieldOf(err) != "seat" {
		t.Errorf("the Event Chair resigned alone: %v", err)
	}
	// A Board Member resigns and stays a participant; then may cancel.
	if err := s.CancelRegistration(ctx, org, lee.ID, e.ID); fieldOf(err) != "registration" {
		t.Errorf("a seat holder cancelled: %v", err)
	}
	if err := s.ResignSeat(ctx, org, lee.ID, e.ID, SeatBoard, ""); err != nil {
		t.Fatal(err)
	}
	if p, _ := positionOf(ctx, s.db, e.ID, lee.ID); p != "" {
		t.Errorf("Lee still holds %q", p)
	}
	if ok, _ := isParticipant(ctx, s.db, e.ID, lee.ID); !ok {
		t.Error("Lee is no longer a participant after resigning")
	}
	if err := s.CancelRegistration(ctx, org, lee.ID, e.ID); err != nil {
		t.Errorf("Lee could not cancel after resigning: %v", err)
	}

	// Replace chair opens the seat; termination is the Event Chair's.
	if err := s.VacateStationChair(ctx, org, kim.ID, e.ID, fp.ID, ReplaceResigned); !errors.Is(err, ErrForbidden) {
		t.Errorf("someone off the board replaced the chair: %v", err)
	}
	if err := s.VacateStationChair(ctx, org, dana.ID, e.ID, fp.ID, ReplaceTermination); err != nil {
		t.Fatal(err)
	}
	d, _ := s.GetStation(ctx, org, sam.ID, e.ID, fp.ID)
	if d.Station.ChairID != nil || d.Station.Status != "closed" || !d.Station.YouAreIn {
		t.Errorf("after termination: %+v", d.Station)
	}

	// Offers: the station's members one at a time, in PhoenixEvent.
	if err := s.OfferStationChair(ctx, org, dana.ID, e.ID, fp.ID, dana.ID); fieldOf(err) != "person" {
		t.Errorf("offered outside the station while members have not declined: %v", err)
	}
	if err := s.OfferStationChair(ctx, org, dana.ID, e.ID, fp.ID, kim.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.OfferStationChair(ctx, org, dana.ID, e.ID, fp.ID, ana.ID); fieldOf(err) != "person" {
		t.Errorf("a second offer while one waits: %v", err)
	}
	if err := s.AnswerChairOffer(ctx, org, kim.ID, e.ID, fp.ID, false); err != nil {
		t.Fatal(err)
	}
	for _, m := range []string{sam.ID, ana.ID} {
		if err := s.OfferStationChair(ctx, org, dana.ID, e.ID, fp.ID, m); err != nil {
			t.Fatal(err)
		}
		if err := s.AnswerChairOffer(ctx, org, m, e.ID, fp.ID, false); err != nil {
			t.Fatal(err)
		}
	}
	// Every member declined: the event's other participants, by offer or by
	// volunteering.
	sc, err := s.GetSuccession(ctx, org, dana.ID, e.ID, fp.ID)
	if err != nil || sc.Phase != "participants" {
		t.Fatalf("succession: %+v %v", sc, err)
	}
	if err := s.VolunteerForChair(ctx, org, dana.ID, e.ID, fp.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.AppointVolunteer(ctx, org, dana.ID, e.ID, fp.ID, dana.ID); err != nil {
		t.Fatal(err)
	}
	d, _ = s.GetStation(ctx, org, dana.ID, e.ID, fp.ID)
	if d.Station.ChairID == nil || *d.Station.ChairID != dana.ID || !d.Station.YouAreIn {
		t.Errorf("Dana as chair: %+v", d.Station)
	}

	// Illness: the person replaced is no longer a participant; then the
	// members elect, first in a vote that ties, then in one that does not.
	if err := s.VacateStationChair(ctx, org, dana.ID, e.ID, fp.ID, ReplaceResigned); err != nil {
		t.Fatal(err)
	}
	if err := s.StartVote(ctx, org, sam.ID, e.ID, fp.ID); err != nil {
		t.Fatal(err)
	}
	_ = s.CastVote(ctx, org, sam.ID, e.ID, fp.ID, kim.ID)
	_ = s.CastVote(ctx, org, kim.ID, e.ID, fp.ID, ana.ID)
	if who, err := s.CloseVote(ctx, org, sam.ID, e.ID, fp.ID); err != nil || who != "" {
		t.Errorf("a tie elected %q: %v", who, err)
	}
	if err := s.StartVote(ctx, org, kim.ID, e.ID, fp.ID); err != nil {
		t.Fatal(err)
	}
	for _, voter := range []string{sam.ID, kim.ID, ana.ID} {
		if err := s.CastVote(ctx, org, voter, e.ID, fp.ID, ana.ID); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.CastVote(ctx, org, lee.ID, e.ID, fp.ID, ana.ID); !errors.Is(err, ErrForbidden) {
		t.Errorf("someone outside the station voted: %v", err)
	}
	if who, err := s.CloseVote(ctx, org, kim.ID, e.ID, fp.ID); err != nil || who != ana.ID {
		t.Fatalf("vote elected %q: %v", who, err)
	}
	if err := s.VacateStationChair(ctx, org, dana.ID, e.ID, fp.ID, ReplaceIllness); err != nil {
		t.Fatal(err)
	}
	if ok, _ := isParticipant(ctx, s.db, e.ID, ana.ID); ok {
		t.Error("Ana is still a participant after being replaced for illness")
	}
	// A member records an election held in person.
	if err := s.RecordElection(ctx, org, kim.ID, e.ID, fp.ID, lee.ID); fieldOf(err) != "person" {
		t.Errorf("recorded someone outside the station: %v", err)
	}
	if err := s.RecordElection(ctx, org, kim.ID, e.ID, fp.ID, sam.ID); err != nil {
		t.Fatal(err)
	}
	// The Station Chair resigns and keeps the spot; the station closes.
	if err := s.ResignSeat(ctx, org, sam.ID, e.ID, SeatStation, fp.ID); err != nil {
		t.Fatal(err)
	}
	d, _ = s.GetStation(ctx, org, sam.ID, e.ID, fp.ID)
	if d.Station.ChairID != nil || d.Station.Status != "closed" || !d.Station.YouAreIn {
		t.Errorf("after resigning: %+v", d.Station)
	}
	// With people in it, the seat is not appointed directly.
	if err := s.AppointStationChair(ctx, org, dana.ID, e.ID, fp.ID, lee.ID); fieldOf(err) != "person" {
		t.Errorf("appointed directly over the station's members: %v", err)
	}
}
