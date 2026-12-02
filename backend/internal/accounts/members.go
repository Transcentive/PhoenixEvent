package accounts

import (
	"context"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"
)

// Member is one person on O2, Members (4A.10).
type Member struct {
	ID    string   `json:"id"`
	Name  string   `json:"name"`
	Email *string  `json:"email,omitempty"`
	Roles []string `json:"roles"`
	// Events: what the person does in each event, in labeled sections (the
	// owner's request of December 2, 2026). Only what applies is filled.
	Events []MemberEvent `json:"events"`
}

// MemberEvent is one event under a member on O2.
type MemberEvent struct {
	Event string `json:"event"`
	// Board: the seat on the event board, such as "Board Member (Deputy
	// Board Chair)".
	Board *string `json:"board"`
	// Chaired: the stations the person chairs. Joined: the stations the
	// person is a member of, other than those.
	Chaired []string `json:"chaired"`
	Joined  []string `json:"joined"`
	// Registrant: registered for the event, with no seat or station.
	Registrant bool `json:"registrant"`
}

var positionLabels = map[string]string{
	"chair":               "Event Chair",
	"member":              "Board Member",
	"event_administrator": "Event Administrator",
	"station_chair":       "Station Chair",
}

// Members lists the organization's members who take part in an event, current
// or past (4A.10): those with an approved registration, a seat on an event
// board, or a place in a station (5D.1). Each
// member shows their roles in those events. The email address and the roles
// follow the levels the member chose (8B.4): public and organization members
// are seen by every member; event participants by those taking part in the
// same event; station members and private by nobody here until stations exist.
func (s *Service) Members(ctx context.Context, org *Organization, viewerID string) ([]Member, error) {
	type seat struct {
		account, event, eventName, position, station string
		deputy                                       bool
	}
	rows, err := s.db.Query(ctx, `
		SELECT x.account_id, x.event_id, e.name, x.position, x.deputy, x.station
		FROM (
			SELECT account_id, event_id, position, deputy, organization_id, '' AS station FROM event_board
			UNION ALL
			SELECT m.account_id, s.event_id, CASE WHEN s.chair_account_id = m.account_id THEN 'station_chair' ELSE '' END, false, s.organization_id, s.name
			FROM station_members m JOIN stations s ON s.id = m.station_id
			UNION ALL
			SELECT account_id, event_id, '', false, organization_id, '' FROM registrations WHERE status = 'approved'
		) x JOIN events e ON e.id = x.event_id AND e.organization_id = x.organization_id
		WHERE x.organization_id = $1
		ORDER BY e.event_date NULLS LAST, e.name, x.position`, org.ID)
	if err != nil {
		return nil, err
	}
	seats, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (seat, error) {
		var x seat
		err := r.Scan(&x.account, &x.event, &x.eventName, &x.position, &x.deputy, &x.station)
		return x, err
	})
	if err != nil {
		return nil, err
	}
	viewerEvents := map[string]bool{}
	byAccount := map[string][]seat{}
	order := []string{}
	for _, x := range seats {
		if x.account == viewerID {
			viewerEvents[x.event] = true
		}
		if _, ok := byAccount[x.account]; !ok {
			order = append(order, x.account)
		}
		byAccount[x.account] = append(byAccount[x.account], x)
	}
	members := []Member{}
	for _, id := range order {
		p, err := s.GetProfile(ctx, org, id)
		if err != nil {
			return nil, err
		}
		self := id == viewerID
		shares := func() bool {
			for _, x := range byAccount[id] {
				if viewerEvents[x.event] {
					return true
				}
			}
			return false
		}
		sees := func(level string) bool {
			switch level {
			case LevelPublic, LevelOrganization:
				return true
			case LevelEvent:
				return self || shares()
			}
			return self
		}
		m := Member{ID: p.ID, Name: p.Name, Roles: []string{}, Events: []MemberEvent{}}
		byEvent := map[string]int{}
		eventOf := func(x seat) *MemberEvent {
			i, ok := byEvent[x.event]
			if !ok {
				m.Events = append(m.Events, MemberEvent{Event: x.eventName, Chaired: []string{}, Joined: []string{}})
				i = len(m.Events) - 1
				byEvent[x.event] = i
			}
			return &m.Events[i]
		}
		if sees(p.EmailLevel) {
			m.Email = &p.Email
		}
		for _, x := range byAccount[id] {
			if !sees(p.RolesLevel) {
				break
			}
			if p.RolesLevel == LevelEvent && !self && !viewerEvents[x.event] {
				continue
			}
			ev := eventOf(x)
			switch {
			case x.position == "station_chair":
				ev.Chaired = append(ev.Chaired, x.station)
			case x.station != "":
				ev.Joined = append(ev.Joined, x.station)
			case x.position == "":
				ev.Registrant = true
			default:
				board := positionLabels[x.position]
				if x.deputy {
					board += " (Deputy Board Chair)"
				}
				ev.Board = &board
			}
			// Taking part without a position gives no role.
			if x.position == "" {
				continue
			}
			label := positionLabels[x.position] + ", " + x.eventName
			if x.position == "station_chair" {
				// Named with its station: "Station Chair of Turkey Stuff, Turkey Triathlon".
				label = "Station Chair of " + x.station + ", " + x.eventName
			}
			if x.deputy {
				label += " (Deputy Board Chair)"
			}
			m.Roles = append(m.Roles, label)
		}
		// A registrant with a seat or a station is shown by those.
		for i := range m.Events {
			ev := &m.Events[i]
			if ev.Board != nil || len(ev.Chaired) > 0 || len(ev.Joined) > 0 {
				ev.Registrant = false
			}
		}
		// A board position trumps a station position (the owner, December 2,
		// 2026): events with a board seat come first; the order of events is
		// kept otherwise. Within an event the board line comes first.
		slices.SortStableFunc(m.Events, func(a, b MemberEvent) int {
			switch {
			case a.Board != nil && b.Board == nil:
				return -1
			case a.Board == nil && b.Board != nil:
				return 1
			}
			return 0
		})
		members = append(members, m)
	}
	slices.SortFunc(members, func(a, b Member) int { return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)) })
	return members, nil
}
