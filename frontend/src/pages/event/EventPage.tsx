import { Link, useParams } from "react-router-dom";
import { useQuery } from "@tanstack/react-query";
import { ApiError, getBoard, getEventStations, getRegistration, type Board } from "@/api/client";
import { RegistrationPanel } from "./Registration";
import { InviteButton } from "./Invite";
import { StationCard } from "./Stations";
import { StationApprovalCard } from "./StationRequests";
import { useSession } from "@/session";
import SignedInShell from "@/pages/SignedInShell";
import { Alert } from "@/pages/account/parts";
import NoAccess from "@/pages/organization/NoAccess";
import { formatDate } from "@/pages/organization/OrgHome";

/* Screen 1, Event page, opened from the event's name on Organization home
   (O1). The owner's rulings of November 28, 2026: it shows the Event Chair, a
   link to the Event board, the event participants, the stations and Register
   for this event. Pay to participate stays hidden (16B.2, feature 17). */
export default function EventPage() {
  const { address, session } = useSession();
  const { id = "" } = useParams();
  const board = useQuery({
    queryKey: ["board", id],
    queryFn: () => getBoard(session!.access_token, id),
    enabled: !!session,
    retry: false,
  });
  if (address?.kind !== "organization") return null;
  if (board.error instanceof ApiError && board.error.status === 404) return <NoAccess />;
  const orgName = address.organization.name;
  return (
    <SignedInShell full>
      <div>
        <Link className="pe-link" to="/">
          Back to {orgName}
        </Link>
      </div>
      {board.isError && <Alert>The event did not load. Reload the page to try again.</Alert>}
      {board.data && <EventView board={board.data} orgName={orgName} />}
    </SignedInShell>
  );
}

const CALENDAR = (
  <svg className="pe-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
    <rect x="4" y="5" width="16" height="16" rx="2" />
    <path d="M16 3v4M8 3v4M4 11h16" />
  </svg>
);

const LOCK = (
  <svg className="pe-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
    <rect x="5" y="11" width="14" height="10" rx="2" />
    <path d="M8 11V7a4 4 0 0 1 8 0v4" />
  </svg>
);

function EventView({ board, orgName }: { board: Board; orgName: string }) {
  const { session } = useSession();
  const e = board.event;
  const registration = useQuery({
    queryKey: ["registration", e.id],
    queryFn: () => getRegistration(session!.access_token, e.id),
    enabled: !!session,
  });
  const when = [e.date && formatDate(e.date), e.location].filter(Boolean).join(" · ");
  const chair = board.seats.find((s) => s.position === "chair");
  return (
    <>
      <div className="pe-stack pe-stack--tight">
        <span className="pe-eyebrow">
          {CALENDAR}
          Event
        </span>
        <div className="pe-event-card__head pe-event-page__head">
          <h1 className="pe-page-title">{e.name}</h1>
          <span className="pe-badge pe-badge--neutral">
            {LOCK}
            Private
          </span>
        </div>
        {when && <p className="pe-lead">{when}</p>}
        {e.description && <p className="pe-text">{e.description}</p>}
        <p className="pe-text">
          Event Chair:{" "}
          {chair ? (
            <Link className="pe-link" to={chair.id === session?.account.id ? "/profile" : `/people/${chair.id}`}>
              {chair.name}
            </Link>
          ) : (
            "none yet"
          )}
        </p>
        <nav className="pe-links" aria-label={e.name}>
          <Link className="pe-link" to={`/events/${e.id}/board`}>
            Event board
          </Link>
          {registration.data?.can_see_participants && (
            <Link className="pe-link" to={`/events/${e.id}/participants`}>
              Event participants
            </Link>
          )}
        </nav>
        <div className="pe-actions">
          <InviteButton event={e.id} />
        </div>
      </div>
      <div className="pe-board-grid pe-event-page__grid">
        <StationsSection eventId={e.id} eventName={e.name} />
        <RegistrationPanel eventId={e.id} eventName={e.name} orgName={orgName} />
      </div>
    </>
  );
}

/* The event's stations (screens 1 and 3), with Create station for the event
   board (7B.6). */
function StationsSection({ eventId, eventName }: { eventId: string; eventName: string }) {
  const { session } = useSession();
  const stations = useQuery({
    queryKey: ["stations", eventId],
    queryFn: () => getEventStations(session!.access_token, eventId),
    enabled: !!session,
  });
  const list = stations.data?.stations ?? [];
  const mine = list.filter((st) => st.you_are_in).length;
  return (
    <section className="pe-stack" aria-labelledby="stations-heading">
      <div className="pe-title-line">
        <h2 className="pe-section-title" id="stations-heading">
          Stations
        </h2>
        {stations.data?.can_create && (
          <Link className="pe-btn pe-btn--primary" to={`/events/${eventId}/stations/new`}>
            Create station
          </Link>
        )}
      </div>
      {stations.isError && <Alert>The stations did not load. Reload the page to try again.</Alert>}
      <StationApprovalCard eventId={eventId} />
      {stations.data?.participant && (
        <p className="pe-text">
          You are in {mine} {mine === 1 ? "station" : "stations"}. You may join every station that has an open spot.
        </p>
      )}
      {stations.data && list.length === 0 && (
        <div className="pe-card pe-stack pe-empty">
          <p className="pe-dialog__body">{eventName} has no stations yet. The event board creates them.</p>
        </div>
      )}
      {list.length > 0 && (
        <div className="pe-event-grid">
          {list.map((st) => (
            <StationCard key={st.id} eventId={eventId} station={st} />
          ))}
        </div>
      )}
    </section>
  );
}
