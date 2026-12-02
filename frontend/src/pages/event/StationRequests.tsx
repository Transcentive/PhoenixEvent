import { useId, useState, type FormEvent } from "react";
import { Link, useParams } from "react-router-dom";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  ApiError,
  decideStationRequest,
  getStationApproval,
  getStationRequests,
  setStationApproval,
  type StationRequest,
} from "@/api/client";
import { useSession } from "@/session";
import SignedInShell from "@/pages/SignedInShell";
import { Alert, Notice } from "@/pages/account/parts";
import NoAccess from "@/pages/organization/NoAccess";
import { FLAG, Spots } from "./Stations";

/* Screen 9, Requests to join a station, for its Station Chair (feature 11).
   Requests are listed in the order they were sent. Approving adds the person
   and needs an open spot; declining may carry a reason. Bypassing, the
   waiting list, blocking and recommending suspension come later. */

function message(err: unknown) {
  if (err instanceof ApiError) return err.fields[0]?.message ?? err.message;
  return "Something went wrong on our side. Try again.";
}

const day = (iso: string) =>
  new Date(iso).toLocaleDateString("en-US", {
    month: "long",
    day: "numeric",
    year: "numeric",
  });
const time = (iso: string) =>
  new Date(iso).toLocaleString("en-US", {
    month: "long",
    day: "numeric",
    year: "numeric",
    hour: "numeric",
    minute: "2-digit",
  });

export function StationRequestsPage() {
  const { address, session } = useSession();
  const { id = "", station = "" } = useParams();
  const queryClient = useQueryClient();
  const [declining, setDeclining] = useState<StationRequest | null>(null);
  const [reason, setReason] = useState("");
  const reasonId = useId();
  const key = ["station-requests", id, station];
  const list = useQuery({
    queryKey: key,
    queryFn: () => getStationRequests(session!.access_token, id, station),
    enabled: !!session,
    retry: false,
  });
  const decide = useMutation({
    mutationFn: (v: { request: string; approve: boolean; reason: string }) =>
      decideStationRequest(
        session!.access_token,
        id,
        station,
        v.request,
        v.approve,
        v.reason,
      ),
    onSuccess: (q) => {
      queryClient.setQueryData(key, q);
      setDeclining(null);
      setReason("");
      for (const k of [
        "station",
        "stations",
        "participants",
        "my-registrations",
      ])
        void queryClient.invalidateQueries({ queryKey: [k] });
    },
  });
  if (address?.kind !== "organization") return null;
  if (list.error instanceof ApiError && list.error.status === 404)
    return <NoAccess />;
  const q = list.data;

  function decline(ev: FormEvent) {
    ev.preventDefault();
    if (declining)
      decide.mutate({ request: declining.id, approve: false, reason });
  }

  return (
    <SignedInShell full>
      {list.isError && (
        <Alert>The requests did not load. Reload the page to try again.</Alert>
      )}
      {q && (
        <>
          <div>
            <Link className="pe-link" to={`/events/${id}/stations/${station}`}>
              Back to {q.station.name}
            </Link>
          </div>
          <div className="pe-stack pe-stack--tight">
            <span className="pe-eyebrow">
              {FLAG}
              Station · {q.event.name}
            </span>
            <h1 className="pe-page-title">Requests to join {q.station.name}</h1>
            <p className="pe-text">
              {q.waiting.length === 1
                ? "1 request is"
                : `${q.waiting.length} requests are`}{" "}
              waiting for your answer. You decide them as Station Chair.
            </p>
          </div>
          {decide.isError && <Alert>{message(decide.error)}</Alert>}
          <div className="pe-board-grid pe-event-page__grid">
            <div className="pe-stack">
              {q.waiting.length > 0 && (
                <section className="pe-card">
                  <div className="pe-list">
                    {q.waiting.map((r) => (
                      <div key={r.id} className="pe-list__item">
                        <div className="pe-list__who">
                          <Link
                            className="pe-link pe-list__name"
                            to={`/people/${r.person_id}`}
                          >
                            {r.name}
                          </Link>
                          <span className="pe-list__email">
                            {[
                              `${r.declined_before > 0 ? "Asked again" : "Asked"} ${day(r.sent_at)}`,
                              r.declined_before > 0 &&
                                `Declined ${r.declined_before} ${r.declined_before === 1 ? "time" : "times"} before`,
                              `In ${r.other_stations} other ${r.other_stations === 1 ? "station" : "stations"}`,
                              `Lapses ${time(r.expires_at)}`,
                            ]
                              .filter(Boolean)
                              .join(" · ")}
                          </span>
                        </div>
                        <div className="pe-actions">
                          <button
                            className="pe-btn pe-btn--secondary"
                            type="button"
                            disabled={decide.isPending}
                            onClick={() =>
                              decide.mutate({
                                request: r.id,
                                approve: true,
                                reason: "",
                              })
                            }
                          >
                            Approve request
                          </button>
                          <button
                            className="pe-btn pe-btn--secondary"
                            type="button"
                            onClick={() => setDeclining(r)}
                          >
                            Decline request
                          </button>
                        </div>
                      </div>
                    ))}
                  </div>
                  <p className="pe-note">
                    Approving a request adds the person to the station and takes
                    1 spot. A person who was declined may ask again.
                  </p>
                </section>
              )}
              {declining && (
                <form className="pe-card pe-stack" onSubmit={decline}>
                  <h2 className="pe-card__title">Decline request</h2>
                  <p className="pe-dialog__body">
                    You are declining {declining.name}'s request to join{" "}
                    {q.station.name}.
                  </p>
                  <div className="pe-field">
                    <label className="pe-field__label" htmlFor={reasonId}>
                      Reason (optional)
                    </label>
                    <textarea
                      className="pe-input pe-textarea"
                      id={reasonId}
                      rows={3}
                      value={reason}
                      onChange={(ev) => setReason(ev.target.value)}
                    />
                    <span className="pe-field__hint">
                      Leave it empty to send only "Request was declined".{" "}
                      {declining.name} is told by email, with your name and any
                      reason you write.
                    </span>
                  </div>
                  <div className="pe-actions">
                    <button
                      className="pe-btn pe-btn--danger"
                      type="submit"
                      disabled={decide.isPending}
                    >
                      Decline request
                    </button>
                    <button
                      className="pe-btn pe-btn--secondary"
                      type="button"
                      onClick={() => setDeclining(null)}
                    >
                      Cancel
                    </button>
                  </div>
                </form>
              )}
              {q.decided.length > 0 && (
                <section className="pe-stack">
                  <h2 className="pe-section-title">Decided</h2>
                  <div className="pe-card">
                    <div className="pe-list">
                      {q.decided.map((r) => (
                        <div key={r.id} className="pe-list__item">
                          <div className="pe-list__who">
                            <Link
                              className="pe-link pe-list__name"
                              to={`/people/${r.person_id}`}
                            >
                              {r.name}
                            </Link>
                            <span className="pe-list__email">
                              {r.status === "approved"
                                ? "Approved"
                                : "Declined"}{" "}
                              by {r.decided_by} on {day(r.decided_at!)}
                              {r.reason ? ` · Reason: ${r.reason}` : ""}
                            </span>
                          </div>
                          <span
                            className={
                              r.status === "approved"
                                ? "pe-badge pe-badge--positive"
                                : "pe-badge pe-badge--neutral"
                            }
                          >
                            {r.status === "approved" ? "Approved" : "Declined"}
                          </span>
                        </div>
                      ))}
                    </div>
                  </div>
                </section>
              )}
            </div>
            <section
              className="pe-card pe-stack"
              aria-labelledby="spots-heading"
            >
              <h2 className="pe-card__title" id="spots-heading">
                Spots
              </h2>
              <Spots station={q.station} />
              <p className="pe-note">
                A waiting request holds no spot. A request left unanswered
                lapses at the time shown beside it.
              </p>
            </section>
          </div>
        </>
      )}
    </SignedInShell>
  );
}

/* The event-level approval checkbox and the wait before a request lapses
   (5B.6, 5B.7), on the Event page for the event board. Changing the checkbox
   sets every station to match. */
export function StationApprovalCard({ eventId }: { eventId: string }) {
  const { session } = useSession();
  const queryClient = useQueryClient();
  const current = useQuery({
    queryKey: ["station-approval", eventId],
    queryFn: () => getStationApproval(session!.access_token, eventId),
    enabled: !!session,
  });
  if (!current.data?.can_edit) return null;
  return (
    <ApprovalForm
      key={`${current.data.approval}-${current.data.lapse_days}`}
      eventId={eventId}
      approval={current.data.approval}
      lapseDays={current.data.lapse_days}
      onSaved={() => {
        for (const k of ["station-approval", "stations", "station"])
          void queryClient.invalidateQueries({ queryKey: [k] });
      }}
    />
  );
}

function ApprovalForm({
  eventId,
  approval,
  lapseDays,
  onSaved,
}: {
  eventId: string;
  approval: boolean;
  lapseDays: number;
  onSaved: () => void;
}) {
  const { session } = useSession();
  const [checked, setChecked] = useState(approval);
  const [days, setDays] = useState(String(lapseDays));
  const [saved, setSaved] = useState(false);
  const daysId = useId();
  const save = useMutation({
    mutationFn: () =>
      setStationApproval(session!.access_token, eventId, checked, days),
    onSuccess: () => {
      setSaved(true);
      onSaved();
    },
  });
  const fieldError =
    save.error instanceof ApiError
      ? save.error.fields.find((f) => f.field === "lapse_days")?.message
      : undefined;
  return (
    <form
      className="pe-card pe-stack"
      onSubmit={(ev) => {
        ev.preventDefault();
        setSaved(false);
        save.mutate();
      }}
    >
      <h3 className="pe-card__title">Joining stations</h3>
      {saved && <Notice>Saved.</Notice>}
      {save.isError && !fieldError && <Alert>{message(save.error)}</Alert>}
      <label className="pe-choice">
        <input
          type="checkbox"
          checked={checked}
          onChange={(ev) => setChecked(ev.target.checked)}
        />
        Every station asks for approval
      </label>
      <span className="pe-field__hint">
        Changing this sets every station to match, including stations set one by
        one. Each station may then be changed on its Edit station page.
      </span>
      <div
        className={
          fieldError
            ? "pe-field pe-field--error pe-field--short"
            : "pe-field pe-field--short"
        }
      >
        <label className="pe-field__label" htmlFor={daysId}>
          Days before a request lapses
        </label>
        <input
          className="pe-input"
          id={daysId}
          inputMode="numeric"
          value={days}
          onChange={(ev) => setDays(ev.target.value)}
        />
        {fieldError && <span className="pe-field__error">{fieldError}</span>}
        <span className="pe-field__hint">
          A request with no answer lapses after this many days. Starts at 5.
        </span>
      </div>
      <div>
        <button
          className="pe-btn pe-btn--secondary"
          type="submit"
          disabled={save.isPending}
        >
          Save
        </button>
      </div>
    </form>
  );
}
