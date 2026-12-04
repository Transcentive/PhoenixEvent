# Handoff: open questions and work in hand

Read this at the start of a session. Remove an item only once the owner has
answered it and the answer is recorded in the specification.

## Work in hand (November 10, 2026)

- **Phase 2 exit, built and not committed.** `backend/internal/server/isolation_test.go`
  tests that one organization's token, sign-in cookie and email links are
  refused at another organization's address. It found that a logout sent to
  one organization's address could end another organization's session; logout
  now ends only a session of the organization at its address
  (`accounts.Logout` takes the organization). All backend tests pass. Waiting
  for the owner to test logging out and back in on the Mac, then his word to
  commit and push.
- **Phase 3, O3 Policies and S1 Create event, built and not committed
  (November 8, 2026).** Migration 000004 (organization_policies, events);
  `accounts/policies.go`, `accounts/events.go`; routes GET/PUT /policies,
  GET/POST /events; pages O3 (`/policies`), S1 (`/events/new`), events on O1.
  Follows the owner's rulings of November 6 and 8, 2026, drafted as spec
  v1.10 (16B.6, 4A.11 Approval, 7B.6), which waits to be put in the claude.ai
  project. All checks pass. Waiting for the owner's test on the Mac, then his
  word to commit. S1 has no phone drawing; it uses the shared phone layout.

- **Phase 3, edit and delete events, and forming the event board, built and
  not committed (November 9, 2026).** Migration 000005 (event_board);
  `accounts/board.go`; Event board page (S7, S8) at `/events/:id/board` with
  Appoint board member (D1); Edit event and Delete event. Editing follows the
  owner's ruling: Organization Administrator, Event Administrator, Event
  Chair (the chair as soon as appointed). Two permissions are suggestions
  waiting for the owner: Delete event held by those who may edit; Remove a
  board member by Organization Leadership while a board-first board forms.
  Replace chair (D2) is not built. All checks pass; waiting for his test.
- **To test forming a board on the Mac.** admin@example.org holds only
  Organization Administrator. Forming a board belongs to Organization
  Leadership, so first give that account Organization Leadership (Organization
  officers (O8) → Change roles). Only confirmed accounts can be appointed:
  Administrator and Ramruva; January (JollyRoger@gmail.com) is unconfirmed.
  The dev database is at migration 5 (clean) and holds one event, Turkey
  Triathlon.
- **Event board message (November 10, 2026, owner's request).** Someone
  without Organization Leadership sees "You need Organization Leadership to
  appoint the chair" (or the board members), linking to Officers (O8).
  Flow chart of the four chair-first steps: https://claude.ai/artifact/WfKj12tHoUCtfkT5h3JZHk
- **Commit, when the owner gives the word.** Everything above is uncommitted:
  the Phase 2 exit fix, O3 and S1, edit and delete, the event board. Each
  commit message ends with "Architect: Tom Sherlock
  <transcent.tech@gmail.com>", then the Co-Authored-By line.

## Spec v1.10 draft

`docs/drafts/phoenixevent-specification-v1.10-draft.md`, built from v1.09,
holds every ruling below. The owner puts it in the claude.ai project "Phoenix
Event"; the version that comes back is added to `docs/specification/`, and
then this draft is deleted. The draft is never itself copied into
`docs/specification/`.

## Decisions log, November 6 to 9, 2026

Rulings by the owner, newest last. A later ruling on the same matter replaces
an earlier one.

- **Nov 6.** First-release questions 1, 3, 4, 5 accepted as recommended: Create
  event (S1) asks board first or chair first per event; visibility shown as one
  "Private" line; after Create event go to Organization home (O1); name and
  board capacity (at least 1) required, the rest optional.
- **Nov 6.** Policies (O3) shows all four sections; Waiting lists and Lowering
  capacity shown, marked as a later release.
- **Nov 6.** 4A.11 Approval rewritten in his words, marked Confirmed with the
  date: approval is required when O3's "Approve each registration before the
  person chooses stations" is selected; approved by the Event Board Chair,
  Event Board Members or Event Administrator. The 7B.6 entry "Decide whether
  an accepted invitation's registration needs approval" removed.
- **Nov 8.** "Who participates" on O3 offers subscribers, registrants or both
  (the October 16 rulings replace 16B.2's "registrants only"). Standing rule:
  each new decision on an earlier issue takes priority.
- **Nov 9.** Editing an event: Organization Administrator, Event Administrator
  and Event Chair hold the permission by default. The Event Chair does not
  wait for the board to exist.
- **Nov 9.** Build Forming the board (S7, S8) and Appoint (D1) now.
- **Nov 9.** Coding design rules for every project (in
  `~/.claude/coding-rules.md`, shown on the Projects Dashboard): CRUD, every
  object agents can create can be read, edited, updated and deleted, each with
  its permission; name a screen by its descriptive name, its code alongside
  ("Create event (S1)"), never the code alone.
- **Nov 9.** Claude does not create business rules; it may suggest them. A
  limit on who may act, even a temporary one, is a business rule.

## Ruled

- 2026-11-10: Delete event is held by those who may edit the event (approved).
- 2026-11-11: 5D.3 amended: a seat holder is replaced only upon resignation,
  termination, incapacitating illness or death.
- 2026-11-11: termination and removal before an Event Chair exists
  (spec v1.10 draft 5D.3). Replaces my suggestion that Organization Leadership
  removes a board member alone while the board forms. Built 2026-11-11 on the
  Event board page (migration 000006, Removals card, Start removal dialog);
  checks green, uncommitted, awaiting his test. Dev DB backed up first.
  Then Reason (optional) for Cause (000007), the seated Event Administrator
  votes as an Event Board Member, votes change until Close voting (000008).
- Abstentions recorded at Close voting; Deputy Board Chair (7B.8, migration
  000009): elected by the board, recorded by the Event Chair (Organization
  Leadership before a chair); closes voting on the Event Chair's removal.
- 2026-11-18: Appoint board member (D1) lists all three roles (Event Chair,
  Board Member, Event Administrator); those the signed-in person may not appoint
  are greyed out with the reason (spec v1.10 draft 16B.6). Built, 45 frontend
  tests green, uncommitted, awaiting his test.
- 2026-11-18: build Replace chair (D2) now. Ruled the same day (spec v1.10
  draft 5D.3): new chair offered first to the Board Members, then the event's
  participants, then the organization at large, each with right of refusal; D2
  records why (resigned, illness, death); a chair who resigns stays a Board
  Member. Then: the offer is made outside PhoenixEvent and Organization
  Leadership records the answers on D2; Leadership chooses when several
  accept; a full board is the Event Board's decision, size unchanged by default.
  BUILT: Replace chair button on the Event board's Chair card, D2 dialog,
  POST /events/:id/board/replace-chair (ReplaceChair in board.go), no
  migration. All checks green, uncommitted, awaiting his test. Ruled the same
  day: Replace chair (D2) refuses while a removal of the Event Chair is open,
  until it is finished. REVISIT on Friday, November 20, 2026 (his date): this
  refusal, and with it how Replace chair (D2) works: answers recorded and the
  choice among those who accepted; the organization at large once every Board
  Member declines (no event participants yet); a resigning chair stays a Board
  Member, illness or death leaves the board; no seat added to a full board.
  2026-11-18: his test of Replace chair (D2) and of Appoint board member (D1)
  is delayed until after the Friday review, since the workflow may change.

- 2026-11-18: Organization home (O1) links shown as a menu strip, darker than
  the page (his request). `.pe-links` in base.css; checks green, uncommitted,
  awaiting his look. The O1 wireframe still shows plain links.

- 2026-11-18: everything above marked uncommitted was committed and pushed
  as a backup at his word (de2f099); still awaiting his test.

- 2026-11-18: test data in the dev database at his request, kept until he is
  done testing: Maple Grove Swim Club and Riverside Community Garden added,
  two more Lincoln Elementary PTA events, three events per organization, every
  board filled, 61 accounts (list in memory, never in the repository). Backup
  first: .local/backups/phoenixevent-before-test-data-20261118-1520.dump.
  Stations, Station Chairs and participants to add once built.

- 2026-11-19: Members and roles (O2) list built at his direction: members taking
  part in an event (an appointment makes a participant, 5D.1), with their event
  roles; email and roles follow each member's levels (8B.4); Change roles for
  an Organization Administrator. GET /members, members.go, tests; all checks
  green, uncommitted, awaiting his look. Registrations and stations add to it
  once built.

- 2026-11-25: every Event board uses the Winter Book Fair layout, Board
  members card left and Event Chair card right, whichever comes first (his
  ruling; spec v1.10 draft, 16B.6). EventBoard.tsx; uncommitted, awaiting his
  look. The chair-first wireframe still draws the old order.

- 2026-11-26: Deputy Board Chair card moved below the Event Chair card; on a
  phone the order is Event Chair, Deputy Board Chair, Board members; its
  description hidden behind an "i" in a circle that opens a popup (his
  rulings; spec v1.10 draft, 16B.6). EventBoard.tsx, base.css, test; all
  checks green, uncommitted, awaiting his look. Not in the wireframes.

- 2026-11-26: the Event board no longer says "Appointing a person to the board
  makes them a participant of [event]"; the statement is in the specification
  only, worded "of the Event" (his ruling; spec draft 5D.1, 5D.2). At his word
  the same day, the like lines also went from Appoint board member (D1) and
  the chair card's Appoint chair field (chair-first events).

- 2026-11-26: everything above from 2026-11-19 on (members list, Event board
  layout, Deputy card and info icon, participant lines) committed and pushed
  at his word; still awaiting his look.

- 2026-11-26: Members and roles (O2) renamed Members, the page title and the
  link on Organization home (O1) (his ruling; spec draft 16B.6). Committed and
  pushed at his word.
  The O1 and O2 wireframes still say "Members and roles".

- 2026-11-26: Organization officers (O8) renamed Officers, the page title and
  the link on Organization home (O1) (his ruling; spec draft 16B.6). Committed
  and pushed at his word. The O1 and O8 wireframes still say "Organization officers".

## Suggestions waiting for the owner's ruling

Built as suggestions, easy to change; not rules until he rules.
- (none)

## Not built yet

- Appointment making the person a participant (5D): waits for registration.
- A phone drawing of Create event (S1); it uses the shared phone layout.

## Five questions before building O3 and S1 (answered; awaiting spec v1.10)

Answered by the owner on November 6 and 8, 2026: S1 asks board first or chair
first; O3 shows all four sections, the later two marked, with "Who
participates" offering all three choices; S1 shows private as one line;
Create event leads to O1 until S7 and S8 are built; name and board capacity
(at least 1) required. Also the 4A.11 Approval paragraph rewritten and the
7B.6 entry "Decide whether an accepted invitation's registration needs
approval" removed. Drafted as spec v1.10 (see "Spec v1.10 draft"); remove this item once v1.10
is in `docs/specification/`.

## Other open items

- **Logging in as Ramruva for step 3.** The owner said testing step 3 required
  logging in as ramruva.kshatriya; no earlier message said so. Asked where he
  saw it; no answer yet. Step 3 was tested and pushed (a6b64a3) since.
- **O8 shows roles set to Private**, for the time being, by the owner's ruling
  of November 1, 2026 (spec v1.08). Revisit after review.

- 2026-11-28: the Event page (screen 1) ruled (spec v1.10 draft 16B.6): the
  event's name on Organization home (O1) opens it; it shows date, location,
  description, the Event Chair, a link to the Event board, and Event
  participants, Stations and Register for this event marked "Not yet
  available"; Pay to participate hidden; Manage event stays on O1 for now.
  Every event participant may open the event participants list. Built
  (`frontend/src/pages/event/EventPage.tsx`, route `/events/:id`, reads the
  Event board; no backend change), checks green, committed and pushed (fbb43c8), awaiting his test.

- 2026-11-29: limit, registering again and order ruled (spec v1.10 draft
  5G.1, 16B.6): an event's limit is derived from its stations' spots, with no
  event-level limit; a declined or cancelled person may register again, three
  attempts at most, the third decline or cancellation final; stations first,
  then Register for event with the approval queue, My registrations and the
  Event participants list; invitations (D6) after that.
- 2026-11-29: stations built (feature 7), uncommitted, awaiting his test.
  Migration 000010 (stations, station_members); `accounts/stations.go`,
  `server/stations.go`; pages in `frontend/src/pages/event/Stations.tsx`:
  station cards and Create station on the Event page, Station page (Join,
  Leave), Station roster (Assign member D3, Remove from station D4 with an
  email, Appoint the Station Chair when there is none), Create and Edit
  station (S3; Change capacity opens Edit station). Lowering capacity below the
  people in it is refused (5C.4). Join with approval is shown greyed out as a
  later release. Organization home counts each event's stations. Dev DB backed
  up first (.local/backups/phoenixevent-before-000010-20261129-1219.dump);
  migrated with 9 events, 45 board seats, 64 accounts intact.
  Proposed, for his look: the Station roster is its own page, linked from the
  Station page for the Station Chair and the event board; a non-participant
  sees "Participants of [EVENT] sign up for its stations." (5B.8 leaves this
  open); the Station Chair is not removed with Remove from station (5D.3: the
  seat is resigned or replaced first).
  Not built: Delete station (who may delete is his to rule; asked);
  Replace chair (D2) for a Station Chair; resigning a seat.
- 2026-11-29: ruled (spec v1.10 draft 16B.6, 5B.6, 7B.6): Delete station by
  those who create stations (built: Delete station on Edit station, with a
  confirmation; checks green; uncommitted); a person may register when every
  station is full and goes on a waiting list or into a pool of unassigned
  participants; a station counts its members only, a sign-up waiting for
  approval holds no spot, first come, first served (5B.6 rewritten).
- 2026-11-29: station approval ruled (spec v1.10 draft 5B.7 rewritten): an
  event-level checkbox selects approval for every station; those with the
  permission deselect stations, or with it unselected, select stations. Not
  built (join with approval is feature 11, a later release).
- 2026-11-29: waiting lists ruled (spec v1.10 draft 5H): the event board
  chooses, at the event level only, an event-level waiting list or a pool of
  unassigned participants for registrants when every station is full; the
  board also chooses whether stations have waiting lists; a full station sends
  sign-ups to its waiting list. Not built. Open: a full station with no
  waiting list; whether section 5's organization prohibit/request rule stands.
- 2026-11-29: until waiting lists are built (feature 13, still later), everyone
  without a spot goes into the pool of unassigned participants.
- 2026-11-29: a sign-up waiting for approval lapses after a certain time
  (5B.6), the time configurable by the event board, default 5 days.
- 2026-11-29: Register for event built (feature 6, screens 1, 2, 6, S4, Event
  participants), uncommitted, awaiting his test. Migration 000011
  (registrations); `accounts/registrations.go`, `server/registrations.go`,
  `frontend/src/pages/event/Registration.tsx`. Registration panel on the Event
  page (only once the board is formed and the organization takes registrants),
  approval by the event board when Policies ask, first answer counts, email on
  decision, Cancel registration (leaves the event's stations; seat holders
  resign first, and resigning is not built), three attempts, pool of
  unassigned participants, My registrations (linked from Organization home),
  Event participants (participants only), Members (O2) now includes registrants
  and station members. Dev DB backed up first
  (.local/backups/phoenixevent-before-000011-20261129-1309.dump).
  Proposed, for his look: an email on decline as well as approval; the
  "Unassigned participants" list holds approved registrants with no station,
  whether or not stations are full.
  Not built: invitations (D6, next); the 5-day lapse waits for station
  approval; the "station members" visibility level (8B.4) still shows to
  nobody.
- 2026-11-30: stations and Register for event committed and pushed (e15c1bf), awaiting his test.
- 2026-11-30: changing the event-level approval checkbox later overrides every station's setting (5B.7).
- 2026-11-30: a new station starts out matching the event-level approval checkbox (5B.7).
- 2026-11-30: invitations built (D6, 4A.11), uncommitted, awaiting his test.
  Migration 000012 (invitations); `accounts/invitations.go`; Invite member
  dialog (`frontend/src/pages/event/Invite.tsx`) on the Event page, Members
  (O2) and a person's profile (A9), shown only to those who may send; the
  invitation page at /invitation?token=, open without signing in. Join an
  event (to the sender's events; any event for Organization Leadership and
  Administrators; before registration opens only seat holders) or set up an
  account (to an email with no account here). Accepting registers at once if
  registration is open, otherwise when the board is formed; the registration
  follows the approval policy. Link works until accepted, 7 days. Dev DB backed
  up first (.local/backups/phoenixevent-before-000012-20261130-1104.dump).
  Not built (Open, not blocking): "Set up a requested organization member
  account" by the Event Administrator or Organization Administrator (4A.11);
  an invitee creates their account through Create account as anyone may.
- 2026-11-30: list spacing fixed (a name's 220px basis stretched stacked entries); a Station Chair's station named once on Event participants. Committed with invitations.
- 2026-11-30: he chose Themes now (feature 9), payments later. Themes built,
  uncommitted, awaiting his test: migration 000013 (organizations.theme,
  default sunbeam), `accounts/theme.go`, Theme page (C5,
  `frontend/src/pages/organization/ThemePage.tsx`) linked from Organization
  home for Organization Administrators; the theme colors every page at the
  organization's address, signed in or not. Added themes (D7) shown disabled,
  "later release". Theme inheritance and personal themes stay Open (section 12).
  Dev DB backed up first (.local/backups/phoenixevent-before-000013-20261130-1252.dump).
- 2026-11-30: ruled: Organization Administrators and Organization Leadership may open every event's Event participants list (16B.6). Built, uncommitted.
- 2026-11-30: FIRST DEPLOY to the droplet on his word ("Let's deploy. Retain all
  test data."). Provisioned with setup-droplet-shared.sh (role, database,
  user, unit); added ORG_DOMAIN=phoenixevent.tomsherlock.space, SITE_SCHEME,
  COOKIE_SECURE, JWT_SECRET to the droplet .env; the dev data restored into
  the new empty database (3 organizations, 9 events, 71 accounts, 10
  registrations, 1 station; schema 13); deployed a41cdce, health ok; The
  Mighty Queue and tomsherlock.space still 200. Pre-deploy dump
  /root/pe-backups/pre-deploy-2026-11-30-181821/. NOT YET REACHABLE: needs
  DNS A records (his, at DigitalOcean) for phoenixevent, lincolnpta.phoenixevent,
  maplegrove.phoenixevent and riverside.phoenixevent .tomsherlock.space ->
  68.183.59.71, then an nginx site and certbot certificate per address
  (docs/installation.md). Email goes to the service log (no SMTP yet).
- 2026-11-30: he has tested every element of Phase 3 except registration (Register for event, the Approval queue, My registrations, Event participants and invitations still untested by him).
- 2026-11-30: section 8C, Sending email, added to the spec draft at his request (The Mighty Queue's Rackspace setup as the model; PhoenixEvent's mailbox and port 587 Proposed; a Settings page for email and a reply-to Open).
- 2026-12-01: ruled: wildcard DNS (`*.phoenixevent`) and one wildcard certificate, by certbot's DigitalOcean DNS plugin, for every organization's address (4A.5). nginx template and installation guide rewritten; uncommitted. Waiting on his two DNS records and a DigitalOcean API token on the droplet.
- 2026-12-01: LIVE. DNS (`phoenixevent`, `*.phoenixevent`) in; DigitalOcean API
  token at /root/.secrets/certbot-digitalocean.ini (root only, checked by a
  200 from the API, never displayed); python3-certbot-dns-digitalocean added;
  wildcard certificate phoenixevent.tomsherlock.space (expires 2027-03-02,
  renews on its own); nginx site
  /etc/nginx/sites-available/phoenixevent.tomsherlock.space.conf. Every
  organization's address answers over HTTPS, plain HTTP redirects, sign-in
  works; The Mighty Queue and tomsherlock.space still 200. Still waiting: the
  PhoenixEvent mailbox; whether to change the test-account passwords. Note:
  a `!` command in Claude Code cannot read typed input; secrets go in by the
  owner's own Terminal.
- 2026-12-02: email live. Mailbox phoenix@tomsherlock.space through secure.emailsrvr.com:587; password set by him on the droplet; test reset email reached his inbox. Ramruva's address corrected to ramruva.kshatriya@gmail.com on the droplet and the Mac (both backed up first).
- 2026-12-02: on his word, the SPF TXT record for tomsherlock.space changed from `v=spf1 include:_spf.tomsherlock.space ~all` (the include did not exist) to `v=spf1 include:emailsrvr.com ~all`, through the DigitalOcean API. Covers PhoenixEvent and The Mighty Queue.
- 2026-12-02: Join a station with approval built (feature 11, screens 7, 8, 9),
  uncommitted, awaiting his test. Migration 000014 (events.stations_need_approval,
  events.signup_lapse_days default 5, station_requests);
  `accounts/station_requests.go`; `frontend/src/pages/event/StationRequests.tsx`
  (Requests to join, for the Station Chair; the "Joining stations" card on the
  Event page for the event board); the request panel on the Station page; Join
  with approval live on Create/Edit station. My choices are in spec 5B.7 as
  Proposed. Not deployed.
- 2026-12-02: he asked that the Station page simply show that a station requires approval: the "How joining works here" text replaced by a "Requires approval" badge for those not in the station; a member sees "You are in". Committed with feature 11; not deployed.
- 2026-12-02: Members (O2), at his request: each member's roles grouped by event, with labeled lines only where they apply: "Event board", "Station chaired", "Station joined", "Registered". Station deputy chair does not exist yet, so no such line. A board position trumps a station position: events with a board seat are listed first, and the board line comes first within an event (his option 2). Uncommitted.
- 2026-12-02: he ruled the test-account passwords stay as they are, on the live site too.
- 2026-12-02: he tested Join a station with approval (7c99120). Not deployed.
- 2026-12-02: test account Ben Okoro (ben.okoro@example.org) added to Lincoln PTA on the Mac only, registered for no event, to test registration; in the test accounts list.
- 2026-12-02: he tested registration approval. Test account Clara Dunn (clara.dunn@example.org) added on the Mac only, to test declining.
- 2026-12-02: Approval queue (S4) made sortable at his request: Sort by Oldest first (default), Newest first, Name A to Z, Name Z to A; applies to Waiting and Decided. Uncommitted.
- 2026-12-03: he tested registration decline and sign-up (station request) decline. Registration (feature 6) now fully tested by him.
- 2026-12-03: deployed c924077 (with 7c99120, 2ad0d14) to the droplet; migration 000014 applied; data counts unchanged (3 orgs, 71 accounts, 9 events, 10 registrations); dump /root/pe-backups/pre-deploy-2026-12-03-143732/. Ben Okoro and Clara Dunn exist on the Mac only.
- 2026-12-03: he tested the Members page changes (2ad0d14).
- 2026-12-03: built at his direction: resigning a seat (5D.3) and Replace chair (D2) for a Station Chair. `accounts/seats.go`, routes DELETE /events/:id/board/seat, DELETE and POST .../stations/:station/chair(/replacement). Resign on My registrations (board seats) and on the station page (Station Chair); Replace chair on the Station roster. No migration. Choices in spec 5D.3 as Proposed. Uncommitted, awaiting his test.
- 2026-12-03: filling a vacant Station Chair seat, ruled and built (migration 000015, `accounts/succession.go`): offers in PhoenixEvent to station members one at a time; once all decline, offers to participants and volunteers; election recorded or voted. Replace chair now records why and opens the seat. Proposed details and one Open item in spec 5D.3. Uncommitted, awaiting his test.
