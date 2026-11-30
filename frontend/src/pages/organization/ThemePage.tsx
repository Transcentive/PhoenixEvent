import { useState, type FormEvent } from "react";
import { Link, useNavigate } from "react-router-dom";
import { ApiError, setTheme, type Theme } from "@/api/client";
import { useSession } from "@/session";
import SignedInShell from "@/pages/SignedInShell";
import { Alert, Notice } from "@/pages/account/parts";
import NoAccess from "./NoAccess";
import { useMyRoles } from "./roles";

/* C5, Theme (feature 9, section 12). The Organization Administrator chooses
   one of the three built-in themes (7B.6). Added themes (D7) come in a later
   release. Each preview carries its own theme, so the three show side by
   side whatever the page's theme is. */

const THEMES: [Theme, string][] = [
  ["sunbeam", "Sunbeam, light"],
  ["moonshadow", "Moonshadow, dark"],
  ["greystone", "Greystone, neutral"],
];

const OPEN = (
  <svg className="pe-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
    <circle cx="12" cy="12" r="9" />
    <path d="m8 12 3 3 5-6" />
  </svg>
);
const WAITING = (
  <svg className="pe-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
    <path d="M7 3h10M7 21h10M8 3c0 5 8 5 8 9s-8 4-8 9M16 3c0 5-8 5-8 9s8 4 8 9" />
  </svg>
);
const FULL = (
  <svg className="pe-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
    <circle cx="12" cy="12" r="9" />
    <path d="m6 6 12 12" />
  </svg>
);

function Preview({ theme }: { theme: Theme }) {
  return (
    <div className="pe-card pe-stack pe-theme-preview" data-theme={theme} aria-hidden="true">
      <span className="pe-card__title">Bake Sale</span>
      <div className="pe-badges">
        <span className="pe-badge pe-badge--positive">{OPEN}Open</span>
        <span className="pe-badge pe-badge--caution">{WAITING}Waiting list</span>
        <span className="pe-badge pe-badge--critical">{FULL}Full</span>
      </div>
      <div>
        <span className="pe-btn pe-btn--primary">Register</span>
      </div>
    </div>
  );
}

export default function ThemePage() {
  const { address, session, themeSaved } = useSession();
  const roles = useMyRoles();
  const navigate = useNavigate();
  const current = address?.kind === "organization" ? address.organization.theme : "sunbeam";
  const [chosen, setChosen] = useState<Theme>(current);
  const [error, setError] = useState<string>();
  const [saved, setSaved] = useState(false);
  const [busy, setBusy] = useState(false);
  if (address?.kind !== "organization" || !session) return null;
  if (!roles.data) return null;
  if (!roles.data.includes("organization_administrator")) return <NoAccess />;
  const orgName = address.organization.name;

  async function save(e: FormEvent) {
    e.preventDefault();
    setBusy(true);
    setError(undefined);
    setSaved(false);
    try {
      const r = await setTheme(session!.access_token, chosen);
      themeSaved(r.theme);
      setSaved(true);
    } catch (err) {
      setError(err instanceof ApiError ? (err.fields[0]?.message ?? err.message) : "Something went wrong on our side. Try again.");
    } finally {
      setBusy(false);
    }
  }

  return (
    <SignedInShell full>
      <div>
        <Link className="pe-link" to="/">
          Back to {orgName}
        </Link>
      </div>
      <h1 className="pe-page-title">Theme</h1>
      <p className="pe-lead">Choose the theme for {orgName}. Every state keeps its icon and word in each theme.</p>
      <form className="pe-stack" onSubmit={save}>
        {error && <Alert>{error}</Alert>}
        {saved && <Notice>The theme is saved. Every page of {orgName} now shows it.</Notice>}
        <fieldset className="pe-stack pe-theme-choices">
          <legend className="pe-section-title">Built-in themes</legend>
          <div className="pe-theme-grid">
            {THEMES.map(([id, label]) => (
              <label key={id} className="pe-stack pe-theme-option">
                <span className="pe-choice">
                  <input type="radio" name="theme" value={id} checked={chosen === id} onChange={() => setChosen(id)} />
                  {label}
                </span>
                <Preview theme={id} />
              </label>
            ))}
          </div>
        </fieldset>
        <section className="pe-card pe-stack">
          <h2 className="pe-card__title">Added themes</h2>
          <p className="pe-dialog__body">
            An added theme gives a value for every color and passes the contrast check before it can be chosen.
          </p>
          <div>
            <button className="pe-btn pe-btn--secondary" type="button" disabled>
              Add theme
            </button>
          </div>
          <p className="pe-note">Added themes come in a later release.</p>
        </section>
        <div className="pe-actions">
          <button className="pe-btn pe-btn--primary" type="submit" disabled={busy}>
            Save theme
          </button>
          <button className="pe-btn pe-btn--secondary" type="button" onClick={() => navigate("/")}>
            Cancel
          </button>
        </div>
      </form>
    </SignedInShell>
  );
}
