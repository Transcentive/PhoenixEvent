package accounts

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
)

// Stations (feature 7): the event board creates them and sets their spots;
// a station with no chair is closed; only participants join; capacity holds;
// lowering below the people in it is refused (5C.4); the chair and the event
// board assign and remove.
func TestStations(t *testing.T) {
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
	e, _ := s.CreateEvent(ctx, org, admin, NewEvent{Name: "Halloween Bash", BoardCapacity: "3", BoardOrder: "chair_first"})
	if err := s.Appoint(ctx, org, lead.ID, e.ID, dana.ID, PositionChair); err != nil {
		t.Fatal(err)
	}
	if err := s.Appoint(ctx, org, dana.ID, e.ID, lee.ID, PositionMember); err != nil {
		t.Fatal(err)
	}

	if _, err := s.CreateStation(ctx, org, sam.ID, e.ID, NewStation{Name: "Face Painting", Capacity: "2"}); !errors.Is(err, ErrForbidden) {
		t.Errorf("someone off the board created a station: %v", err)
	}
	if _, err := s.CreateStation(ctx, org, lee.ID, e.ID, NewStation{Name: "", Capacity: "0"}); fieldOf(err) != "name" {
		t.Errorf("no name accepted: %v", err)
	}
	closed, err := s.CreateStation(ctx, org, lee.ID, e.ID, NewStation{Name: "Ring Toss", Capacity: "3"})
	if err != nil || closed.Status != "closed" {
		t.Fatalf("Ring Toss: %+v %v", closed, err)
	}
	if err := s.AddToStation(ctx, org, lee.ID, e.ID, closed.ID, lee.ID); fieldOf(err) != "person" {
		t.Errorf("joined a station with no chair: %v", err)
	}
	fp, err := s.CreateStation(ctx, org, dana.ID, e.ID, NewStation{Name: "Face Painting", Capacity: "2", Chair: sam.ID})
	if err != nil || fp.Status != "open" || fp.Taken != 1 {
		t.Fatalf("Face Painting: %+v %v", fp, err)
	}
	if _, err := s.CreateStation(ctx, org, dana.ID, e.ID, NewStation{Name: "face painting", Capacity: "2"}); fieldOf(err) != "name" {
		t.Errorf("a second station of the same name: %v", err)
	}
	// Appointment as Station Chair made Sam a participant (5D.1).
	if ok, _ := isParticipant(ctx, s.db, e.ID, sam.ID); !ok {
		t.Error("the Station Chair is not a participant")
	}
	// Members names the station a Station Chair heads.
	members, _ := s.Members(ctx, org, admin)
	found := false
	for _, m := range members {
		if m.ID == sam.ID && len(m.Events) == 1 && m.Events[0].Event == "Halloween Bash" &&
			slices.Equal(m.Events[0].Chaired, []string{"Face Painting"}) && m.Events[0].Board == nil {
			found = true
		}
	}
	if !found {
		t.Errorf("Members did not name the station: %+v", members)
	}
	// A board position trumps a station position: an event with a board seat
	// comes before one with only a station.
	for _, m := range members {
		seen := false
		for _, ev := range m.Events {
			if ev.Board == nil {
				seen = true
			} else if seen {
				t.Errorf("%s: an event with a board seat came after one without: %+v", m.Name, m.Events)
			}
		}
	}
	if err := s.AddToStation(ctx, org, kim.ID, e.ID, fp.ID, kim.ID); fieldOf(err) != "person" {
		t.Errorf("a non-participant joined: %v", err)
	}
	if err := s.AddToStation(ctx, org, lee.ID, e.ID, fp.ID, lee.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.AddToStation(ctx, org, dana.ID, e.ID, fp.ID, dana.ID); fieldOf(err) != "person" {
		t.Errorf("joined past capacity: %v", err)
	}
	if _, err := s.UpdateStation(ctx, org, lee.ID, e.ID, fp.ID, NewStation{Name: "Face Painting", Capacity: "1"}); fieldOf(err) != "capacity" ||
		!strings.Contains(err.Error(), "Remove 1 person before lowering to 1 spots") {
		t.Errorf("lowered below the people in it: %v", err)
	}
	if _, err := s.UpdateStation(ctx, org, sam.ID, e.ID, fp.ID, NewStation{Name: "Face Painting", Capacity: "4"}); !errors.Is(err, ErrForbidden) {
		t.Errorf("the Station Chair changed capacity: %v", err)
	}
	if _, err := s.UpdateStation(ctx, org, lee.ID, e.ID, fp.ID, NewStation{Name: "Face Painting", Capacity: "3"}); err != nil {
		t.Fatal(err)
	}
	// The Station Chair assigns a participant (D3).
	if err := s.AddToStation(ctx, org, sam.ID, e.ID, fp.ID, dana.ID); err != nil {
		t.Fatal(err)
	}
	d, err := s.GetStation(ctx, org, dana.ID, e.ID, fp.ID)
	if err != nil || len(d.Members) != 3 || !d.Members[0].Chair || d.CanJoin || !d.CanLeave || !d.CanManage {
		t.Fatalf("station detail: %+v %v", d, err)
	}
	if d.Station.Status != "full" {
		t.Errorf("status %q, want full", d.Station.Status)
	}
	// The chair is not removed as a member (5D.3); someone else is, with an email.
	if err := s.RemoveFromStation(ctx, org, lee.ID, e.ID, fp.ID, sam.ID); fieldOf(err) != "person" {
		t.Errorf("removed the Station Chair: %v", err)
	}
	if err := s.RemoveFromStation(ctx, org, kim.ID, e.ID, fp.ID, dana.ID); !errors.Is(err, ErrForbidden) {
		t.Errorf("an outsider removed someone: %v", err)
	}
	sent := len(box.sent)
	if err := s.RemoveFromStation(ctx, org, sam.ID, e.ID, fp.ID, dana.ID); err != nil {
		t.Fatal(err)
	}
	if len(box.sent) != sent+1 || box.sent[len(box.sent)-1].To != "dana@example.org" {
		t.Errorf("no email to the person removed")
	}
	sent = len(box.sent)
	if err := s.RemoveFromStation(ctx, org, lee.ID, e.ID, fp.ID, lee.ID); err != nil {
		t.Fatal(err)
	}
	if len(box.sent) != sent {
		t.Error("an email went to a person who left")
	}
	// The event board appoints Ring Toss's chair; it opens.
	if err := s.AppointStationChair(ctx, org, sam.ID, e.ID, closed.ID, kim.ID); !errors.Is(err, ErrForbidden) {
		t.Errorf("a Station Chair appointed another station's chair: %v", err)
	}
	if err := s.AppointStationChair(ctx, org, lee.ID, e.ID, closed.ID, kim.ID); err != nil {
		t.Fatal(err)
	}
	list, _ := s.EventStations(ctx, org, kim.ID, e.ID)
	if len(list.Stations) != 2 || list.Stations[1].Status != "open" || !list.Participant || list.CanCreate {
		t.Errorf("event stations: %+v", list)
	}
	// Those who create stations delete them; a Station Chair off the board does not.
	if err := s.DeleteStation(ctx, org, kim.ID, e.ID, closed.ID); !errors.Is(err, ErrForbidden) {
		t.Errorf("a Station Chair off the board deleted a station: %v", err)
	}
	if err := s.DeleteStation(ctx, org, lee.ID, e.ID, closed.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.GetStation(ctx, org, lee.ID, e.ID, closed.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("the deleted station still opens: %v", err)
	}
	// Another organization's event is not reached.
	other, _ := s.CreateOrganization(ctx, "Maple Grove Swim Club", "maplegrove", "admin@example.org")
	if _, err := s.GetStation(ctx, other, adminOf(t, s, other), e.ID, fp.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("reached across organizations: %v", err)
	}
	// Deleting the event deletes its stations.
	if err := s.DeleteEvent(ctx, org, admin, e.ID); err != nil {
		t.Fatal(err)
	}
	var n int
	s.db.QueryRow(ctx, `SELECT count(*) FROM stations WHERE event_id = $1`, e.ID).Scan(&n)
	if n != 0 {
		t.Errorf("%d stations outlived their event", n)
	}
}
