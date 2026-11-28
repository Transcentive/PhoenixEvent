import { Link, useParams } from "react-router-dom";
import { useQuery } from "@tanstack/react-query";
import { ApiError, getBoard, type Board } from "@/api/client";
import { useSession } from "@/session";
import SignedInShell from "@/pages/SignedInShell";
import { Alert } from "@/pages/account/parts";
import NoAccess from "@/pages/organization/NoAccess";
import { formatDate } from "@/pages/organization/OrgHome";

/* Screen 1, Event page, opened from the event's name on Organization home
   (O1). The owner's rulings of November 28, 2026: it shows the Event Chair, a
   link to the Event board, the event participants and the stations; stations,
   event participants and registration are marked "Not yet available" until
   they are built (16B.2, features 6 and 7). Pay to participate stays hidden
   (feature 17). It reads the Event board, which every member may read. */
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

const NOT_YET = <span className="pe-badge pe-badge--neutral">Not yet available</span>;

function EventView({ board, orgName }: { board: Board; orgName: string }) {
  const { session } = useSession();
  const e = board.event;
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
          <span className="pe-link pe-link--unavailable" aria-disabled="true">
            Event participants {NOT_YET}
          </span>
        </nav>
      </div>
      <div className="pe-board-grid pe-event-page__grid">
        <section className="pe-stack">
          <div className="pe-title-line">
            <h2 className="pe-section-title">Stations</h2>
            {NOT_YET}
          </div>
          <div className="pe-card pe-stack pe-empty">
            <p className="pe-dialog__body">The stations of {e.name} appear here once stations are built.</p>
          </div>
        </section>
        <section className="pe-card pe-stack">
          <div className="pe-title-line">
            <h2 className="pe-card__title">Register for this event</h2>
            {NOT_YET}
          </div>
          <p className="pe-dialog__body">Registration for events of {orgName} comes in a later step.</p>
          <button type="button" className="pe-btn pe-btn--primary" disabled>
            Register for event
          </button>
        </section>
      </div>
    </>
  );
}
