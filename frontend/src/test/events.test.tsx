import { screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { DANA, SESSION, signedInAt } from "./app";

const profile = http.get("/api/v1/profile", () => HttpResponse.json(DANA));
const administrator = http.get("/api/v1/me", () =>
  HttpResponse.json({ account: SESSION.account, organization: {}, roles: ["organization_administrator"] }),
);
const POLICIES = { approve_registrations: true, participation: "both", event_admin_holds_seat: false };

describe("O1, events", () => {
  it("shows a member the events, private, with no Create event or Policies", async () => {
    signedInAt(
      "/",
      profile,
      http.get("/api/v1/events", () =>
        HttpResponse.json({
          events: [
            { id: "e1", name: "Halloween Bash", date: "2026-10-31", location: "Gym", description: null, board_capacity: 5, visibility: "private", board_order: "board_first", can_edit: false, formed: false },
          ],
        }),
      ),
    );
    expect(await screen.findByRole("heading", { name: "Halloween Bash" })).toBeInTheDocument();
    expect(screen.getByText("October 31, 2026 · Gym")).toBeInTheDocument();
    expect(screen.getByText("Private")).toBeInTheDocument();
    expect(screen.getByText("Event board forming · 0 stations")).toBeInTheDocument();
    expect(screen.queryByRole("link", { name: "Create event" })).not.toBeInTheDocument();
    expect(screen.queryByRole("link", { name: "Policies" })).not.toBeInTheDocument();
  });

  it("shows an Organization Administrator Create event and Policies", async () => {
    signedInAt("/", profile, administrator);
    expect(await screen.findByRole("link", { name: "Create event" })).toHaveAttribute("href", "/events/new");
    expect(screen.getByRole("link", { name: "Policies" })).toHaveAttribute("href", "/policies");
  });
});

describe("O3, Policies", () => {
  it("shows all four sections, the later two marked and not changeable, and saves", async () => {
    let sent: unknown = null;
    signedInAt(
      "/policies",
      profile,
      administrator,
      http.get("/api/v1/policies", () => HttpResponse.json(POLICIES)),
      http.put("/api/v1/policies", async ({ request }) => {
        const body = (await request.json()) as Record<string, unknown>;
        sent = body;
        return HttpResponse.json(body);
      }),
    );
    expect(await screen.findByRole("heading", { name: "Registration" })).toBeInTheDocument();
    for (const name of ["Waiting lists", "Event Administrator", "Lowering a station's capacity"]) {
      expect(screen.getByRole("heading", { name })).toBeInTheDocument();
    }
    expect(screen.getAllByText(/This setting comes in a later release/)).toHaveLength(2);
    expect(screen.getByRole("radio", { name: /Leave it to the event board/ })).toBeDisabled();
    expect(screen.getByRole("radio", { name: /^Refuse/ })).toBeDisabled();
    expect(screen.getByRole("radio", { name: /^Both/ })).toBeChecked();
    expect(screen.getByRole("radio", { name: /^Holds no seat/ })).toBeChecked();

    await userEvent.click(screen.getByRole("checkbox", { name: /Approve each registration/ }));
    await userEvent.click(screen.getByRole("radio", { name: /^Subscribers/ }));
    await userEvent.click(screen.getByRole("radio", { name: /^Holds a seat/ }));
    await userEvent.click(screen.getByRole("button", { name: "Save policies" }));
    expect(await screen.findByText("Policies saved.")).toBeInTheDocument();
    expect(sent).toEqual({ approve_registrations: false, participation: "subscribers", event_admin_holds_seat: true });
  });

  it("is outside a member's access", async () => {
    signedInAt(
      "/policies",
      profile,
      http.get("/api/v1/policies", () =>
        HttpResponse.json({ code: "no_access", message: "This page is outside your access." }, { status: 404 }),
      ),
    );
    expect(await screen.findByText("This page is outside your access")).toBeInTheDocument();
  });
});

describe("S1, Create event", () => {
  it("shows field errors, then creates the event and returns to O1", async () => {
    let sent: Record<string, unknown> | null = null;
    let created = false;
    signedInAt(
      "/events/new",
      profile,
      administrator,
      http.post("/api/v1/events", async ({ request }) => {
        const body = (await request.json()) as Record<string, unknown>;
        if (!body.name) {
          return HttpResponse.json(
            {
              code: "invalid_fields",
              message: "Check the fields marked below.",
              fields: [
                { field: "name", message: "Enter the event's name." },
                { field: "board_order", message: "Choose which comes first, the board or the chair." },
              ],
            },
            { status: 422 },
          );
        }
        sent = body;
        created = true;
        return HttpResponse.json({ id: "e1", ...body, visibility: "private" }, { status: 201 });
      }),
      http.get("/api/v1/events", () =>
        HttpResponse.json({
          events: created
            ? [{ id: "e1", name: "Spring Fair", date: null, location: null, description: null, board_capacity: 5, visibility: "private", board_order: "chair_first", can_edit: true, formed: false }]
            : [],
        }),
      ),
    );
    expect(await screen.findByRole("heading", { level: 1, name: "Create event" })).toBeInTheDocument();
    expect(screen.getByText("Private. Members of Lincoln Elementary PTA see it after logging in.")).toBeInTheDocument();
    expect(screen.queryByRole("radio", { name: /^Public/ })).not.toBeInTheDocument();

    await userEvent.click(screen.getByRole("button", { name: "Create event" }));
    expect(await screen.findByText("Enter the event's name.")).toBeInTheDocument();
    expect(screen.getByText("Choose which comes first, the board or the chair.")).toBeInTheDocument();

    await userEvent.type(screen.getByLabelText("Event name"), "Spring Fair");
    await userEvent.type(screen.getByLabelText("Event board capacity"), "5");
    await userEvent.click(screen.getByRole("radio", { name: /^The chair first/ }));
    await userEvent.click(screen.getByRole("button", { name: "Create event" }));
    expect(await screen.findByRole("heading", { name: "Spring Fair" })).toBeInTheDocument();
    expect(sent).toMatchObject({ name: "Spring Fair", board_capacity: "5", board_order: "chair_first", date: "", location: "" });
  });

  it("is outside a member's access", async () => {
    signedInAt("/events/new", profile);
    expect(await screen.findByText("This page is outside your access")).toBeInTheDocument();
    expect(within(document.body).queryByRole("button", { name: "Create event" })).not.toBeInTheDocument();
  });
});

describe("Edit event", () => {
  const EVENT = { id: "e1", name: "Turkey Triathlon", date: "2026-11-28", location: "High School Parking Lot", description: null, board_capacity: 5, visibility: "private", board_order: "board_first", can_edit: true, formed: false };

  it("shows Edit event on the card to those who may edit, and saves changes", async () => {
    let sent: Record<string, unknown> | null = null;
    signedInAt(
      "/",
      profile,
      administrator,
      http.get("/api/v1/events", () => HttpResponse.json({ events: [sent ? { ...EVENT, name: "Turkey Trot" } : EVENT] })),
      http.get("/api/v1/events/e1", () => HttpResponse.json(EVENT)),
      http.put("/api/v1/events/e1", async ({ request }) => {
        const body = (await request.json()) as Record<string, unknown>;
        sent = body;
        return HttpResponse.json({ ...EVENT, name: body.name });
      }),
    );
    await userEvent.click(await screen.findByRole("link", { name: "Edit event" }));
    expect(await screen.findByRole("heading", { level: 1, name: "Edit event" })).toBeInTheDocument();
    expect(screen.getByLabelText("Event name")).toHaveValue("Turkey Triathlon");
    expect(screen.getByLabelText("Event board capacity")).toHaveValue("5");
    // The order shows but cannot change (5E.4).
    expect(screen.queryByRole("radio")).not.toBeInTheDocument();
    expect(screen.getByText(/^The board first/)).toBeInTheDocument();
    await userEvent.clear(screen.getByLabelText("Event name"));
    await userEvent.type(screen.getByLabelText("Event name"), "Turkey Trot");
    await userEvent.click(screen.getByRole("button", { name: "Save event" }));
    expect(await screen.findByRole("heading", { name: "Turkey Trot" })).toBeInTheDocument();
    expect(sent).toMatchObject({ name: "Turkey Trot", date: "2026-11-28", board_capacity: "5", board_order: "board_first" });
  });

  it("is outside the access of someone who may not edit", async () => {
    signedInAt(
      "/events/e1/edit",
      profile,
      http.get("/api/v1/events/e1", () =>
        HttpResponse.json({ code: "no_access", message: "This page is outside your access." }, { status: 404 }),
      ),
    );
    expect(await screen.findByText("This page is outside your access")).toBeInTheDocument();
  });
});

describe("Event board", () => {
  const EVENT = { id: "e1", name: "Valentine Dance", date: null, location: null, description: null, board_capacity: 5, visibility: "private", board_order: "board_first", can_edit: false, formed: false };
  const BOARD = {
    event: EVENT,
    seats: [{ id: "m1", name: "Lee Park", position: "member", deputy: false }],
    seats_taken: 1,
    event_admin_holds_seat: false,
    formed: false,
    candidates: [{ id: "c1", name: "Sam Ortiz" }],
    can_appoint_chair: false,
    can_record_chair: true,
    can_appoint_members: true,
    can_appoint_admin: true,
    can_remove: false,
    can_record_deputy: false,
    can_start_removal: [],
    removals: [],
  };

  it("forms a board-first board: appoints in D1 and records the chair", async () => {
    let appointed: unknown = null;
    let recorded: unknown = null;
    signedInAt(
      "/events/e1/board",
      profile,
      http.get("/api/v1/events/e1/board", () => HttpResponse.json(BOARD)),
      http.post("/api/v1/events/e1/board", async ({ request }) => {
        appointed = await request.json();
        return HttpResponse.json({
          ...BOARD,
          seats: [...BOARD.seats, { id: "c1", name: "Sam Ortiz", position: "member", deputy: false }],
          seats_taken: 2,
          candidates: [],
        });
      }),
      http.post("/api/v1/events/e1/board/chair", async ({ request }) => {
        recorded = await request.json();
        return HttpResponse.json({
          ...BOARD,
          seats: [{ id: "m1", name: "Lee Park", position: "chair", deputy: false }],
          formed: false,
          can_record_chair: false,
        });
      }),
    );
    expect(await screen.findByRole("heading", { level: 1, name: "Event board" })).toBeInTheDocument();
    expect(screen.getByText(/forms its board first/)).toBeInTheDocument();
    expect(screen.getByText("1 of 5 seats taken")).toBeInTheDocument();

    await userEvent.click(screen.getByRole("button", { name: "Appoint board member" }));
    const dialog = await screen.findByRole("dialog", { name: "Appoint board member" });
    await userEvent.selectOptions(within(dialog).getByLabelText("Member"), "c1");
    expect(within(dialog).getByRole("option", { name: "Event Administrator" })).toBeInTheDocument();
    await userEvent.click(within(dialog).getByRole("button", { name: "Appoint board member" }));
    expect(await screen.findByText("Sam Ortiz", { selector: ".pe-list__name" })).toBeInTheDocument();
    expect(appointed).toEqual({ person: "c1", position: "member" });

    await userEvent.selectOptions(screen.getByLabelText("The board's choice"), "m1");
    await userEvent.click(screen.getByRole("button", { name: "Record the board's choice" }));
    expect(await screen.findByText(/is the Event Chair/)).toBeInTheDocument();
    expect(recorded).toEqual({ person: "m1" });
  });

  it("lists all three roles in D1, greying out those the person may not appoint", async () => {
    signedInAt(
      "/events/e1/board",
      profile,
      http.get("/api/v1/events/e1/board", () =>
        HttpResponse.json({
          ...BOARD,
          event: { ...EVENT, board_order: "chair_first" },
          seats: [{ id: "m1", name: "Lee Park", position: "chair", deputy: false }],
          can_record_chair: false,
          can_appoint_members: false,
        }),
      ),
    );
    await userEvent.click(await screen.findByRole("button", { name: "Appoint board member" }));
    const dialog = await screen.findByRole("dialog", { name: "Appoint board member" });
    expect(within(dialog).getByRole("option", { name: "Event Chair (the seat is filled)" })).toBeDisabled();
    expect(within(dialog).getByRole("option", { name: "Board Member (only the Event Chair appoints Board Members)" })).toBeDisabled();
    const admin = within(dialog).getByRole("option", { name: "Event Administrator" }) as HTMLOptionElement;
    expect(admin).toBeEnabled();
    expect(admin.selected).toBe(true);
  });

  it("replaces the chair in D2: Board Members first, then the organization at large", async () => {
    let sent: unknown = null;
    const withChair = {
      ...BOARD,
      event: { ...EVENT, board_order: "chair_first" },
      seats: [
        { id: "d1", name: "Dana Reyes", position: "chair", deputy: false },
        { id: "m1", name: "Lee Park", position: "member", deputy: false },
      ],
      seats_taken: 2,
      can_record_chair: false,
      can_replace_chair: true,
    };
    signedInAt(
      "/events/e1/board",
      profile,
      http.get("/api/v1/events/e1/board", () => HttpResponse.json(withChair)),
      http.post("/api/v1/events/e1/board/replace-chair", async ({ request }) => {
        sent = await request.json();
        return HttpResponse.json({
          ...withChair,
          seats: [
            { id: "c1", name: "Sam Ortiz", position: "chair", deputy: false },
            { id: "d1", name: "Dana Reyes", position: "member", deputy: false },
            { id: "m1", name: "Lee Park", position: "member", deputy: false },
          ],
        });
      }),
    );
    await userEvent.click(await screen.findByRole("button", { name: "Replace chair" }));
    const dialog = await screen.findByRole("dialog", { name: "Replace chair" });
    const newChair = within(dialog).getByLabelText("New chair, from the organization at large");
    expect(newChair).toBeDisabled();
    expect(within(dialog).getByText("Record every Board Member's answer first.")).toBeInTheDocument();

    await userEvent.selectOptions(within(dialog).getByLabelText("Why the chair is replaced"), "resigned");
    expect(within(dialog).getByText(/Dana stays on the board as a Board Member/)).toBeInTheDocument();
    await userEvent.selectOptions(within(dialog).getByLabelText("Lee Park"), "declined");
    expect(within(dialog).getByText(/Every Board Member declined/)).toBeInTheDocument();
    await userEvent.selectOptions(within(dialog).getByLabelText("New chair, from the organization at large"), "c1");
    await userEvent.click(within(dialog).getByRole("button", { name: "Replace chair" }));
    expect(await screen.findByText(/Sam Ortiz/, { selector: "strong" })).toBeInTheDocument();
    expect(sent).toEqual({ why: "resigned", answers: { m1: false }, person: "c1" });
  });

  it("shows a member the board with no actions", async () => {
    signedInAt(
      "/events/e1/board",
      profile,
      http.get("/api/v1/events/e1/board", () =>
        HttpResponse.json({ ...BOARD, can_record_chair: false, can_appoint_members: false, can_appoint_admin: false, can_remove: false }),
      ),
    );
    expect(await screen.findByText("Lee Park")).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Appoint board member" })).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Remove" })).not.toBeInTheDocument();
    expect(screen.queryByLabelText("The board's choice")).not.toBeInTheDocument();
  });

  it("tells someone without Organization Leadership why there is nothing to do", async () => {
    signedInAt(
      "/events/e1/board",
      profile,
      http.get("/api/v1/events/e1/board", () =>
        HttpResponse.json({ ...BOARD, event: { ...EVENT, board_order: "chair_first" }, seats: [], seats_taken: 0, can_appoint_chair: false, can_record_chair: false, can_appoint_members: false, can_appoint_admin: false, can_remove: false }),
      ),
    );
    expect(await screen.findByText(/You need Organization Leadership to appoint the chair/)).toBeInTheDocument();
    expect(screen.getByText(/can give you that role with Change roles on your member profile/)).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Appoint chair" })).not.toBeInTheDocument();
  });

  it("appoints the chair first on a chair-first board", async () => {
    let appointed: unknown = null;
    signedInAt(
      "/events/e1/board",
      profile,
      http.get("/api/v1/events/e1/board", () =>
        HttpResponse.json({ ...BOARD, event: { ...EVENT, board_order: "chair_first" }, seats: [], seats_taken: 0, can_appoint_chair: true, can_record_chair: false, can_appoint_members: false }),
      ),
      http.post("/api/v1/events/e1/board", async ({ request }) => {
        appointed = await request.json();
        return HttpResponse.json({ ...BOARD, event: { ...EVENT, board_order: "chair_first" }, seats: [{ id: "c1", name: "Sam Ortiz", position: "chair", deputy: false }] });
      }),
    );
    await userEvent.selectOptions(await screen.findByLabelText("Member to appoint as chair"), "c1");
    await userEvent.click(screen.getByRole("button", { name: "Appoint chair" }));
    expect(await screen.findByText(/is the Event Chair/)).toBeInTheDocument();
    expect(appointed).toEqual({ person: "c1", position: "chair" });
  });
});

describe("Delete event", () => {
  it("deletes after confirming, and returns to the organization home", async () => {
    let deleted = false;
    const EVENT = { id: "e1", name: "Turkey Triathlon", date: null, location: null, description: null, board_capacity: 5, visibility: "private", board_order: "board_first", can_edit: true, formed: false };
    signedInAt(
      "/events/e1/edit",
      profile,
      http.get("/api/v1/events/e1", () => HttpResponse.json(EVENT)),
      http.delete("/api/v1/events/e1", () => {
        deleted = true;
        return new HttpResponse(null, { status: 204 });
      }),
    );
    await userEvent.click(await screen.findByRole("button", { name: "Delete event" }));
    const confirm = screen.getByRole("alertdialog", { name: "Delete Turkey Triathlon?" });
    await userEvent.click(within(confirm).getByRole("button", { name: "Delete event" }));
    expect(await screen.findByText("No events yet")).toBeInTheDocument();
    expect(deleted).toBe(true);
  });
});

describe("Removals from the event board", () => {
  const EVENT = { id: "e1", name: "Valentine Dance", date: null, location: null, description: null, board_capacity: 5, visibility: "private", board_order: "board_first", can_edit: false, formed: false };
  const BOARD = {
    event: EVENT,
    seats: [
      { id: "m1", name: "Lee Park", position: "member", deputy: false },
      { id: "m2", name: "Sam Ortiz", position: "member", deputy: false },
    ],
    seats_taken: 2,
    event_admin_holds_seat: false,
    formed: false,
    candidates: [],
    can_appoint_chair: false,
    can_record_chair: false,
    can_appoint_members: false,
    can_appoint_admin: false,
    can_remove: false,
    can_record_deputy: false,
    can_start_removal: ["m2"],
    removals: [],
  };
  const REMOVAL = {
    id: "r1", person: "m2", name: "Sam Ortiz", position: "member", reason: "", started_by: "Lee Park",
    needs_vote: true, needs_chair: false, chair_agreed: false, leadership_approved: false,
    votes: [{ name: "Lee Park", in_favor: true }], waiting: ["Dana Reyes"], my_vote: null, voting_closed: false,
    can_vote: true, can_close_voting: false, can_approve: false, can_agree: false, can_edit: false,
  };

  it("starts a removal before the chair exists, then votes on it", async () => {
    let started: unknown = null;
    let voted: unknown = null;
    signedInAt(
      "/events/e1/board",
      profile,
      http.get("/api/v1/events/e1/board", () => HttpResponse.json(BOARD)),
      http.post("/api/v1/events/e1/removals", async ({ request }) => {
        started = await request.json();
        return HttpResponse.json({ ...BOARD, removals: [REMOVAL] });
      }),
      http.post("/api/v1/events/e1/removals/r1/vote", async ({ request }) => {
        voted = await request.json();
        return HttpResponse.json(BOARD);
      }),
    );
    await userEvent.click(await screen.findByRole("button", { name: "Start removal" }));
    const dialog = await screen.findByRole("dialog", { name: "Start removal" });
    expect(within(dialog).getByText(/unanimous vote of the Event Board, that member recused/)).toBeInTheDocument();
    await userEvent.click(within(dialog).getByRole("button", { name: "Start removal" }));
    expect(started).toEqual({ person: "m2", reason: "" });
    expect(await screen.findByRole("heading", { name: "Removals" })).toBeInTheDocument();
    expect(screen.getByText(/abstaining at the close\): Dana Reyes/)).toBeInTheDocument();
    await userEvent.click(screen.getByRole("button", { name: "Vote in favor" }));
    expect(voted).toEqual({ in_favor: true });
  });

  it("changes a vote and closes voting", async () => {
    let closed: unknown = null;
    signedInAt(
      "/events/e1/board",
      profile,
      http.get("/api/v1/events/e1/board", () =>
        HttpResponse.json({ ...BOARD, removals: [{ ...REMOVAL, my_vote: true, can_close_voting: true }] }),
      ),
      http.post("/api/v1/events/e1/removals/r1/close", async ({ request }) => {
        closed = await request.json();
        return HttpResponse.json(BOARD);
      }),
    );
    expect(await screen.findByRole("button", { name: "Change vote to against" })).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Vote in favor" })).not.toBeInTheDocument();
    expect(screen.getByText(/Not voted \(abstaining at the close\): Dana Reyes/)).toBeInTheDocument();
    await userEvent.click(screen.getByRole("button", { name: "Close voting: carries" }));
    await waitFor(() => expect(closed).toEqual({ carries: true }));
  });

  it("terminates the Event Chair with an optional reason", async () => {
    signedInAt(
      "/events/e1/board",
      profile,
      http.get("/api/v1/events/e1/board", () =>
        HttpResponse.json({ ...BOARD, seats: [{ id: "c1", name: "Dana Reyes", position: "chair", deputy: false }, ...BOARD.seats], can_start_removal: ["c1"] }),
      ),
    );
    await userEvent.click(await screen.findByRole("button", { name: "Start removal" }));
    const dialog = await screen.findByRole("dialog", { name: "Terminate" });
    expect(within(dialog).getByRole("button", { name: "Start removal" })).toBeEnabled();
    await userEvent.type(within(dialog).getByLabelText("Reason (optional)"), "Missed every meeting");
    expect(within(dialog).getByRole("button", { name: "Start removal" })).toBeEnabled();
  });

  it("records the board's election of the Deputy Board Chair", async () => {
    let sent: unknown = null;
    signedInAt(
      "/events/e1/board",
      profile,
      http.get("/api/v1/events/e1/board", () => HttpResponse.json({ ...BOARD, can_record_deputy: true })),
      http.post("/api/v1/events/e1/board/deputy", async ({ request }) => {
        sent = await request.json();
        return HttpResponse.json({ ...BOARD, seats: [BOARD.seats[0], { ...BOARD.seats[1], deputy: true }] });
      }),
    );
    expect(await screen.findByText("Not yet elected")).toBeInTheDocument();
    expect(screen.queryByText(/serves in the place of the Event Chair/)).not.toBeInTheDocument();
    await userEvent.click(screen.getByRole("button", { name: "About the Deputy Board Chair" }));
    expect(screen.getByText(/serves in the place of the Event Chair/)).toBeInTheDocument();
    await userEvent.keyboard("{Escape}");
    expect(screen.queryByText(/serves in the place of the Event Chair/)).not.toBeInTheDocument();
    await userEvent.selectOptions(screen.getByLabelText("The board's election"), "m2");
    await userEvent.click(screen.getByRole("button", { name: "Record the board's election" }));
    expect(await screen.findByText(/is the Deputy Board Chair\./)).toBeInTheDocument();
    expect(sent).toEqual({ person: "m2" });
  });
});

const REGISTRATION = {
  open: true, takes_registrants: true, approval_required: true, participant: false, can_see_participants: false, seat_holder: false,
  registration: null, attempts_left: 3, can_register: true, can_cancel: false, every_station_full: false,
  can_decide: false, pending: 0,
};

describe("Event page (screen 1)", () => {
  const BOARD = {
    event: { id: "e1", name: "Turkey Triathlon", date: "2026-11-26", location: "Park", description: "A race for all ages.", board_capacity: 5, visibility: "private", board_order: "chair_first", can_edit: false, formed: false },
    seats: [{ id: "c1", name: "Dana Lee", position: "chair", deputy: false }],
    seats_taken: 1,
    event_admin_holds_seat: false,
    formed: false,
    candidates: [],
    can_appoint_chair: false,
    can_record_chair: false,
    can_appoint_members: false,
    can_appoint_admin: false,
    can_remove: false,
    can_record_deputy: false,
    can_replace_chair: false,
    can_start_removal: [],
    removals: [],
  };

  it("opens from the event's name on O1, where Manage event stays", async () => {
    signedInAt(
      "/",
      profile,
      http.get("/api/v1/events", () => HttpResponse.json({ events: [BOARD.event] })),
    );
    expect(await screen.findByRole("link", { name: "Turkey Triathlon" })).toHaveAttribute("href", "/events/e1");
    expect(screen.getByRole("link", { name: "Manage event" })).toHaveAttribute("href", "/events/e1/board");
  });

  it("shows the chair, the board link, the stations and Register for event", async () => {
    signedInAt(
      "/events/e1",
      profile,
      http.get("/api/v1/events/e1/board", () => HttpResponse.json(BOARD)),
      http.get("/api/v1/events/e1/stations", () =>
        HttpResponse.json({
          stations: [
            { id: "s1", name: "Face Painting", description: null, capacity: 12, taken: 6, chair_id: "c1", chair_name: "Dana Lee", status: "open", join_mode: "at_once", you_are_in: false },
            { id: "s2", name: "Ring Toss", description: null, capacity: 5, taken: 0, chair_id: null, chair_name: null, status: "closed", join_mode: "at_once", you_are_in: false },
          ],
          can_create: true,
          participant: false,
        }),
      ),
      http.get("/api/v1/events/e1/registration", () => HttpResponse.json(REGISTRATION)),
    );
    expect(await screen.findByRole("heading", { level: 1, name: "Turkey Triathlon" })).toBeInTheDocument();
    expect(screen.getByText("November 26, 2026 · Park")).toBeInTheDocument();
    expect(screen.getByText("A race for all ages.")).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Dana Lee" })).toHaveAttribute("href", "/people/c1");
    expect(screen.getByRole("link", { name: "Event board" })).toHaveAttribute("href", "/events/e1/board");
    expect(screen.queryByRole("link", { name: /Event participants/ })).not.toBeInTheDocument();
    expect(await screen.findByRole("heading", { name: "Face Painting" })).toBeInTheDocument();
    expect(screen.getByText("6 of 12 spots taken")).toBeInTheDocument();
    expect(screen.getByText("Dana Lee, Station Chair")).toBeInTheDocument();
    expect(screen.getByText("No Station Chair")).toBeInTheDocument();
    expect(screen.getByText("Closed")).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Create station" })).toHaveAttribute("href", "/events/e1/stations/new");
    expect(await screen.findByRole("button", { name: "Register for event" })).toBeEnabled();
    expect(screen.queryByText("Pay to participate")).not.toBeInTheDocument();
  });
});

describe("Stations", () => {
  const EVENT = { id: "e1", name: "Halloween Bash", date: null, location: null, description: null, board_capacity: 5, visibility: "private", board_order: "chair_first", can_edit: false, formed: true };
  const STATION = { id: "s1", name: "Haunted Hallway", description: "Spooky.", capacity: 10, taken: 9, chair_id: "c1", chair_name: "Dana Reyes", status: "open", join_mode: "at_once", you_are_in: false };
  const DETAIL = {
    event: EVENT,
    station: STATION,
    members: [
      { id: "c1", name: "Dana Reyes", chair: true, joined_at: "2026-11-01T10:00:00Z" },
      { id: "m2", name: "Lee Park", chair: false, joined_at: "2026-11-02T10:00:00Z" },
    ],
    participant: true,
    can_manage: true,
    can_assign: true,
    can_join: true,
    can_leave: false,
    assign_candidates: [{ id: "p3", name: "Sam Ortiz" }],
    chair_candidates: null,
  };

  const SUCCESSION = {
    phase: "members",
    members: [{ id: "m2", name: "Lee Park", declined: false, offered: false }],
    offers: [],
    pending: null,
    my_offer: null,
    election: null,
    officer: true,
    offer_to: [{ id: "m2", name: "Lee Park" }],
    volunteers: [],
    can_volunteer: false,
    volunteered: false,
    can_record: true,
    can_start_vote: true,
    can_vote: false,
    station_member: false,
  };

  it("lets a participant join a station with an open spot", async () => {
    let joined = false;
    signedInAt(
      "/events/e1/stations/s1",
      profile,
      http.get("/api/v1/events/e1/stations/s1", () => HttpResponse.json(DETAIL)),
      http.post("/api/v1/events/e1/stations/s1/members", () => {
        joined = true;
        return HttpResponse.json({ ...DETAIL, station: { ...STATION, taken: 10, status: "full", you_are_in: true }, can_join: false, can_leave: true });
      }),
    );
    expect(await screen.findByRole("heading", { level: 1, name: "Haunted Hallway" })).toBeInTheDocument();
    expect(screen.getByText("Dana Reyes, Station Chair")).toBeInTheDocument();
    expect(screen.getByText("9 of 10 spots taken")).toBeInTheDocument();
    await userEvent.click(screen.getByRole("button", { name: "Join station" }));
    expect(await screen.findByRole("button", { name: "Leave station" })).toBeInTheDocument();
    expect(joined).toBe(true);
    expect(screen.getByText("You are in")).toBeInTheDocument();
  });

  it("assigns a participant on the roster (D3) and removes one with D4", async () => {
    let assigned: unknown = null;
    let removed = "";
    signedInAt(
      "/events/e1/stations/s1/roster",
      profile,
      http.get("/api/v1/events/e1/stations/s1", () => HttpResponse.json(DETAIL)),
      http.post("/api/v1/events/e1/stations/s1/members", async ({ request }) => {
        assigned = await request.json();
        return HttpResponse.json(DETAIL);
      }),
      http.delete("/api/v1/events/e1/stations/s1/members/:person", ({ params }) => {
        removed = String(params.person);
        return HttpResponse.json(DETAIL);
      }),
    );
    expect(await screen.findByRole("heading", { name: "Haunted Hallway roster" })).toBeInTheDocument();
    expect(screen.getByText("Station Chair")).toBeInTheDocument();
    expect(screen.getAllByRole("button", { name: "Remove from station" })).toHaveLength(1);
    expect(screen.getByRole("link", { name: "Change capacity" })).toHaveAttribute("href", "/events/e1/stations/s1/edit");
    await userEvent.click(screen.getByRole("button", { name: "Assign member" }));
    const assign = screen.getByRole("dialog", { name: "Assign member to Haunted Hallway" });
    expect(within(assign).getByText(/This assignment fills the station/)).toBeInTheDocument();
    await userEvent.selectOptions(within(assign).getByLabelText("Member"), "p3");
    await userEvent.click(within(assign).getByRole("button", { name: "Assign member" }));
    await waitFor(() => expect(assigned).toEqual({ person: "p3" }));
    await userEvent.click(screen.getByRole("button", { name: "Remove from station" }));
    const confirm = screen.getByRole("alertdialog", { name: "Remove Lee Park from Haunted Hallway?" });
    await userEvent.click(within(confirm).getByRole("button", { name: "Remove from station" }));
    await waitFor(() => expect(removed).toBe("m2"));
  });

  it("replaces the Station Chair (D2): records why and opens the seat", async () => {
    let sent: unknown = null;
    signedInAt(
      "/events/e1/stations/s1/roster",
      profile,
      http.get("/api/v1/events/e1/stations/s1", () => HttpResponse.json({ ...DETAIL, can_replace: true, can_terminate: false })),
      http.post("/api/v1/events/e1/stations/s1/chair/vacancy", async ({ request }) => {
        sent = await request.json();
        return HttpResponse.json({ ...DETAIL, station: { ...STATION, chair_id: null, chair_name: null, status: "closed" } });
      }),
      http.get("/api/v1/events/e1/stations/s1/succession", () => HttpResponse.json(SUCCESSION)),
    );
    await userEvent.click(await screen.findByRole("button", { name: "Replace chair" }));
    const dialog = screen.getByRole("dialog", { name: "Replace the Station Chair of Haunted Hallway" });
    expect(within(dialog).queryByRole("radio", { name: /Termination/ })).not.toBeInTheDocument();
    await userEvent.click(within(dialog).getByRole("radio", { name: "The chair resigned" }));
    expect(within(dialog).getByText(/keeps their spot/)).toBeInTheDocument();
    await userEvent.click(within(dialog).getByRole("button", { name: "Replace chair" }));
    await waitFor(() => expect(sent).toEqual({ why: "resigned" }));
    expect(await screen.findByRole("heading", { name: "The Station Chair seat is open" })).toBeInTheDocument();
  });

  it("offers the open seat to station members one at a time, and records an election", async () => {
    const calls: string[] = [];
    let state: Record<string, unknown> = SUCCESSION;
    signedInAt(
      "/events/e1/stations/s1",
      profile,
      http.get("/api/v1/events/e1/stations/s1", () =>
        HttpResponse.json({ ...DETAIL, can_join: false, station: { ...STATION, chair_id: null, chair_name: null, status: "closed" }, members: [DETAIL.members[1]] }),
      ),
      http.get("/api/v1/events/e1/stations/s1/succession", () => HttpResponse.json(state)),
      http.post("/api/v1/events/e1/stations/s1/succession/offer", async ({ request }) => {
        calls.push(`offer ${JSON.stringify(await request.json())}`);
        state = { ...SUCCESSION, offer_to: [], pending: { id: "o1", person_id: "m2", name: "Lee Park", kind: "offer", status: "pending", made_at: "2026-12-03T10:00:00Z", answered_at: null }, members: [{ id: "m2", name: "Lee Park", declined: false, offered: true }] };
        return HttpResponse.json(state);
      }),
      http.post("/api/v1/events/e1/stations/s1/succession/record-election", async ({ request }) => {
        calls.push(`record ${JSON.stringify(await request.json())}`);
        return new HttpResponse(null, { status: 204 });
      }),
    );
    expect(await screen.findByText(/Offer the seat to the station's members one at a time/)).toBeInTheDocument();
    expect(screen.getByText("Not yet offered")).toBeInTheDocument();
    await userEvent.selectOptions(screen.getByLabelText("Offer the seat to"), "m2");
    await userEvent.click(screen.getByRole("button", { name: "Offer the seat" }));
    expect(await screen.findByText("Offered to Lee Park. Waiting for an answer.")).toBeInTheDocument();
    expect(screen.queryByLabelText("Offer the seat to")).not.toBeInTheDocument();
    await userEvent.selectOptions(screen.getByLabelText("Elected chair"), "m2");
    await userEvent.click(screen.getByRole("button", { name: "Record the election" }));
    await waitFor(() => expect(calls).toEqual(['offer {"person":"m2"}', 'record {"person":"m2"}']));
  });

  it("lets the Station Chair resign and keep the spot", async () => {
    let resigned = false;
    signedInAt(
      "/events/e1/stations/s1",
      profile,
      http.get("/api/v1/events/e1/stations/s1", () =>
        HttpResponse.json({ ...DETAIL, can_join: false, can_resign: true, station: { ...STATION, you_are_in: true } }),
      ),
      http.delete("/api/v1/events/e1/stations/s1/chair", () => {
        resigned = true;
        return HttpResponse.json({ ...DETAIL, can_join: false, can_resign: false, station: { ...STATION, chair_id: null, chair_name: null, status: "closed", you_are_in: true } });
      }),
    );
    await userEvent.click(await screen.findByRole("button", { name: "Resign as Station Chair" }));
    const confirm = screen.getByRole("alertdialog", { name: "Resign as Station Chair of Haunted Hallway?" });
    await userEvent.click(within(confirm).getByRole("button", { name: "Resign" }));
    await waitFor(() => expect(resigned).toBe(true));
    expect(await screen.findByText(/No Station Chair/)).toBeInTheDocument();
  });

  it("creates a station from S3 and shows a refused capacity under its field", async () => {
    let sent: unknown = null;
    signedInAt(
      "/events/e1/stations/new",
      profile,
      http.get("/api/v1/events/e1/board", () =>
        HttpResponse.json({
          event: EVENT,
          seats: [{ id: SESSION.account.id, name: "Dana Reyes", position: "chair", deputy: false }],
          seats_taken: 1,
          event_admin_holds_seat: false,
          formed: true,
          candidates: [{ id: "p3", name: "Sam Ortiz" }],
          can_appoint_chair: false,
          can_record_chair: false,
          can_appoint_members: true,
          can_appoint_admin: false,
          can_remove: true,
          can_record_deputy: true,
          can_replace_chair: false,
          can_start_removal: [],
          removals: [],
        }),
      ),
      http.post("/api/v1/events/e1/stations", async ({ request }) => {
        sent = await request.json();
        return HttpResponse.json({ code: "invalid_fields", message: "Check the fields marked below.", fields: [{ field: "capacity", message: "Enter 1 or more." }] }, { status: 422 });
      }),
    );
    expect(await screen.findByRole("heading", { name: "Create station" })).toBeInTheDocument();
    expect(screen.getByRole("radio", { name: /Join at once/ })).toBeChecked();
    await userEvent.type(screen.getByLabelText("Station name"), "Ring Toss");
    await userEvent.type(screen.getByLabelText("Capacity"), "0");
    await userEvent.selectOptions(screen.getByLabelText("Station chair"), "p3");
    await userEvent.click(screen.getByRole("button", { name: "Create station" }));
    expect(await screen.findByText("Enter 1 or more.")).toBeInTheDocument();
    expect(sent).toEqual({ name: "Ring Toss", description: "", capacity: "0", chair: "p3", approval: false });
  });
});

describe("Register for event", () => {
  const EVENT = { id: "e1", name: "Halloween Bash", date: null, location: null, description: null, board_capacity: 5, visibility: "private", board_order: "chair_first", can_edit: false, formed: true };
  const BOARD = { event: EVENT, seats: [], seats_taken: 0, event_admin_holds_seat: false, formed: true, candidates: [], can_appoint_chair: false, can_record_chair: false, can_appoint_members: false, can_appoint_admin: false, can_remove: false, can_record_deputy: false, can_replace_chair: false, can_start_removal: [], removals: [] };
  const page = [
    http.get("/api/v1/events/e1/board", () => HttpResponse.json(BOARD)),
    http.get("/api/v1/events/e1/stations", () => HttpResponse.json({ stations: [], can_create: false, participant: false })),
  ];

  it("registers, then shows the registration waiting with Cancel registration", async () => {
    let state: Record<string, unknown> = { ...REGISTRATION, every_station_full: true };
    signedInAt(
      "/events/e1",
      profile,
      ...page,
      http.get("/api/v1/events/e1/registration", () => HttpResponse.json(state)),
      http.post("/api/v1/events/e1/registration", () => {
        state = { ...REGISTRATION, can_register: false, can_cancel: true, registration: { id: "r1", status: "pending", sent_at: "2026-11-29T15:00:00Z" } };
        return HttpResponse.json(state);
      }),
    );
    expect(await screen.findByText(/pool of unassigned participants/)).toBeInTheDocument();
    expect(screen.queryByRole("link", { name: "Event participants" })).not.toBeInTheDocument();
    await userEvent.click(screen.getByRole("button", { name: "Register for event" }));
    expect(await screen.findByText("Pending approval")).toBeInTheDocument();
    await userEvent.click(screen.getByRole("button", { name: "Cancel registration" }));
    expect(screen.getByRole("alertdialog", { name: "Cancel your registration for Halloween Bash?" })).toBeInTheDocument();
  });

  it("approves a registration on the Approval queue (S4)", async () => {
    let sent: unknown = null;
    const waiting = { id: "r1", person_id: "p3", name: "Sam Ortiz", status: "pending", sent_at: "2026-11-29T15:00:00Z", decided_by: null, decided_position: null, decided_at: null };
    const approved = { ...waiting, status: "approved", decided_by: "Dana Reyes", decided_position: "Event Chair", decided_at: "2026-11-29T16:00:00Z" };
    signedInAt(
      "/events/e1/registrations",
      profile,
      // The page reads the queue again after an answer.
      http.get("/api/v1/events/e1/registrations", () =>
        HttpResponse.json(sent ? { event: EVENT, waiting: [], decided: [approved] } : { event: EVENT, waiting: [waiting], decided: [] }),
      ),
      http.post("/api/v1/events/e1/registrations/r1/decision", async ({ request }) => {
        sent = await request.json();
        return HttpResponse.json({ event: EVENT, waiting: [], decided: [approved] });
      }),
    );
    expect(await screen.findByText("1 registration is waiting for a decision.")).toBeInTheDocument();
    await userEvent.click(screen.getByRole("button", { name: "Approve registration" }));
    expect(await screen.findByText(/Approved by Dana Reyes, Event Chair/)).toBeInTheDocument();
    expect(sent).toEqual({ approve: true });
  });

  it("sorts the Approval queue", async () => {
    const entry = (id: string, name: string, sent: string) => ({ id, person_id: id, name, status: "pending", sent_at: sent, decided_by: null, decided_position: null, decided_at: null });
    signedInAt(
      "/events/e1/registrations",
      profile,
      http.get("/api/v1/events/e1/registrations", () =>
        HttpResponse.json({ event: EVENT, waiting: [entry("a", "Zoe Adams", "2026-11-28T15:00:00Z"), entry("b", "Ben Okoro", "2026-11-29T15:00:00Z")], decided: [] }),
      ),
    );
    await screen.findByText("2 registrations are waiting for a decision.");
    const names = () => screen.getAllByRole("link").map((l) => l.textContent).filter((t) => t === "Zoe Adams" || t === "Ben Okoro");
    expect(names()).toEqual(["Zoe Adams", "Ben Okoro"]);
    await userEvent.selectOptions(screen.getByLabelText("Sort by"), "name");
    expect(names()).toEqual(["Ben Okoro", "Zoe Adams"]);
    await userEvent.selectOptions(screen.getByLabelText("Sort by"), "newest");
    expect(names()).toEqual(["Ben Okoro", "Zoe Adams"]);
  });

  it("lists participants, with the unassigned pool, and My registrations", async () => {
    signedInAt(
      "/events/e1/participants",
      profile,
      http.get("/api/v1/events/e1/participants", () =>
        HttpResponse.json({
          event: EVENT,
          participants: [
            { id: "c1", name: "Dana Reyes", roles: ["Event Chair"], stations: ["Cake Walk"], unassigned: false },
            { id: "p3", name: "Sam Ortiz", roles: [], stations: [], unassigned: true },
          ],
        }),
      ),
    );
    expect(await screen.findByRole("heading", { name: "Unassigned participants" })).toBeInTheDocument();
    expect(screen.getByText("2 participants")).toBeInTheDocument();
    expect(screen.getByText("Stations: Cake Walk")).toBeInTheDocument();
  });

  it("shows My registrations (screen 6)", async () => {
    signedInAt(
      "/my-registrations",
      profile,
      http.get("/api/v1/my-registrations", () =>
        HttpResponse.json({
          registrations: [{ event: EVENT, status: "approved", seat_holder: false, can_cancel: true, stations: [{ id: "s1", name: "Cake Walk", chair: false }] }],
        }),
      ),
    );
    expect(await screen.findByRole("link", { name: "Halloween Bash" })).toBeInTheDocument();
    expect(screen.getByText("You are in 1 station.")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Leave station" })).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Cancel registration" })).toBeInTheDocument();
  });

  it("lets a Board Member resign on My registrations; the Event Chair is told how", async () => {
    let resigned = false;
    signedInAt(
      "/my-registrations",
      profile,
      http.get("/api/v1/my-registrations", () =>
        HttpResponse.json({
          registrations: [
            { event: EVENT, status: "approved", seat_holder: true, can_cancel: false, stations: [], board: "member", deputy: true },
            { event: { ...EVENT, id: "e2", name: "Book Fair" }, status: "approved", seat_holder: true, can_cancel: false, stations: [], board: "chair", deputy: false },
          ],
        }),
      ),
      http.delete("/api/v1/events/e1/board/seat", () => {
        resigned = true;
        return new HttpResponse(null, { status: 204 });
      }),
    );
    expect(await screen.findByText("Board Member (Deputy Board Chair)")).toBeInTheDocument();
    expect(screen.getByText("To resign, tell Organization Leadership")).toBeInTheDocument();
    await userEvent.click(screen.getByRole("button", { name: "Resign" }));
    const confirm = screen.getByRole("alertdialog", { name: "Resign as Board Member (Deputy Board Chair) of Halloween Bash?" });
    await userEvent.click(within(confirm).getByRole("button", { name: "Resign" }));
    await waitFor(() => expect(resigned).toBe(true));
  });
});

describe("Invitations (D6)", () => {
  it("invites someone not listed, by email, to join an event", async () => {
    let sent: unknown = null;
    signedInAt(
      "/members",
      profile,
      http.get("/api/v1/members", () => HttpResponse.json({ members: [] })),
      http.get("/api/v1/invitations/options", () =>
        HttpResponse.json({ events: [{ id: "e1", name: "Halloween Bash" }], can_invite_account: true, members: [{ id: "p3", name: "Sam Ortiz" }] }),
      ),
      http.post("/api/v1/invitations", async ({ request }) => {
        sent = await request.json();
        return new HttpResponse(null, { status: 204 });
      }),
    );
    await userEvent.click(await screen.findByRole("button", { name: "Invite member" }));
    const dialog = screen.getByRole("dialog", { name: "Invite member" });
    await userEvent.selectOptions(within(dialog).getByLabelText("Person"), "email");
    await userEvent.type(within(dialog).getByLabelText("Email address"), "kim@example.org");
    await userEvent.click(within(dialog).getByRole("button", { name: "Send invitation" }));
    expect(await within(dialog).findByText(/The invitation is on its way/)).toBeInTheDocument();
    expect(sent).toEqual({ kind: "join_event", event: "e1", person: "", email: "kim@example.org" });
  });

  it("accepts an invitation from its link", async () => {
    let accepted = false;
    signedInAt(
      "/invitation?token=abc",
      profile,
      http.get("/api/v1/invitation", () =>
        HttpResponse.json(
          accepted
            ? { kind: "join_event", event_id: "e1", event_name: "Halloween Bash", sender: "Dana Reyes", email: "sam@example.org", state: "accepted" }
            : { kind: "join_event", event_id: "e1", event_name: "Halloween Bash", sender: "Dana Reyes", email: "sam@example.org", state: "open" },
        ),
      ),
      http.post("/api/v1/invitation/accept", () => {
        accepted = true;
        return HttpResponse.json({ kind: "join_event", event_id: "e1", event_name: "Halloween Bash", sender: "Dana Reyes", email: "sam@example.org", state: "accepted" });
      }),
    );
    expect(await screen.findByText("Dana Reyes invites you to join Halloween Bash.")).toBeInTheDocument();
    await userEvent.click(screen.getByRole("button", { name: "Accept invitation" }));
    expect(await screen.findByText(/You accepted/)).toBeInTheDocument();
  });
});

describe("Joining a station with approval (screens 7, 8, 9)", () => {
  const EVENT = { id: "e1", name: "Halloween Bash", date: null, location: null, description: null, board_capacity: 5, visibility: "private", board_order: "chair_first", can_edit: false, formed: true };
  const STATION = { id: "s1", name: "Face Painting", description: null, capacity: 12, taken: 6, chair_id: "c1", chair_name: "Dana Reyes", status: "open", join_mode: "with_approval", you_are_in: false };
  const DETAIL = { event: EVENT, station: STATION, members: [], participant: true, can_manage: false, can_assign: false, can_join: false, can_leave: false, can_request: true, my_request: null, can_decide: false, waiting: 0, assign_candidates: null, chair_candidates: null };

  it("sends a request, shows it waiting, and offers Withdraw request", async () => {
    signedInAt(
      "/events/e1/stations/s1",
      profile,
      http.get("/api/v1/events/e1/stations/s1", () => HttpResponse.json(DETAIL)),
      http.post("/api/v1/events/e1/stations/s1/requests", () =>
        HttpResponse.json({
          ...DETAIL,
          can_request: false,
          my_request: { id: "r1", person_id: "p1", name: "Sam Ortiz", status: "pending", reason: null, sent_at: "2026-12-02T15:00:00Z", expires_at: "2026-12-07T15:00:00Z", decided_by: null, decided_at: null, other_stations: 0, declined_before: 0 },
        }),
      ),
    );
    expect(await screen.findByText("Requires approval")).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Join station" })).not.toBeInTheDocument();
    await userEvent.click(screen.getByRole("button", { name: "Request to join" }));
    expect(await screen.findByText("Pending approval")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Withdraw request" })).toBeInTheDocument();
  });

  it("lets the Station Chair decline with a reason", async () => {
    let sent: unknown = null;
    const waiting = { id: "r1", person_id: "p3", name: "Sam Ortiz", status: "pending", reason: null, sent_at: "2026-12-02T15:00:00Z", expires_at: "2026-12-07T15:00:00Z", decided_by: null, decided_at: null, other_stations: 1, declined_before: 0 };
    signedInAt(
      "/events/e1/stations/s1/requests",
      profile,
      http.get("/api/v1/events/e1/stations/s1/requests", () =>
        HttpResponse.json(sent ? { event: EVENT, station: STATION, waiting: [], decided: [{ ...waiting, status: "declined", reason: "Full", decided_by: "Dana Reyes", decided_at: "2026-12-02T16:00:00Z" }] } : { event: EVENT, station: STATION, waiting: [waiting], decided: [] }),
      ),
      http.post("/api/v1/events/e1/stations/s1/requests/r1/decision", async ({ request }) => {
        sent = await request.json();
        return HttpResponse.json({ event: EVENT, station: STATION, waiting: [], decided: [{ ...waiting, status: "declined", reason: "Full", decided_by: "Dana Reyes", decided_at: "2026-12-02T16:00:00Z" }] });
      }),
    );
    expect(await screen.findByText("1 request is waiting for your answer. You decide them as Station Chair.")).toBeInTheDocument();
    expect(screen.getByText(/In 1 other station/)).toBeInTheDocument();
    await userEvent.click(screen.getByRole("button", { name: "Decline request" }));
    await userEvent.type(screen.getByLabelText("Reason (optional)"), "Full");
    const form = screen.getByRole("heading", { name: "Decline request" }).closest("form")!;
    await userEvent.click(within(form).getByRole("button", { name: "Decline request" }));
    expect(await screen.findByText(/Declined by Dana Reyes/)).toBeInTheDocument();
    expect(sent).toEqual({ approve: false, reason: "Full" });
  });
});
