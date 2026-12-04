import { useEffect, useId, useState } from "react";
import { Link, useParams } from "react-router-dom";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  ApiError,
  cancelRegistration,
  decideRegistration,
  getApprovalQueue,
  getMyRegistrations,
  getParticipants,
  getRegistration,
  registerForEvent,
  removeFromStation,
  resignBoardSeat,
  type MyRegistration,
  type QueueEntry,
  type RegistrationState,
} from "@/api/client";
import { useSession } from "@/session";
import SignedInShell from "@/pages/SignedInShell";
import { Alert } from "@/pages/account/parts";
import NoAccess from "@/pages/organization/NoAccess";
import { formatDate } from "@/pages/organization/OrgHome";

/* Register for event (16B.2 feature 6): the registration panel on the Event
   page (screens 1 and 2), the Approval queue (S4), My registrations (screen 6)
   and the Event participants list. Pay to participate stays hidden (feature
   17); invitations (D6) are the next step. */

function message(err: unknown) {
  if (err instanceof ApiError) return err.fields[0]?.message ?? err.message;
  return "Something went wrong on our side. Try again.";
}

const sentOn = (iso: string) =>
  new Date(iso).toLocaleDateString("en-US", {
    month: "long",
    day: "numeric",
    year: "numeric",
  });

/* Everything a registration change touches. */
function useRefresh() {
  const queryClient = useQueryClient();
  return () => {
    for (const key of [
      "registration",
      "my-registrations",
      "stations",
      "station",
      "participants",
      "queue",
      "events",
    ]) {
      void queryClient.invalidateQueries({ queryKey: [key] });
    }
  };
}

/* D4's confirmation, for cancelling a registration. Focus starts on Keep. */
function CancelDialog({
  eventId,
  eventName,
  onClose,
}: {
  eventId: string;
  eventName: string;
  onClose: () => void;
}) {
  const { session } = useSession();
  const refresh = useRefresh();
  const queryClient = useQueryClient();
  const save = useMutation({
    mutationFn: () => cancelRegistration(session!.access_token, eventId),
    onSuccess: (state) => {
      queryClient.setQueryData(["registration", eventId], state);
      refresh();
      onClose();
    },
  });
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => e.key === "Escape" && onClose();
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [onClose]);
  return (
    <div
      className="pe-scrim pe-overlay"
      onClick={(ev) => ev.target === ev.currentTarget && onClose()}
    >
      <div
        className="pe-dialog"
        role="alertdialog"
        aria-modal="true"
        aria-labelledby="cancel-title"
      >
        <h1 className="pe-dialog__title" id="cancel-title">
          Cancel your registration for {eventName}?
        </h1>
        <p className="pe-dialog__body">
          You leave the event and any of its stations you are in. You have three
          attempts to register; the third cancellation or decline is final.
        </p>
        {save.isError && <Alert>{message(save.error)}</Alert>}
        <div className="pe-dialog__actions">
          <button
            className="pe-btn pe-btn--secondary"
            type="button"
            autoFocus
            onClick={onClose}
          >
            Keep registration
          </button>
          <button
            className="pe-btn pe-btn--danger"
            type="button"
            disabled={save.isPending}
            onClick={() => save.mutate()}
          >
            Cancel registration
          </button>
        </div>
      </div>
    </div>
  );
}

export function RegistrationPanel({
  eventId,
  eventName,
  orgName,
}: {
  eventId: string;
  eventName: string;
  orgName: string;
}) {
  const { session } = useSession();
  const state = useQuery({
    queryKey: ["registration", eventId],
    queryFn: () => getRegistration(session!.access_token, eventId),
    enabled: !!session,
  });
  if (state.isError)
    return (
      <Alert>
        Your registration did not load. Reload the page to try again.
      </Alert>
    );
  if (!state.data) return <section />;
  return (
    <Panel
      state={state.data}
      eventId={eventId}
      eventName={eventName}
      orgName={orgName}
    />
  );
}

function Panel({
  state,
  eventId,
  eventName,
  orgName,
}: {
  state: RegistrationState;
  eventId: string;
  eventName: string;
  orgName: string;
}) {
  const { session } = useSession();
  const refresh = useRefresh();
  const queryClient = useQueryClient();
  const [cancelling, setCancelling] = useState(false);
  const register = useMutation({
    mutationFn: () => registerForEvent(session!.access_token, eventId),
    onSuccess: (s) => {
      queryClient.setQueryData(["registration", eventId], s);
      refresh();
    },
  });
  const reg = state.registration;
  const pending = reg?.status === "pending" && !state.participant;
  const heading =
    state.participant || pending
      ? "Your registration"
      : "Register for this event";
  return (
    <section
      className="pe-card pe-stack"
      aria-labelledby="registration-heading"
    >
      <h2 className="pe-card__title" id="registration-heading">
        {heading}
      </h2>
      {register.isError && <Alert>{message(register.error)}</Alert>}
      {state.participant && (
        <>
          <div>
            <span className="pe-badge pe-badge--positive">
              You are a participant
            </span>
          </div>
          <p className="pe-dialog__body">
            Choose your stations from the list on this page.
          </p>
        </>
      )}
      {pending && reg && (
        <>
          <div>
            <span className="pe-badge pe-badge--neutral">Pending approval</span>
          </div>
          <p className="pe-dialog__body">
            The event board is reviewing your registration. You will get an
            email when it is decided. You choose your stations after it is
            approved.
          </p>
          <p className="pe-note">Sent {sentOn(reg.sent_at)}</p>
        </>
      )}
      {!state.participant && !pending && (
        <>
          {reg?.status === "declined" && (
            <p className="pe-dialog__body">Your registration was declined.</p>
          )}
          {!state.open && (
            <p className="pe-dialog__body">
              Registration for {eventName} opens once the board is formed.
            </p>
          )}
          {state.open && !state.takes_registrants && (
            <p className="pe-dialog__body">
              {eventName} does not take registrations.
            </p>
          )}
          {state.open &&
            state.takes_registrants &&
            state.attempts_left === 0 && (
              <p className="pe-dialog__body">
                You have used your three attempts to register for {eventName}.
              </p>
            )}
          {state.can_register && (
            <>
              {state.approval_required && (
                <p className="pe-dialog__body">
                  {orgName} approves each registration. After approval you
                  choose your stations.
                </p>
              )}
              {state.every_station_full && (
                <p className="pe-dialog__body">
                  Every station is full. You may still register; you join the
                  pool of unassigned participants.
                </p>
              )}
              {state.attempts_left < 3 && (
                <p className="pe-note">
                  {state.attempts_left} of 3 attempts left.
                </p>
              )}
              <button
                className="pe-btn pe-btn--primary"
                type="button"
                disabled={register.isPending}
                onClick={() => register.mutate()}
              >
                Register for event
              </button>
            </>
          )}
        </>
      )}
      {state.can_cancel && (
        <div className="pe-actions">
          <button
            className="pe-btn pe-btn--secondary"
            type="button"
            onClick={() => setCancelling(true)}
          >
            Cancel registration
          </button>
        </div>
      )}
      {state.can_decide && (
        <Link className="pe-link" to={`/events/${eventId}/registrations`}>
          Approval queue ({state.pending} waiting)
        </Link>
      )}
      {cancelling && (
        <CancelDialog
          eventId={eventId}
          eventName={eventName}
          onClose={() => setCancelling(false)}
        />
      )}
    </section>
  );
}

/* S4, Approval queue, for the event board (7B.6). The first answer counts. */
export function ApprovalQueuePage() {
  const { address, session } = useSession();
  const { id = "" } = useParams();
  const queryClient = useQueryClient();
  const refresh = useRefresh();
  const [sort, setSort] = useState<"oldest" | "newest" | "name" | "name_desc">(
    "oldest",
  );
  const sortId = useId();
  const queue = useQuery({
    queryKey: ["queue", id],
    queryFn: () => getApprovalQueue(session!.access_token, id),
    enabled: !!session,
    retry: false,
  });
  const decide = useMutation({
    mutationFn: (v: { entry: string; approve: boolean }) =>
      decideRegistration(session!.access_token, id, v.entry, v.approve),
    onSuccess: (q) => queryClient.setQueryData(["queue", id], q),
    onSettled: refresh,
  });
  if (address?.kind !== "organization") return null;
  if (queue.error instanceof ApiError && queue.error.status === 404)
    return <NoAccess />;
  const q = queue.data;
  // Sorting (the owner's request of December 2, 2026). Dates sort the waiting
  // list by when it was sent and the decided list by when it was decided.
  const when = (x: QueueEntry) => x.decided_at ?? x.sent_at;
  const sorted = (list: QueueEntry[]) =>
    [...list].sort((a, b) => {
      switch (sort) {
        case "newest":
          return when(b).localeCompare(when(a));
        case "name":
          return a.name.localeCompare(b.name, undefined, {
            sensitivity: "base",
          });
        case "name_desc":
          return b.name.localeCompare(a.name, undefined, {
            sensitivity: "base",
          });
        default:
          return when(a).localeCompare(when(b));
      }
    });
  const line = (x: QueueEntry) => (
    <div className="pe-list__who">
      <Link
        className="pe-link pe-list__name"
        to={
          x.person_id === session?.account.id
            ? "/profile"
            : `/people/${x.person_id}`
        }
      >
        {x.name}
      </Link>
      <span className="pe-list__email">
        {x.decided_by
          ? `${x.status === "declined" ? "Declined" : "Approved"} by ${x.decided_by}, ${x.decided_position} · ${sentOn(x.decided_at!)}${x.status === "cancelled" ? " · since cancelled" : ""}`
          : `Sent ${sentOn(x.sent_at)}`}
      </span>
    </div>
  );
  return (
    <SignedInShell full>
      {queue.isError && (
        <Alert>
          The approval queue did not load. Reload the page to try again.
        </Alert>
      )}
      {q && (
        <>
          <div>
            <Link className="pe-link" to={`/events/${id}`}>
              Back to {q.event.name}
            </Link>
          </div>
          <div className="pe-stack pe-stack--tight">
            <span className="pe-eyebrow">Event · {q.event.name}</span>
            <h1 className="pe-page-title">Approval queue</h1>
            <p className="pe-text">
              {q.waiting.length === 1
                ? "1 registration is"
                : `${q.waiting.length} registrations are`}{" "}
              waiting for a decision.
            </p>
            <p className="pe-note">
              Every member of the event board, the chair and the Event
              Administrator may decide. The first answer counts.
            </p>
          </div>
          {decide.isError && <Alert>{message(decide.error)}</Alert>}
          {q.waiting.length + q.decided.length > 1 && (
            <div className="pe-field pe-field--short">
              <label className="pe-field__label" htmlFor={sortId}>
                Sort by
              </label>
              <select
                className="pe-input"
                id={sortId}
                value={sort}
                onChange={(ev) => setSort(ev.target.value as typeof sort)}
              >
                <option value="oldest">Oldest first</option>
                <option value="newest">Newest first</option>
                <option value="name">Name, A to Z</option>
                <option value="name_desc">Name, Z to A</option>
              </select>
            </div>
          )}
          {q.waiting.length > 0 && (
            <section className="pe-card">
              <div className="pe-list">
                {sorted(q.waiting).map((x) => (
                  <div key={x.id} className="pe-list__item">
                    {line(x)}
                    <div className="pe-actions">
                      <button
                        className="pe-btn pe-btn--secondary"
                        type="button"
                        disabled={decide.isPending}
                        onClick={() =>
                          decide.mutate({ entry: x.id, approve: true })
                        }
                      >
                        Approve registration
                      </button>
                      <button
                        className="pe-btn pe-btn--secondary"
                        type="button"
                        disabled={decide.isPending}
                        onClick={() =>
                          decide.mutate({ entry: x.id, approve: false })
                        }
                      >
                        Decline registration
                      </button>
                    </div>
                  </div>
                ))}
              </div>
            </section>
          )}
          {q.decided.length > 0 && (
            <section className="pe-stack">
              <h2 className="pe-section-title">Decided</h2>
              <div className="pe-card">
                <div className="pe-list">
                  {sorted(q.decided).map((x) => (
                    <div key={x.id} className="pe-list__item">
                      {line(x)}
                    </div>
                  ))}
                </div>
              </div>
            </section>
          )}
        </>
      )}
    </SignedInShell>
  );
}

/* Screen 6, My registrations. Waiting lists are a later release. */
export function MyRegistrationsPage() {
  const { address, session } = useSession();
  const mine = useQuery({
    queryKey: ["my-registrations"],
    queryFn: () => getMyRegistrations(session!.access_token),
    enabled: !!session,
  });
  if (address?.kind !== "organization") return null;
  const orgName = address.organization.name;
  return (
    <SignedInShell full>
      <div>
        <Link className="pe-link" to="/">
          Back to {orgName}
        </Link>
      </div>
      <div className="pe-stack pe-stack--tight">
        <h1 className="pe-page-title">My registrations</h1>
        <p className="pe-lead">Your events and stations in {orgName}.</p>
      </div>
      {mine.isError && (
        <Alert>
          Your registrations did not load. Reload the page to try again.
        </Alert>
      )}
      {mine.data?.length === 0 && (
        <div className="pe-card pe-stack pe-empty">
          <p className="pe-dialog__body">
            You have not registered for an event yet.
          </p>
        </div>
      )}
      {mine.data?.map((m) => (
        <MyEvent key={m.event.id} mine={m} />
      ))}
    </SignedInShell>
  );
}

const BOARD_LABEL = {
  chair: "Event Chair",
  member: "Board Member",
  event_administrator: "Event Administrator",
} as const;

/* A seat on the event board, with Resign (5D.3). A person who resigns stays
   a participant. The Event Chair resigns through Replace chair (D2), which
   Organization Leadership records. */
function BoardSeat({ mine }: { mine: MyRegistration }) {
  const { session } = useSession();
  const refresh = useRefresh();
  const [asking, setAsking] = useState(false);
  const e = mine.event;
  const label =
    (mine.board && BOARD_LABEL[mine.board]) +
    (mine.deputy ? " (Deputy Board Chair)" : "");
  const save = useMutation({
    mutationFn: () => resignBoardSeat(session!.access_token, e.id),
    onSuccess: () => {
      setAsking(false);
      refresh();
    },
  });
  return (
    <div className="pe-list">
      <div className="pe-list__item">
        <div className="pe-list__who">
          <span className="pe-list__name">Event board</span>
          <span className="pe-list__email">{label}</span>
        </div>
        {mine.board === "chair" ? (
          <span className="pe-list__email">
            To resign, tell Organization Leadership
          </span>
        ) : (
          <button
            className="pe-btn pe-btn--secondary"
            type="button"
            onClick={() => setAsking(true)}
          >
            Resign
          </button>
        )}
      </div>
      {asking && (
        <div
          className="pe-scrim pe-overlay"
          onClick={(ev) => ev.target === ev.currentTarget && setAsking(false)}
        >
          <div
            className="pe-dialog"
            role="alertdialog"
            aria-modal="true"
            aria-labelledby="resign-board-title"
          >
            <h1 className="pe-dialog__title" id="resign-board-title">
              Resign as {label} of {e.name}?
            </h1>
            <p className="pe-dialog__body">
              You leave the event board and stay a participant of {e.name}.
            </p>
            {save.isError && <Alert>{message(save.error)}</Alert>}
            <div className="pe-dialog__actions">
              <button
                className="pe-btn pe-btn--secondary"
                type="button"
                autoFocus
                onClick={() => setAsking(false)}
              >
                Keep my seat
              </button>
              <button
                className="pe-btn pe-btn--danger"
                type="button"
                disabled={save.isPending}
                onClick={() => save.mutate()}
              >
                Resign
              </button>
            </div>
          </div>
        </div>
      )}
    </div>
  );
}

function MyEvent({ mine }: { mine: MyRegistration }) {
  const { session } = useSession();
  const refresh = useRefresh();
  const [cancelling, setCancelling] = useState(false);
  const e = mine.event;
  const leave = useMutation({
    mutationFn: (station: string) =>
      removeFromStation(
        session!.access_token,
        e.id,
        station,
        session!.account.id,
      ),
    onSuccess: refresh,
  });
  const n = mine.stations.length;
  const note =
    mine.status === "pending"
      ? "You choose stations after approval."
      : mine.status === "declined"
        ? "Your registration was declined."
        : `You are in ${n} ${n === 1 ? "station" : "stations"}.`;
  const when = [e.date && formatDate(e.date), e.location, note]
    .filter(Boolean)
    .join(" · ");
  return (
    <article className="pe-card pe-stack" aria-label={e.name}>
      <div className="pe-event-card__head">
        <h2 className="pe-card__title">
          <Link className="pe-link" to={`/events/${e.id}`}>
            {e.name}
          </Link>
        </h2>
        <span
          className={
            mine.status === "approved"
              ? "pe-badge pe-badge--positive"
              : "pe-badge pe-badge--neutral"
          }
        >
          {mine.status === "approved"
            ? "Approved"
            : mine.status === "pending"
              ? "Pending approval"
              : "Declined"}
        </span>
      </div>
      <p className="pe-dialog__body">{when}</p>
      {leave.isError && <Alert>{message(leave.error)}</Alert>}
      {n > 0 && (
        <div className="pe-list">
          {mine.stations.map((st) => (
            <div key={st.id} className="pe-list__item">
              <div className="pe-list__who">
                <Link
                  className="pe-link pe-list__name"
                  to={`/events/${e.id}/stations/${st.id}`}
                >
                  {st.name}
                </Link>
                {st.chair && (
                  <span className="pe-list__email">
                    Station Chair · resign on the station's page
                  </span>
                )}
              </div>
              {!st.chair && (
                <button
                  className="pe-btn pe-btn--secondary"
                  type="button"
                  disabled={leave.isPending}
                  onClick={() => leave.mutate(st.id)}
                >
                  Leave station
                </button>
              )}
            </div>
          ))}
        </div>
      )}
      {mine.board && <BoardSeat mine={mine} />}
      <div className="pe-actions">
        {mine.status === "approved" && (
          <Link className="pe-btn pe-btn--primary" to={`/events/${e.id}`}>
            Choose stations
          </Link>
        )}
        {mine.can_cancel && (
          <button
            className="pe-btn pe-btn--secondary"
            type="button"
            onClick={() => setCancelling(true)}
          >
            Cancel registration
          </button>
        )}
      </div>
      {cancelling && (
        <CancelDialog
          eventId={e.id}
          eventName={e.name}
          onClose={() => setCancelling(false)}
        />
      )}
    </article>
  );
}

/* The Event participants list: every participant may open it (owner's ruling
   of November 28, 2026). A registrant in no station is in the pool of
   unassigned participants (5H). */
export function ParticipantsPage() {
  const { address, session } = useSession();
  const { id = "" } = useParams();
  const list = useQuery({
    queryKey: ["participants", id],
    queryFn: () => getParticipants(session!.access_token, id),
    enabled: !!session,
    retry: false,
  });
  if (address?.kind !== "organization") return null;
  if (list.error instanceof ApiError && list.error.status === 404)
    return <NoAccess />;
  const data = list.data;
  const assigned = data?.participants.filter((p) => !p.unassigned) ?? [];
  const pool = data?.participants.filter((p) => p.unassigned) ?? [];
  const lines = (people: typeof assigned) => (
    <div className="pe-card">
      <div className="pe-list">
        {people.map((p) => (
          <div key={p.id} className="pe-list__item">
            <div className="pe-list__who">
              <Link
                className="pe-link pe-list__name"
                to={
                  p.id === session?.account.id ? "/profile" : `/people/${p.id}`
                }
              >
                {p.name}
              </Link>
              {p.roles.length > 0 && (
                <span className="pe-list__email">{p.roles.join(" · ")}</span>
              )}
              {p.stations.length > 0 && (
                <span className="pe-list__email">
                  Stations: {p.stations.join(", ")}
                </span>
              )}
            </div>
          </div>
        ))}
      </div>
    </div>
  );
  return (
    <SignedInShell full>
      {list.isError && (
        <Alert>
          The participants did not load. Reload the page to try again.
        </Alert>
      )}
      {data && (
        <>
          <div>
            <Link className="pe-link" to={`/events/${id}`}>
              Back to {data.event.name}
            </Link>
          </div>
          <div className="pe-stack pe-stack--tight">
            <span className="pe-eyebrow">Event · {data.event.name}</span>
            <h1 className="pe-page-title">Event participants</h1>
            <p className="pe-text">
              {data.participants.length}{" "}
              {data.participants.length === 1 ? "participant" : "participants"}
            </p>
          </div>
          {assigned.length > 0 && lines(assigned)}
          {pool.length > 0 && (
            <section className="pe-stack">
              <h2 className="pe-section-title">Unassigned participants</h2>
              {lines(pool)}
            </section>
          )}
        </>
      )}
    </SignedInShell>
  );
}
