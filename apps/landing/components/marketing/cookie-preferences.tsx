"use client";

import { useEffect, useState } from "react";

import {
  CONSENT_EVENT,
  OPTIONAL_CATEGORIES,
  clearConsent,
  readConsent,
  writeConsent,
  type ConsentChoice,
  type ConsentRecord,
} from "@/lib/consent";

/**
 * The live half of `/cookies`.
 *
 * The registry table on that page is rendered from `COOKIE_CATEGORIES` on the
 * server, so it is in the HTML and readable with JavaScript off. This component
 * is only the part that cannot be: what *you* chose, and the control to change
 * it.
 *
 * Until it mounts it renders a neutral line rather than a guess. A privacy
 * control that flashes the wrong state before correcting itself is worse than
 * one that takes a moment to say anything.
 */
export default function CookiePreferences() {
  const [state, setState] = useState<ConsentRecord | null | undefined>(undefined);

  useEffect(() => {
    const sync = () => setState(readConsent());
    sync();
    window.addEventListener(CONSENT_EVENT, sync);
    return () => window.removeEventListener(CONSENT_EVENT, sync);
  }, []);

  const choose = (choice: ConsentChoice) => {
    writeConsent(choice);
    setState(readConsent());
    window.dispatchEvent(new Event(CONSENT_EVENT));
  };

  const forget = () => {
    clearConsent();
    setState(null);
    window.dispatchEvent(new Event(CONSENT_EVENT));
  };

  if (state === undefined) {
    return (
      <div className="doc__body">
        <p>Checking your recorded choice…</p>
      </div>
    );
  }

  const optionalCount = OPTIONAL_CATEGORIES.reduce((n, c) => n + c.cookies.length, 0);

  // No heading here, deliberately: `/cookies` renders `#your-choice` itself, so
  // that the anchor and the table-of-contents entry exist in the prerendered
  // HTML rather than only after this component mounts. A second heading with
  // the same id would be a duplicate, and the first one would vanish for anyone
  // reading with JavaScript off.
  return (
    <div className="doc__body">
      {state === null ? (
        <>
          <p>
            You have not recorded a choice yet. Until you do, nothing outside the strictly necessary
            category is set — and on this site nothing outside it exists to be set.
          </p>
          <p>
            <button type="button" className="cookie__btn cookie__btn--accept" onClick={() => choose("all")}>
              Accept
            </button>{" "}
            <button type="button" className="cookie__btn cookie__btn--reject" onClick={() => choose("essential")}>
              Essential only
            </button>
          </p>
        </>
      ) : (
        <>
          <p>
            You recorded <strong>{state.choice === "all" ? "Accept" : "Essential only"}</strong> on{" "}
            {new Date(state.at).toLocaleDateString("en-GB", {
              day: "numeric",
              month: "long",
              year: "numeric",
            })}
            .
          </p>
          {optionalCount === 0 ? (
            <p>
              That choice currently changes nothing, because every cookie this site sets is strictly
              necessary. It is recorded so that it applies the moment that stops being true.
            </p>
          ) : (
            <p>
              {state.choice === "all"
                ? `All ${optionalCount} optional cookies are enabled.`
                : `All ${optionalCount} optional cookies are switched off.`}
            </p>
          )}
          <p>
            <button type="button" className="cookie__btn cookie__btn--accept" onClick={() => choose("all")}>
              Accept
            </button>{" "}
            <button type="button" className="cookie__btn cookie__btn--reject" onClick={() => choose("essential")}>
              Essential only
            </button>{" "}
            <button type="button" className="cookie__btn cookie__btn--reject" onClick={forget}>
              Withdraw and forget
            </button>
          </p>
        </>
      )}
      <p>
        Withdrawing deletes the record and brings the notice back on your next page load. It does not
        sign you out — the session cookies are strictly necessary and are cleared by signing out
        instead.
      </p>
    </div>
  );
}
