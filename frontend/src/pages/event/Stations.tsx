import { useEffect, useId, useState, type FormEvent } from "react";
import { Link, useNavigate, useParams } from "react-router-dom";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  ApiError,
  addToStation,
  vacateStationChair,
  getSuccession,
  successionAction,
  type Succession,
  type SuccessionAction,
  resignStationChair,
  type StationReplaceWhy,
  getStationApproval,
  requestToJoin,
  withdrawRequest,
  type StationRequest,
  appointStationChair,
  createStation,
  deleteStation,
  getBoard,
  getStation,
  removeFromStation,
  updateStation,
  type Station,
  type StationDetail,
  type StationMember,
} from "@/api/client";
import { useSession } from "@/session";
import SignedInShell from "@/pages/SignedInShell";
import { Alert, Field } from "@/pages/account/parts";
import NoAccess from "@/pages/organization/NoAccess";
import { formatDate } from "@/pages/organization/OrgHome";

/* Stations and their spots (16B.2 feature 7): the station cards on the Event
   page (screens 1 and 3), the Station page (4), Create and Edit station (S3),
   the Station roster (S5), Assign member (D3) and Remove from station (D4).
   The event board creates stations, sets spots and appoints Station Chairs;
   the Station Chair and the event board assign and remove (7B.6). Join with
   approval and waiting lists come in a later release (features 11 and 13). */

export const FLAG = (
  <svg
    className="pe-icon"
    viewBox="0 0 24 24"
    fill="none"
    stroke="currentColor"
    strokeWidth="2"
    strokeLinecap="round"
    strokeLinejoin="round"
    aria-hidden="true"
  >
    <path d="M5 21V4h11l-1.5 4L16 12H5" />
  </svg>
);

const CHECK = (
  <svg
    className="pe-icon"
    viewBox="0 0 24 24"
    fill="none"
    stroke="currentColor"
    strokeWidth="2"
    strokeLinecap="round"
    strokeLinejoin="round"
    aria-hidden="true"
  >
    <circle cx="12" cy="12" r="9" />
    <path d="m8 12 3 3 5-6" />
  </svg>
);

const BAN = (
  <svg
    className="pe-icon"
    viewBox="0 0 24 24"
    fill="none"
    stroke="currentColor"
    strokeWidth="2"
    strokeLinecap="round"
    strokeLinejoin="round"
    aria-hidden="true"
  >
    <circle cx="12" cy="12" r="9" />
    <path d="m6 6 12 12" />
  </svg>
);

export function StationBadge({ station }: { station: Station }) {
  if (station.you_are_in)
    return (
      <span className="pe-badge pe-badge--positive">
        {CHECK}
        You are in
      </span>
    );
  if (station.status === "open")
    return (
      <span className="pe-badge pe-badge--positive">
        {CHECK}
        Open
      </span>
    );
  return (
    <span className="pe-badge pe-badge--neutral">
      {BAN}
      {station.status === "full" ? "Full" : "Closed"}
    </span>
  );
}

export function Spots({ station }: { station: Station }) {
  const ratio = Math.min(
    100,
    Math.round((station.taken / station.capacity) * 100),
  );
  return (
    <div className="pe-meter">
      <div className="pe-meter__track" aria-hidden="true">
        <div className="pe-meter__fill" style={{ width: `${ratio}%` }} />
      </div>
      <div className="pe-meter__row">
        <span>
          {station.taken} of {station.capacity} spots taken
        </span>
        <span className="pe-meter__note">Includes the chair</span>
      </div>
    </div>
  );
}

function chairLine(station: Station) {
  return station.chair_name
    ? `${station.chair_name}, Station Chair`
    : "No Station Chair";
}

/* A station's card on the Event page (screens 1 and 3). */
export function StationCard({
  eventId,
  station,
}: {
  eventId: string;
  station: Station;
}) {
  return (
    <article className="pe-card pe-stack pe-stack--tight">
      <div className="pe-event-card__head">
        <h3 className="pe-card__title">{station.name}</h3>
        <StationBadge station={station} />
      </div>
      <p className="pe-dialog__body">{chairLine(station)}</p>
      {station.status === "closed" ? (
        <p className="pe-dialog__body">
          {station.name} opens once it has a Station Chair.
        </p>
      ) : (
        <Spots station={station} />
      )}
      <div className="pe-actions">
        <Link
          className="pe-btn pe-btn--secondary"
          to={`/events/${eventId}/stations/${station.id}`}
        >
          View station
        </Link>
      </div>
    </article>
  );
}

function message(err: unknown) {
  if (err instanceof ApiError) return err.fields[0]?.message ?? err.message;
  return "Something went wrong on our side. Try again.";
}

function useStation() {
  const { session } = useSession();
  const { id = "", station = "" } = useParams();
  const query = useQuery({
    queryKey: ["station", id, station],
    queryFn: () => getStation(session!.access_token, id, station),
    enabled: !!session,
    retry: false,
  });
  return { id, station, query };
}

function useStore(eventId: string, stationId: string) {
  const queryClient = useQueryClient();
  return (d: StationDetail) => {
    queryClient.setQueryData(["station", eventId, stationId], d);
    void queryClient.invalidateQueries({ queryKey: ["stations", eventId] });
    void queryClient.invalidateQueries({ queryKey: ["events"] });
  };
}

function BackToEvent({ eventId, name }: { eventId: string; name: string }) {
  return (
    <div>
      <Link className="pe-link" to={`/events/${eventId}`}>
        Back to {name}
      </Link>
    </div>
  );
}

/* Screen 4, Station. Every member may read it; Join station shows to a
   participant of the event while the station has an open spot (5B.8). */
export function StationPage() {
  const { address } = useSession();
  const { query } = useStation();
  if (address?.kind !== "organization") return null;
  if (query.error instanceof ApiError && query.error.status === 404)
    return <NoAccess />;
  return (
    <SignedInShell full>
      {query.isError && (
        <Alert>The station did not load. Reload the page to try again.</Alert>
      )}
      {query.data && <StationView detail={query.data} />}
    </SignedInShell>
  );
}

function StationView({ detail }: { detail: StationDetail }) {
  const { session } = useSession();
  const { event: e, station: st } = detail;
  const store = useStore(e.id, st.id);
  const join = useMutation({
    mutationFn: () => addToStation(session!.access_token, e.id, st.id),
    onSuccess: store,
  });
  const leave = useMutation({
    mutationFn: () =>
      removeFromStation(
        session!.access_token,
        e.id,
        st.id,
        session!.account.id,
      ),
    onSuccess: store,
  });
  const when = [e.date && formatDate(e.date), e.location]
    .filter(Boolean)
    .join(" · ");
  return (
    <>
      <BackToEvent eventId={e.id} name={e.name} />
      <div className="pe-stack pe-stack--tight">
        <span className="pe-eyebrow">
          {FLAG}
          Station · {e.name}
        </span>
        <div className="pe-event-card__head pe-event-page__head">
          <h1 className="pe-page-title">{st.name}</h1>
          <StationBadge station={st} />
          {st.join_mode === "with_approval" && !st.you_are_in && (
            <span className="pe-badge pe-badge--neutral">
              Requires approval
            </span>
          )}
        </div>
        <p className="pe-lead">{chairLine(st)}</p>
        {when && <p className="pe-text">{when}</p>}
        {(detail.can_assign || detail.can_decide) && (
          <nav className="pe-links" aria-label={st.name}>
            {detail.can_assign && (
              <Link
                className="pe-link"
                to={`/events/${e.id}/stations/${st.id}/roster`}
              >
                Station roster
              </Link>
            )}
            {detail.can_decide && (
              <Link
                className="pe-link"
                to={`/events/${e.id}/stations/${st.id}/requests`}
              >
                Requests to join ({detail.waiting} waiting)
              </Link>
            )}
          </nav>
        )}
      </div>
      <div className="pe-board-grid pe-event-page__grid">
        <section className="pe-stack">
          <h2 className="pe-section-title">About this station</h2>
          <p className="pe-text">{st.description ?? "No description yet."}</p>
        </section>
        <section className="pe-card pe-stack" aria-labelledby="spots-heading">
          <h2 className="pe-card__title" id="spots-heading">
            Spots
          </h2>
          <Spots station={st} />
          {(join.isError || leave.isError) && (
            <Alert>{message(join.error ?? leave.error)}</Alert>
          )}
          {st.status === "closed" && (
            <p className="pe-dialog__body">
              {st.name} is closed until it has a Station Chair, and cannot be
              joined directly.
            </p>
          )}
          {st.you_are_in && (
            <p className="pe-dialog__body">You are in this station.</p>
          )}
          {!detail.participant && st.status !== "closed" && (
            <p className="pe-dialog__body">
              Participants of {e.name} sign up for its stations.
            </p>
          )}
          {detail.can_join && (
            <button
              className="pe-btn pe-btn--primary"
              type="button"
              disabled={join.isPending}
              onClick={() => join.mutate()}
            >
              Join station
            </button>
          )}
          {st.join_mode === "with_approval" &&
            detail.participant &&
            !st.you_are_in && <RequestPanel detail={detail} onChange={store} />}
          {detail.can_resign && <ResignStationChair detail={detail} />}
          {detail.can_leave && (
            <button
              className="pe-btn pe-btn--secondary"
              type="button"
              disabled={leave.isPending}
              onClick={() => leave.mutate()}
            >
              Leave station
            </button>
          )}
        </section>
      </div>
      {!st.chair_id && detail.members.length > 0 && (
        <ChairSuccession detail={detail} />
      )}
    </>
  );
}

const longDate = (iso: string) =>
  new Date(iso).toLocaleDateString("en-US", {
    month: "long",
    day: "numeric",
    year: "numeric",
  });
const longTime = (iso: string) =>
  new Date(iso).toLocaleString("en-US", {
    month: "long",
    day: "numeric",
    year: "numeric",
    hour: "numeric",
    minute: "2-digit",
  });

/* Screens 7 and 8: Request to join a station that asks for approval, the
   request while it waits, and the request once decided, lapsed or
   withdrawn. A waiting request holds no spot (5B.6). */
function RequestPanel({
  detail,
  onChange,
}: {
  detail: StationDetail;
  onChange: (d: StationDetail) => void;
}) {
  const { session } = useSession();
  const { event: e, station: st } = detail;
  const send = useMutation({
    mutationFn: () => requestToJoin(session!.access_token, e.id, st.id),
    onSuccess: onChange,
  });
  const withdraw = useMutation({
    mutationFn: () => withdrawRequest(session!.access_token, e.id, st.id),
    onSuccess: onChange,
  });
  const r: StationRequest | null = detail.my_request;
  const chair = st.chair_name ?? "The Station Chair";
  const again = detail.can_request && (
    <button
      className="pe-btn pe-btn--primary"
      type="button"
      disabled={send.isPending}
      onClick={() => send.mutate()}
    >
      {r ? "Ask again" : "Request to join"}
    </button>
  );
  return (
    <div className="pe-stack">
      {(send.isError || withdraw.isError) && (
        <Alert>{message(send.error ?? withdraw.error)}</Alert>
      )}
      {!r && (
        <>
          {st.status === "open" && (
            <p className="pe-dialog__body">
              {chair}, Station Chair, decides your request.
            </p>
          )}
          {again}
        </>
      )}
      {r?.status === "pending" && (
        <>
          <h3 className="pe-card__title">Your request</h3>
          <div>
            <span className="pe-badge pe-badge--neutral">Pending approval</span>
          </div>
          <p className="pe-dialog__body">
            You asked to join {st.name} on {longDate(r.sent_at)}. {chair},
            Station Chair, decides. You get the answer by email. With no answer
            by {longTime(r.expires_at)}, your request lapses.
          </p>
          <div>
            <button
              className="pe-btn pe-btn--secondary"
              type="button"
              disabled={withdraw.isPending}
              onClick={() => withdraw.mutate()}
            >
              Withdraw request
            </button>
          </div>
        </>
      )}
      {r && r.status !== "pending" && r.status !== "approved" && (
        <>
          <h3 className="pe-card__title">Your request</h3>
          <div>
            <span className="pe-badge pe-badge--neutral">
              {r.status === "declined"
                ? "Declined"
                : r.status === "lapsed"
                  ? "Lapsed"
                  : "Withdrawn"}
            </span>
          </div>
          {r.status === "declined" && (
            <>
              <p className="pe-dialog__body">
                {r.decided_by}, Station Chair, declined your request on{" "}
                {longDate(r.decided_at!)}.
              </p>
              <div className="pe-readonly">
                <span className="pe-field__label">Reason</span>
                <span className="pe-readonly__value">
                  {r.reason ?? "Request was declined."}
                </span>
              </div>
            </>
          )}
          {r.status === "lapsed" && (
            <p className="pe-dialog__body">
              No answer came by {longTime(r.expires_at)}, so your request
              lapsed.
            </p>
          )}
          {r.status === "withdrawn" && (
            <p className="pe-dialog__body">You withdrew your request.</p>
          )}
          <div className="pe-actions">{again}</div>
        </>
      )}
    </div>
  );
}

/* S5, Station roster: the people in the station, for its Station Chair and
   the event board. Change capacity, Edit station and appointing the chair
   show to the event board. */
export function StationRosterPage() {
  const { address } = useSession();
  const { query } = useStation();
  if (address?.kind !== "organization") return null;
  if (query.error instanceof ApiError && query.error.status === 404)
    return <NoAccess />;
  if (query.data && !query.data.can_assign) return <NoAccess />;
  return (
    <SignedInShell full>
      {query.isError && (
        <Alert>The station did not load. Reload the page to try again.</Alert>
      )}
      {query.data && <RosterView detail={query.data} />}
    </SignedInShell>
  );
}

function RosterView({ detail }: { detail: StationDetail }) {
  const { session } = useSession();
  const { event: e, station: st } = detail;
  const [assigning, setAssigning] = useState(false);
  const [removing, setRemoving] = useState<StationMember | null>(null);
  const [replacing, setReplacing] = useState(false);
  const [chair, setChair] = useState("");
  const store = useStore(e.id, st.id);
  const appoint = useMutation({
    mutationFn: () =>
      appointStationChair(session!.access_token, e.id, st.id, chair),
    onSuccess: store,
  });
  const chairId = useId();
  return (
    <>
      <div>
        <Link className="pe-link" to={`/events/${e.id}/stations/${st.id}`}>
          Back to {st.name}
        </Link>
      </div>
      <div className="pe-stack pe-stack--tight">
        <span className="pe-eyebrow">
          {FLAG}
          Station · {e.name}
        </span>
        <div className="pe-event-card__head pe-event-page__head">
          <h1 className="pe-page-title">{st.name} roster</h1>
          <StationBadge station={{ ...st, you_are_in: false }} />
        </div>
      </div>
      <div className="pe-board-grid">
        <section className="pe-card pe-stack" aria-labelledby="people-heading">
          <div className="pe-title-line">
            <h2 className="pe-card__title" id="people-heading">
              People in this station
            </h2>
            <button
              className="pe-btn pe-btn--primary"
              type="button"
              onClick={() => setAssigning(true)}
            >
              Assign member
            </button>
          </div>
          {detail.members.length === 0 ? (
            <p className="pe-dialog__body">No one is in {st.name} yet.</p>
          ) : (
            <div className="pe-list">
              {detail.members.map((m) => (
                <div key={m.id} className="pe-list__item">
                  <div className="pe-list__who">
                    <span className="pe-list__name">{m.name}</span>
                    <span className="pe-list__email">
                      {m.chair
                        ? "Station Chair"
                        : `Joined ${new Date(m.joined_at).toLocaleDateString("en-US", { month: "long", day: "numeric", year: "numeric" })}`}
                    </span>
                  </div>
                  {!m.chair && (
                    <button
                      className="pe-btn pe-btn--danger"
                      type="button"
                      onClick={() => setRemoving(m)}
                    >
                      Remove from station
                    </button>
                  )}
                </div>
              ))}
            </div>
          )}
          {detail.can_replace && (
            <div className="pe-actions">
              <button
                className="pe-btn pe-btn--secondary"
                type="button"
                onClick={() => setReplacing(true)}
              >
                Replace chair
              </button>
            </div>
          )}
          {detail.can_manage && !st.chair_id && (
            <div className="pe-stack pe-stack--tight">
              <h3 className="pe-card__title">Appoint the Station Chair</h3>
              {appoint.isError && <Alert>{message(appoint.error)}</Alert>}
              {detail.members.length > 0 ? (
                <p className="pe-dialog__body">
                  People are in this station, so the seat is offered to them
                  first, or they elect a chair. See below.
                </p>
              ) : (
                <div className="pe-field">
                  <label className="pe-field__label" htmlFor={chairId}>
                    Station Chair
                  </label>
                  <select
                    className="pe-input"
                    id={chairId}
                    value={chair}
                    onChange={(ev) => setChair(ev.target.value)}
                  >
                    <option value="">Choose a member</option>
                    {(detail.chair_candidates ?? []).map((c) => (
                      <option key={c.id} value={c.id}>
                        {c.name}
                      </option>
                    ))}
                  </select>
                  <span className="pe-field__hint">
                    Until the station has a chair it is closed, marked "No
                    Station Chair". The chair takes 1 spot in this station, or
                    keeps the spot they hold.
                  </span>
                </div>
              )}
              {detail.members.length === 0 && (
                <div className="pe-actions">
                  <button
                    className="pe-btn pe-btn--secondary"
                    type="button"
                    disabled={!chair || appoint.isPending}
                    onClick={() => appoint.mutate()}
                  >
                    Appoint Station Chair
                  </button>
                </div>
              )}
            </div>
          )}
        </section>
        <section
          className="pe-card pe-stack"
          aria-labelledby="roster-spots-heading"
        >
          <h2 className="pe-card__title" id="roster-spots-heading">
            Spots
          </h2>
          <Spots station={st} />
          {detail.can_manage && (
            <div className="pe-actions">
              <Link
                className="pe-btn pe-btn--secondary"
                to={`/events/${e.id}/stations/${st.id}/edit`}
              >
                Change capacity
              </Link>
            </div>
          )}
          <p className="pe-dialog__body">
            The event board sets a station's capacity. A capacity below the
            number of people in the station is refused, with a message naming
            how many must leave first.
          </p>
          <p className="pe-dialog__body">
            {st.join_mode === "with_approval"
              ? "People join this station with the Station Chair's approval."
              : "People join this station at once."}
          </p>
        </section>
      </div>
      {assigning && (
        <AssignDialog detail={detail} onClose={() => setAssigning(false)} />
      )}
      {!st.chair_id && detail.members.length > 0 && (
        <ChairSuccession detail={detail} />
      )}
      {replacing && (
        <ReplaceChairDialog
          detail={detail}
          onClose={() => setReplacing(false)}
        />
      )}
      {removing && (
        <RemoveDialog
          detail={detail}
          member={removing}
          onClose={() => setRemoving(null)}
        />
      )}
    </>
  );
}

function useEscape(onClose: () => void) {
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => e.key === "Escape" && onClose();
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [onClose]);
}

/* D3, Assign member. The list holds the event's participants who are not in
   the station. */
function AssignDialog({
  detail,
  onClose,
}: {
  detail: StationDetail;
  onClose: () => void;
}) {
  const { session } = useSession();
  const { event: e, station: st } = detail;
  const store = useStore(e.id, st.id);
  const [person, setPerson] = useState("");
  const personId = useId();
  const save = useMutation({
    mutationFn: () => addToStation(session!.access_token, e.id, st.id, person),
    onSuccess: (d) => {
      store(d);
      onClose();
    },
  });
  useEscape(onClose);
  const full = st.taken >= st.capacity;
  const last = st.taken + 1 === st.capacity;
  return (
    <div
      className="pe-scrim pe-overlay"
      onClick={(ev) => ev.target === ev.currentTarget && onClose()}
    >
      <div
        className="pe-dialog"
        role="dialog"
        aria-modal="true"
        aria-labelledby="assign-title"
      >
        <h1 className="pe-dialog__title" id="assign-title">
          Assign member to {st.name}
        </h1>
        <p className="pe-dialog__body">
          {st.taken} of {st.capacity} spots taken, including the chair.
          {full
            ? " Every spot is taken."
            : last
              ? " This assignment fills the station."
              : ""}
        </p>
        {save.isError && <Alert>{message(save.error)}</Alert>}
        <div className="pe-field">
          <label className="pe-field__label" htmlFor={personId}>
            Member
          </label>
          <select
            className="pe-input"
            id={personId}
            value={person}
            onChange={(ev) => setPerson(ev.target.value)}
          >
            <option value="">Choose a member</option>
            {(detail.assign_candidates ?? []).map((c) => (
              <option key={c.id} value={c.id}>
                {c.name}
              </option>
            ))}
          </select>
          <span className="pe-field__hint">
            The list holds the participants of {e.name} who are not in this
            station.
          </span>
        </div>
        <div className="pe-dialog__actions">
          <button
            className="pe-btn pe-btn--secondary"
            type="button"
            onClick={onClose}
          >
            Cancel
          </button>
          <button
            className="pe-btn pe-btn--primary"
            type="button"
            disabled={!person || save.isPending}
            onClick={() => save.mutate()}
          >
            Assign member
          </button>
        </div>
      </div>
    </div>
  );
}

/* D4, Remove from station. Focus starts on Cancel. */
function RemoveDialog({
  detail,
  member,
  onClose,
}: {
  detail: StationDetail;
  member: StationMember;
  onClose: () => void;
}) {
  const { session } = useSession();
  const { event: e, station: st } = detail;
  const store = useStore(e.id, st.id);
  const save = useMutation({
    mutationFn: () =>
      removeFromStation(session!.access_token, e.id, st.id, member.id),
    onSuccess: (d) => {
      store(d);
      onClose();
    },
  });
  useEscape(onClose);
  return (
    <div
      className="pe-scrim pe-overlay"
      onClick={(ev) => ev.target === ev.currentTarget && onClose()}
    >
      <div
        className="pe-dialog"
        role="alertdialog"
        aria-modal="true"
        aria-labelledby="remove-title"
      >
        <h1 className="pe-dialog__title" id="remove-title">
          Remove {member.name} from {st.name}?
        </h1>
        <p className="pe-dialog__body">
          This opens 1 spot in the station. {member.name} stays a participant of{" "}
          {e.name} and gets an email about the change.
        </p>
        {save.isError && <Alert>{message(save.error)}</Alert>}
        <div className="pe-dialog__actions">
          <button
            className="pe-btn pe-btn--secondary"
            type="button"
            autoFocus
            onClick={onClose}
          >
            Cancel
          </button>
          <button
            className="pe-btn pe-btn--danger"
            type="button"
            disabled={save.isPending}
            onClick={() => save.mutate()}
          >
            Remove from station
          </button>
        </div>
      </div>
    </div>
  );
}

/* Resign as Station Chair (5D.3): the chair keeps the spot and stays a
   participant; the station closes until it has a chair (5B.1). */
function ResignStationChair({ detail }: { detail: StationDetail }) {
  const { session } = useSession();
  const { event: e, station: st } = detail;
  const store = useStore(e.id, st.id);
  const [asking, setAsking] = useState(false);
  const save = useMutation({
    mutationFn: () => resignStationChair(session!.access_token, e.id, st.id),
    onSuccess: (d) => {
      store(d);
      setAsking(false);
    },
  });
  useEscape(() => setAsking(false));
  return (
    <>
      <button
        className="pe-btn pe-btn--secondary"
        type="button"
        onClick={() => setAsking(true)}
      >
        Resign as Station Chair
      </button>
      {asking && (
        <div
          className="pe-scrim pe-overlay"
          onClick={(ev) => ev.target === ev.currentTarget && setAsking(false)}
        >
          <div
            className="pe-dialog"
            role="alertdialog"
            aria-modal="true"
            aria-labelledby="resign-title"
          >
            <h1 className="pe-dialog__title" id="resign-title">
              Resign as Station Chair of {st.name}?
            </h1>
            <p className="pe-dialog__body">
              You keep your spot in {st.name} and stay a participant of {e.name}
              . Until the event board appoints a new Station Chair, the station
              is closed, marked "No Station Chair".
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
    </>
  );
}

/* D2, Replace chair, for a Station Chair (5D.3): the event board records
   why the chair leaves; only the Event Chair terminates. The seat then
   opens, and is filled by offers or an election (December 3, 2026). */
function ReplaceChairDialog({
  detail,
  onClose,
}: {
  detail: StationDetail;
  onClose: () => void;
}) {
  const { session } = useSession();
  const { event: e, station: st } = detail;
  const store = useStore(e.id, st.id);
  const queryClient = useQueryClient();
  const [why, setWhy] = useState<StationReplaceWhy | "">("");
  const save = useMutation({
    mutationFn: () =>
      vacateStationChair(
        session!.access_token,
        e.id,
        st.id,
        why as StationReplaceWhy,
      ),
    onSuccess: (d) => {
      store(d);
      void queryClient.invalidateQueries({ queryKey: ["succession"] });
      onClose();
    },
  });
  useEscape(onClose);
  const reasons: { value: StationReplaceWhy; label: string }[] = [
    { value: "resigned", label: "The chair resigned" },
    ...(detail.can_terminate
      ? [
          {
            value: "termination" as const,
            label: "Termination, by the Event Chair",
          },
        ]
      : []),
    { value: "illness", label: "An illness leaves the chair unable to resign" },
    { value: "death", label: "The chair died" },
  ];
  const leaves = why === "illness" || why === "death";
  return (
    <div
      className="pe-scrim pe-overlay"
      onClick={(ev) => ev.target === ev.currentTarget && onClose()}
    >
      <div
        className="pe-dialog pe-stack"
        role="dialog"
        aria-modal="true"
        aria-labelledby="replace-title"
      >
        <h1 className="pe-dialog__title" id="replace-title">
          Replace the Station Chair of {st.name}
        </h1>
        <fieldset className="pe-field">
          <legend className="pe-field__label">
            Why is the chair replaced?
          </legend>
          {reasons.map((r) => (
            <label key={r.value} className="pe-choice">
              <input
                type="radio"
                name="why"
                checked={why === r.value}
                onChange={() => setWhy(r.value)}
              />
              {r.label}
            </label>
          ))}
        </fieldset>
        <p className="pe-dialog__body">
          {why &&
            (leaves
              ? `${st.chair_name} is no longer a participant of ${e.name} and leaves its stations. `
              : `${st.chair_name} keeps their spot in ${st.name} and stays a participant of ${e.name}. `)}
          The seat then opens. It is offered to the station's members one at a
          time, or they elect a chair among themselves.
        </p>
        {save.isError && <Alert>{message(save.error)}</Alert>}
        <div className="pe-dialog__actions">
          <button
            className="pe-btn pe-btn--secondary"
            type="button"
            onClick={onClose}
          >
            Cancel
          </button>
          <button
            className="pe-btn pe-btn--danger"
            type="button"
            disabled={!why || save.isPending}
            onClick={() => save.mutate()}
          >
            Replace chair
          </button>
        </div>
      </div>
    </div>
  );
}

/* The open Station Chair seat (5D.3, owner's rulings of December 3, 2026).
   The event board offers it to the station's members one at a time; once
   all have declined, to the event's other participants, who may also
   volunteer. The station's members may instead elect a chair, best with
   everyone present: the result recorded, or a vote here. */
function ChairSuccession({ detail }: { detail: StationDetail }) {
  const { session } = useSession();
  const { event: e, station: st } = detail;
  const queryClient = useQueryClient();
  const key = ["succession", e.id, st.id];
  const query = useQuery({
    queryKey: key,
    queryFn: () => getSuccession(session!.access_token, e.id, st.id),
    enabled: !!session && !st.chair_id,
    retry: false,
  });
  const act = useMutation({
    mutationFn: (v: { action: SuccessionAction; person?: string }) =>
      successionAction(session!.access_token, e.id, st.id, v.action, v.person),
    onSuccess: (out) => {
      if (out && "phase" in out) queryClient.setQueryData(key, out);
      else void queryClient.invalidateQueries({ queryKey: key });
      for (const k of ["station", "stations", "my-registrations"])
        void queryClient.invalidateQueries({ queryKey: [k] });
    },
  });
  const [offerTo, setOfferTo] = useState("");
  const [recorded, setRecorded] = useState("");
  const offerId = useId();
  const recordId = useId();
  const sc = query.data;
  if (!sc) return null;
  const run = (action: SuccessionAction, person?: string) =>
    act.mutate({ action, person });
  const busy = act.isPending;
  const memberStatus = (m: Succession["members"][number]) =>
    m.declined
      ? "Declined"
      : m.offered
        ? "Offered, waiting for an answer"
        : "Not yet offered";
  return (
    <section className="pe-card pe-stack" aria-labelledby="succession-heading">
      <h2 className="pe-card__title" id="succession-heading">
        The Station Chair seat is open
      </h2>
      {act.isError && <Alert>{message(act.error)}</Alert>}
      {sc.my_offer && (
        <div className="pe-stack pe-stack--tight">
          <p className="pe-dialog__body">
            You are offered the seat of Station Chair of {st.name}.
          </p>
          <div className="pe-actions">
            <button
              className="pe-btn pe-btn--primary"
              type="button"
              disabled={busy}
              onClick={() => run(["POST", "accept"])}
            >
              Accept
            </button>
            <button
              className="pe-btn pe-btn--secondary"
              type="button"
              disabled={busy}
              onClick={() => run(["POST", "decline"])}
            >
              Decline
            </button>
          </div>
        </div>
      )}
      {sc.officer && (
        <div className="pe-stack pe-stack--tight">
          <p className="pe-dialog__body">
            {sc.phase === "members"
              ? "Offer the seat to the station's members one at a time. The next member is offered it only after a refusal."
              : "Every station member declined. The seat is open to the event's other participants: offer it to one at a time, or appoint one who volunteered. The new chair takes a spot in the station."}
          </p>
          {sc.members.length > 0 && (
            <div className="pe-list">
              {sc.members.map((m) => (
                <div key={m.id} className="pe-list__item">
                  <span className="pe-list__name">{m.name}</span>
                  <span className="pe-list__email">{memberStatus(m)}</span>
                </div>
              ))}
            </div>
          )}
          {sc.pending && (
            <div className="pe-actions">
              <span className="pe-dialog__body">
                Offered to {sc.pending.name}. Waiting for an answer.
              </span>
              <button
                className="pe-btn pe-btn--secondary"
                type="button"
                disabled={busy}
                onClick={() => run(["DELETE", "offer"])}
              >
                Withdraw offer
              </button>
            </div>
          )}
          {!sc.pending && (sc.offer_to ?? []).length > 0 && (
            <div className="pe-field">
              <label className="pe-field__label" htmlFor={offerId}>
                Offer the seat to
              </label>
              <div className="pe-actions">
                <select
                  className="pe-input"
                  id={offerId}
                  value={offerTo}
                  onChange={(ev) => setOfferTo(ev.target.value)}
                >
                  <option value="">
                    {sc.phase === "members"
                      ? "Choose a station member"
                      : "Choose a participant"}
                  </option>
                  {(sc.offer_to ?? []).map((c) => (
                    <option key={c.id} value={c.id}>
                      {c.name}
                    </option>
                  ))}
                </select>
                <button
                  className="pe-btn pe-btn--secondary"
                  type="button"
                  disabled={!offerTo || busy}
                  onClick={() => {
                    run(["POST", "offer"], offerTo);
                    setOfferTo("");
                  }}
                >
                  Offer the seat
                </button>
              </div>
            </div>
          )}
          {sc.volunteers.length > 0 && (
            <div className="pe-stack pe-stack--tight">
              <h3 className="pe-card__title">Volunteers</h3>
              <div className="pe-list">
                {sc.volunteers.map((v) => (
                  <div key={v.id} className="pe-list__item">
                    <span className="pe-list__name">{v.name}</span>
                    <button
                      className="pe-btn pe-btn--secondary"
                      type="button"
                      disabled={busy}
                      onClick={() =>
                        run(["POST", "appoint-volunteer"], v.person_id)
                      }
                    >
                      Appoint {v.name}
                    </button>
                  </div>
                ))}
              </div>
            </div>
          )}
        </div>
      )}
      {sc.can_volunteer && (
        <div className="pe-actions">
          <span className="pe-dialog__body">
            Every station member declined the seat. Participants of {e.name} may
            volunteer.
          </span>
          <button
            className="pe-btn pe-btn--secondary"
            type="button"
            disabled={busy}
            onClick={() => run(["POST", "volunteer"])}
          >
            Volunteer to chair
          </button>
        </div>
      )}
      {sc.volunteered && (
        <div className="pe-actions">
          <span className="pe-dialog__body">
            You volunteered to chair {st.name}.
          </span>
          <button
            className="pe-btn pe-btn--secondary"
            type="button"
            disabled={busy}
            onClick={() => run(["DELETE", "volunteer"])}
          >
            Withdraw
          </button>
        </div>
      )}
      {sc.can_record && (
        <div className="pe-stack pe-stack--tight">
          <h3 className="pe-card__title">Election by the station's members</h3>
          <p className="pe-dialog__body">
            The station's members may elect a chair among themselves, best with
            everyone present. Record the result of an election held in person,
            or hold the vote here.
          </p>
          <div className="pe-field">
            <label className="pe-field__label" htmlFor={recordId}>
              Elected chair
            </label>
            <div className="pe-actions">
              <select
                className="pe-input"
                id={recordId}
                value={recorded}
                onChange={(ev) => setRecorded(ev.target.value)}
              >
                <option value="">Choose a station member</option>
                {sc.members.map((m) => (
                  <option key={m.id} value={m.id}>
                    {m.name}
                  </option>
                ))}
              </select>
              <button
                className="pe-btn pe-btn--secondary"
                type="button"
                disabled={!recorded || busy}
                onClick={() => run(["POST", "record-election"], recorded)}
              >
                Record the election
              </button>
            </div>
          </div>
          {sc.can_start_vote && (
            <div>
              <button
                className="pe-btn pe-btn--secondary"
                type="button"
                disabled={busy}
                onClick={() => run(["POST", "vote"])}
              >
                Start a vote
              </button>
            </div>
          )}
          {sc.election && (
            <div className="pe-stack pe-stack--tight">
              <p className="pe-dialog__body">
                Vote started by {sc.election.started_by}. {sc.election.voted} of{" "}
                {sc.members.length}{" "}
                {sc.members.length === 1 ? "member has" : "members have"} voted.
                The most votes wins; a tie elects no one.
              </p>
              <div className="pe-list">
                {sc.election.tally.map((t) => (
                  <div key={t.id} className="pe-list__item">
                    <div className="pe-list__who">
                      <span className="pe-list__name">{t.name}</span>
                      <span className="pe-list__email">
                        {t.votes} {t.votes === 1 ? "vote" : "votes"}
                        {sc.election!.my_vote === t.id ? " · your vote" : ""}
                      </span>
                    </div>
                    {sc.can_vote && sc.election!.my_vote !== t.id && (
                      <button
                        className="pe-btn pe-btn--secondary"
                        type="button"
                        disabled={busy}
                        onClick={() => run(["PUT", "vote"], t.id)}
                      >
                        Vote for {t.name}
                      </button>
                    )}
                  </div>
                ))}
              </div>
              {sc.election.can_close && (
                <div>
                  <button
                    className="pe-btn pe-btn--secondary"
                    type="button"
                    disabled={busy}
                    onClick={() => run(["POST", "vote/close"])}
                  >
                    Close the vote
                  </button>
                </div>
              )}
            </div>
          )}
        </div>
      )}
    </section>
  );
}

/* S3, Create station, and Edit station (the same form, filled in), for the
   event board. */
export function CreateStationPage() {
  const { address, session } = useSession();
  const { id = "" } = useParams();
  const board = useQuery({
    queryKey: ["board", id],
    queryFn: () => getBoard(session!.access_token, id),
    enabled: !!session,
    retry: false,
  });
  if (address?.kind !== "organization") return null;
  if (board.error instanceof ApiError && board.error.status === 404)
    return <NoAccess />;
  if (!board.data) return null;
  const onBoard = board.data.seats.some((s) => s.id === session?.account.id);
  if (!onBoard) return <NoAccess />;
  const candidates = [
    ...board.data.candidates,
    ...board.data.seats.map((s) => ({ id: s.id, name: s.name })),
  ].sort((a, b) => a.name.toLowerCase().localeCompare(b.name.toLowerCase()));
  return (
    <StationForm
      eventId={id}
      eventName={board.data.event.name}
      candidates={candidates}
    />
  );
}

export function EditStationPage() {
  const { address } = useSession();
  const { query } = useStation();
  if (address?.kind !== "organization") return null;
  if (query.error instanceof ApiError && query.error.status === 404)
    return <NoAccess />;
  if (!query.data) return null;
  if (!query.data.can_manage) return <NoAccess />;
  return (
    <StationForm
      eventId={query.data.event.id}
      eventName={query.data.event.name}
      existing={query.data.station}
    />
  );
}

function StationForm({
  eventId,
  eventName,
  existing,
  candidates = [],
}: {
  eventId: string;
  eventName: string;
  existing?: Station;
  candidates?: { id: string; name: string }[];
}) {
  const { session } = useSession();
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const [name, setName] = useState(existing?.name ?? "");
  const [description, setDescription] = useState(existing?.description ?? "");
  const [capacity, setCapacity] = useState(
    existing ? String(existing.capacity) : "",
  );
  const [chair, setChair] = useState("");
  const approvalDefault = useQuery({
    queryKey: ["station-approval", eventId],
    queryFn: () => getStationApproval(session!.access_token, eventId),
    enabled: !!session && !existing,
  });
  const [joinMode, setJoinMode] = useState<"at_once" | "with_approval" | null>(
    existing?.join_mode ?? null,
  );
  // A new station starts out matching the event-level checkbox (5B.7).
  const mode =
    joinMode ?? (approvalDefault.data?.approval ? "with_approval" : "at_once");
  const [fields, setFields] = useState<Record<string, string>>({});
  const [error, setError] = useState<string>();
  const [busy, setBusy] = useState(false);
  const [confirming, setConfirming] = useState(false);
  const descriptionId = useId();
  const capacityId = useId();
  const chairId = useId();

  async function remove() {
    if (!session || !existing) return;
    setBusy(true);
    try {
      await deleteStation(session.access_token, eventId, existing.id);
      await queryClient.invalidateQueries({ queryKey: ["stations", eventId] });
      await queryClient.invalidateQueries({ queryKey: ["events"] });
      queryClient.removeQueries({
        queryKey: ["station", eventId, existing.id],
      });
      navigate(`/events/${eventId}`);
    } catch (err) {
      setError(
        err instanceof ApiError
          ? err.message
          : "Something went wrong on our side. Try again.",
      );
      setBusy(false);
    }
  }
  const back = existing
    ? `/events/${eventId}/stations/${existing.id}`
    : `/events/${eventId}`;

  async function submit(ev: FormEvent) {
    ev.preventDefault();
    if (!session) return;
    setBusy(true);
    try {
      const body = {
        name,
        description,
        capacity,
        chair,
        approval: mode === "with_approval",
      };
      if (existing)
        await updateStation(session.access_token, eventId, existing.id, body);
      else await createStation(session.access_token, eventId, body);
      await queryClient.invalidateQueries({ queryKey: ["stations", eventId] });
      await queryClient.invalidateQueries({ queryKey: ["station", eventId] });
      await queryClient.invalidateQueries({ queryKey: ["events"] });
      navigate(back);
    } catch (err) {
      if (err instanceof ApiError && err.fields.length > 0) {
        setFields(
          Object.fromEntries(err.fields.map((f) => [f.field, f.message])),
        );
        setError(undefined);
      } else {
        setFields({});
        setError(
          err instanceof ApiError
            ? err.message
            : "Something went wrong on our side. Try again.",
        );
      }
      setBusy(false);
    }
  }

  return (
    <SignedInShell>
      <div>
        <Link className="pe-link" to={back}>
          Back to {existing ? existing.name : eventName}
        </Link>
      </div>
      <div className="pe-stack pe-stack--tight">
        <span className="pe-eyebrow">
          {FLAG}
          Station · {eventName}
        </span>
        <h1 className="pe-page-title">
          {existing ? "Edit station" : "Create station"}
        </h1>
      </div>
      <form className="pe-stack" onSubmit={submit} noValidate>
        {error && <Alert>{error}</Alert>}
        <section className="pe-card pe-stack">
          <Field
            label="Station name"
            hint="For example, Face Painting."
            value={name}
            onChange={setName}
            error={fields.name}
          />
          <div className="pe-field">
            <label className="pe-field__label" htmlFor={descriptionId}>
              Description
            </label>
            <textarea
              className="pe-input pe-textarea"
              id={descriptionId}
              rows={5}
              value={description}
              onChange={(ev) => setDescription(ev.target.value)}
            />
          </div>
          <div
            className={
              fields.capacity
                ? "pe-field pe-field--error pe-field--short"
                : "pe-field pe-field--short"
            }
          >
            <label className="pe-field__label" htmlFor={capacityId}>
              Capacity
            </label>
            <input
              className="pe-input"
              id={capacityId}
              inputMode="numeric"
              value={capacity}
              aria-invalid={fields.capacity ? true : undefined}
              onChange={(ev) => setCapacity(ev.target.value)}
            />
            {fields.capacity && (
              <span className="pe-field__error">{fields.capacity}</span>
            )}
            <span className="pe-field__hint">
              Enter 1 or more. Capacity includes the chair. The event board sets
              this number.
            </span>
          </div>
          <fieldset className="pe-choices">
            <legend className="pe-field__label">
              How people join this station
            </legend>
            <label className="pe-choice">
              <input
                type="radio"
                name="join_mode"
                checked={mode === "at_once"}
                onChange={() => setJoinMode("at_once")}
              />
              Join at once. A person who asks takes an open spot immediately.
            </label>
            <label className="pe-choice">
              <input
                type="radio"
                name="join_mode"
                checked={mode === "with_approval"}
                onChange={() => setJoinMode("with_approval")}
              />
              Join with approval. The Station Chair approves or declines each
              request.
            </label>
            <span className="pe-field__hint">
              The event board sets this for each station. A new station starts
              out matching the event's approval setting.
            </span>
          </fieldset>
          {!existing && (
            <div
              className={fields.chair ? "pe-field pe-field--error" : "pe-field"}
            >
              <label className="pe-field__label" htmlFor={chairId}>
                Station chair
              </label>
              <select
                className="pe-input"
                id={chairId}
                value={chair}
                onChange={(ev) => setChair(ev.target.value)}
              >
                <option value="">Choose a member</option>
                {candidates.map((c) => (
                  <option key={c.id} value={c.id}>
                    {c.name}
                  </option>
                ))}
              </select>
              {fields.chair && (
                <span className="pe-field__error">{fields.chair}</span>
              )}
              <span className="pe-field__hint">
                The event board appoints the chair here, or leaves this as it
                is. Until the station has a chair it is closed, marked "No
                Station Chair", and cannot be joined directly. The chair takes 1
                spot in this station.
              </span>
            </div>
          )}
        </section>
        <div className="pe-actions">
          <button
            className="pe-btn pe-btn--primary"
            type="submit"
            disabled={busy}
          >
            {existing ? "Save station" : "Create station"}
          </button>
          <Link className="pe-btn pe-btn--secondary" to={back}>
            Cancel
          </Link>
          {existing && !confirming && (
            <button
              className="pe-btn pe-btn--danger"
              type="button"
              onClick={() => setConfirming(true)}
            >
              Delete station
            </button>
          )}
        </div>
        {existing && confirming && (
          <section
            className="pe-card pe-stack"
            role="alertdialog"
            aria-labelledby="delete-station-heading"
          >
            <h2 className="pe-card__title" id="delete-station-heading">
              Delete {existing.name}?
            </h2>
            <p className="pe-dialog__body">
              This deletes the station.{" "}
              {existing.taken === 0
                ? "No one is in it."
                : existing.taken === 1
                  ? "The person in it leaves it."
                  : `The ${existing.taken} people in it leave it.`}{" "}
              It cannot be undone.
            </p>
            <div className="pe-actions">
              <button
                className="pe-btn pe-btn--secondary"
                type="button"
                autoFocus
                onClick={() => setConfirming(false)}
              >
                Cancel
              </button>
              <button
                className="pe-btn pe-btn--danger"
                type="button"
                disabled={busy}
                onClick={remove}
              >
                Delete station
              </button>
            </div>
          </section>
        )}
      </form>
    </SignedInShell>
  );
}
