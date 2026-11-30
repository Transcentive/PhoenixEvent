import { useEffect, useId, useState } from "react";
import { Link, useSearchParams } from "react-router-dom";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { ApiError, acceptInvitation, getInvitation, getInviteOptions, sendInvitation, type InvitationKind } from "@/api/client";
import { useSession } from "@/session";
import SignedInShell from "@/pages/SignedInShell";
import { Alert, Heading, Notice, Shell } from "@/pages/account/parts";

/* D6, Invite member (4A.11): an invitation to join an event, or to set up an
   organization member account. It goes to a person Members (O2) lists, or by
   email to someone it does not list. The server decides who may send which;
   the dialog offers only those choices. */

function useInviteOptions() {
  const { session } = useSession();
  return useQuery({
    queryKey: ["invite-options"],
    queryFn: () => getInviteOptions(session!.access_token),
    enabled: !!session,
  });
}

/* Invite member shows only to someone who may send an invitation. */
export function InviteButton({ event, person }: { event?: string; person?: string }) {
  const options = useInviteOptions();
  const [open, setOpen] = useState(false);
  const o = options.data;
  if (!o) return null;
  const mayJoin = event ? o.events.some((e) => e.id === event) : o.events.length > 0;
  if (!mayJoin && !o.can_invite_account) return null;
  return (
    <>
      <button className="pe-btn pe-btn--secondary" type="button" onClick={() => setOpen(true)}>
        Invite member
      </button>
      {open && <InviteDialog event={event} person={person} onClose={() => setOpen(false)} />}
    </>
  );
}

function InviteDialog({ event, person, onClose }: { event?: string; person?: string; onClose: () => void }) {
  const { session, address } = useSession();
  const o = useInviteOptions().data!;
  const orgName = address?.kind === "organization" ? address.organization.name : "";
  const [kind, setKind] = useState<InvitationKind>(o.events.length > 0 ? "join_event" : "account");
  const [eventId, setEventId] = useState(event ?? (o.events.length === 1 ? o.events[0]!.id : ""));
  const [who, setWho] = useState(person ?? "");
  const [email, setEmail] = useState("");
  const [done, setDone] = useState(false);
  const eventField = useId();
  const personField = useId();
  const emailField = useId();
  const send = useMutation({
    mutationFn: () => sendInvitation(session!.access_token, { kind, event: kind === "join_event" ? eventId : "", person: who === "email" ? "" : who, email: who === "email" ? email : "" }),
    onSuccess: () => setDone(true),
  });
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => e.key === "Escape" && onClose();
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [onClose]);
  const fields = send.error instanceof ApiError ? Object.fromEntries(send.error.fields.map((f) => [f.field, f.message])) : {};
  const other = send.isError && !(send.error instanceof ApiError && send.error.fields.length > 0);
  const eventName = o.events.find((e) => e.id === eventId)?.name;
  // An account invitation goes only to someone with no account here.
  const byEmailOnly = kind === "account";
  return (
    <div className="pe-scrim pe-overlay" onClick={(ev) => ev.target === ev.currentTarget && onClose()}>
      <div className="pe-dialog" role="dialog" aria-modal="true" aria-labelledby="invite-title">
        <h1 className="pe-dialog__title" id="invite-title">
          Invite member
        </h1>
        {done ? (
          <>
            <p className="pe-dialog__body">The invitation is on its way. The link works until it is accepted and expires after 7 days.</p>
            <div className="pe-dialog__actions">
              <button className="pe-btn pe-btn--primary" type="button" onClick={onClose}>
                Done
              </button>
            </div>
          </>
        ) : (
          <>
            {other && <Alert>{send.error instanceof ApiError ? send.error.message : "Something went wrong on our side. Try again."}</Alert>}
            <fieldset className="pe-choices">
              <legend className="pe-field__label">Invitation</legend>
              {o.events.length > 0 && (
                <label className="pe-choice">
                  <input type="radio" name="kind" checked={kind === "join_event"} onChange={() => setKind("join_event")} />
                  Join an event
                </label>
              )}
              {o.can_invite_account && (
                <label className="pe-choice">
                  <input type="radio" name="kind" checked={kind === "account"} onChange={() => { setKind("account"); setWho("email"); }} />
                  Set up an organization member account on the {orgName} website
                </label>
              )}
            </fieldset>
            {kind === "join_event" && (
              <div className={fields.event ? "pe-field pe-field--error" : "pe-field"}>
                <label className="pe-field__label" htmlFor={eventField}>
                  Event
                </label>
                <select className="pe-input" id={eventField} value={eventId} onChange={(ev) => setEventId(ev.target.value)}>
                  <option value="">Choose an event</option>
                  {o.events.map((e) => (
                    <option key={e.id} value={e.id}>
                      {e.name}
                    </option>
                  ))}
                </select>
                {fields.event && <span className="pe-field__error">{fields.event}</span>}
              </div>
            )}
            {!byEmailOnly && (
              <div className={fields.person ? "pe-field pe-field--error" : "pe-field"}>
                <label className="pe-field__label" htmlFor={personField}>
                  Person
                </label>
                <select className="pe-input" id={personField} value={who} onChange={(ev) => setWho(ev.target.value)}>
                  <option value="">Choose a member</option>
                  {o.members.map((m) => (
                    <option key={m.id} value={m.id}>
                      {m.name}
                    </option>
                  ))}
                  <option value="email">Someone not listed: invite by email</option>
                </select>
                {fields.person && <span className="pe-field__error">{fields.person}</span>}
              </div>
            )}
            {(byEmailOnly || who === "email") && (
              <div className={fields.email ? "pe-field pe-field--error" : "pe-field"}>
                <label className="pe-field__label" htmlFor={emailField}>
                  Email address
                </label>
                <input className="pe-input" id={emailField} type="email" value={email} onChange={(ev) => setEmail(ev.target.value)} />
                {fields.email && <span className="pe-field__error">{fields.email}</span>}
              </div>
            )}
            <p className="pe-dialog__body">
              {kind === "join_event"
                ? `The person gets an email with a link to join ${eventName ?? "the event"}. Accepting registers them once registration opens, and their registration follows ${orgName}'s approval policy.`
                : `The person gets an email with a link to create an account at ${orgName}.`}{" "}
              The link works until it is accepted and expires after 7 days.
            </p>
            <div className="pe-dialog__actions">
              <button className="pe-btn pe-btn--secondary" type="button" onClick={onClose}>
                Cancel
              </button>
              <button className="pe-btn pe-btn--primary" type="button" disabled={send.isPending} onClick={() => send.mutate()}>
                Send invitation
              </button>
            </div>
          </>
        )}
      </div>
    </div>
  );
}

/* The page an invitation's link opens, signed in or not. */
export function InvitationPage() {
  const { address, session } = useSession();
  const [params] = useSearchParams();
  const raw = params.get("token") ?? "";
  const queryClient = useQueryClient();
  const inv = useQuery({ queryKey: ["invitation", raw], queryFn: () => getInvitation(raw), retry: false });
  const accept = useMutation({
    mutationFn: () => acceptInvitation(session!.access_token, raw),
    onSuccess: (i) => {
      queryClient.setQueryData(["invitation", raw], i);
      for (const key of ["registration", "my-registrations", "events"]) void queryClient.invalidateQueries({ queryKey: [key] });
    },
  });
  if (address?.kind !== "organization") return null;
  const orgName = address.organization.name;
  const i = inv.data;
  const what = i?.kind === "join_event" ? `to join ${i.event_name}` : `to set up an organization member account on the ${orgName} website`;
  const body = (
    <div className="pe-stack">
      {inv.isError && <Alert>This invitation link does not work. Ask the person who invited you to send a new one.</Alert>}
      {i && (
        <>
          <p className="pe-text">
            {i.sender} invites you {what}.
          </p>
          {i.state === "expired" && <Alert>This invitation has expired. Ask {i.sender} to send a new one.</Alert>}
          {i.state === "accepted" && (
            <Notice>
              {i.kind === "join_event" ? (
                <>
                  You accepted. You are registered for {i.event_name} once registration opens.{" "}
                  {i.event_id && session && (
                    <Link className="pe-link" to={`/events/${i.event_id}`}>
                      Open {i.event_name}
                    </Link>
                  )}
                </>
              ) : (
                <>This invitation was accepted.</>
              )}
            </Notice>
          )}
          {i.state === "open" && !session && (
            <>
              <p className="pe-dialog__body">
                Log in at {orgName}, or create an account there with {i.email}, then open this link again to accept.
              </p>
              <div className="pe-actions">
                <Link className="pe-btn pe-btn--primary" to="/register">
                  Create account
                </Link>
                <Link className="pe-btn pe-btn--secondary" to="/login">
                  Log in
                </Link>
              </div>
            </>
          )}
          {i.state === "open" && session && (
            <>
              {accept.isError && <Alert>{accept.error instanceof ApiError ? (accept.error.fields[0]?.message ?? accept.error.message) : "Something went wrong on our side. Try again."}</Alert>}
              <div className="pe-actions">
                <button className="pe-btn pe-btn--primary" type="button" disabled={accept.isPending} onClick={() => accept.mutate()}>
                  Accept invitation
                </button>
              </div>
            </>
          )}
        </>
      )}
    </div>
  );
  if (session) {
    return (
      <SignedInShell>
        <h1 className="pe-page-title">Invitation</h1>
        {body}
      </SignedInShell>
    );
  }
  return (
    <Shell>
      <Heading title="Invitation" org={orgName} />
      {body}
    </Shell>
  );
}
