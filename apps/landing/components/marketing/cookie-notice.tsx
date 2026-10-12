"use client";

import Link from "next/link";
import { useEffect, useState } from "react";

import {
  COOKIE_CATEGORIES,
  CONSENT_COOKIE,
  CONSENT_EVENT,
  OPTIONAL_CATEGORIES,
  readConsent,
  writeConsent,
  type ConsentChoice,
} from "@/lib/consent";

/**
 * The cookie notice.
 *
 * It renders nothing on the server and nothing on the first client paint, then
 * decides. That is not a shortcut: `/` and every other marketing page is
 * statically prerendered, so at build time there is no visitor and therefore no
 * recorded choice. Rendering the notice into the static HTML would show it to
 * someone who dismissed it months ago, and rendering the *absence* would show
 * nothing to a first-time visitor. So the first paint is deliberately empty and
 * the decision waits for `useEffect`, where the cookie is readable.
 *
 * The copy states the site's actual state rather than a generic consent
 * platitude, because the state is unusual enough to be worth saying: there is
 * nothing optional to consent to. See `lib/consent.ts`.
 */

/** Small numbers read as words in a sentence; anything larger stays a numeral. */
const WORDS = ["no", "one", "two", "three", "four", "five", "six", "seven", "eight", "nine", "ten"];
const spell = (n: number) => WORDS[n] ?? String(n);

export default function CookieNotice() {
  // `null` = not yet decided (pre-hydration, or a record exists) and nothing shows.
  // `false` = decided, show the notice. `true` = dismissed for this session.
  const [hidden, setHidden] = useState(true);

  useEffect(() => {
    setHidden(readConsent() !== null);

    const onConsent = () => setHidden(readConsent() !== null);
    window.addEventListener(CONSENT_EVENT, onConsent);
    return () => window.removeEventListener(CONSENT_EVENT, onConsent);
  }, []);

  const choose = (choice: ConsentChoice) => {
    writeConsent(choice);
    setHidden(true);
    window.dispatchEvent(new Event(CONSENT_EVENT));
  };

  if (hidden) return null;

  // Both counts come from the registry rather than from the sentence, so the
  // notice cannot claim a number the table on /cookies contradicts. The record
  // of the choice is itself one of the essential cookies, and it is not a
  // session cookie, so it is counted apart from the rest.
  const essentialCookies = COOKIE_CATEGORIES.find((c) => c.id === "essential")?.cookies ?? [];
  const optionalCount = OPTIONAL_CATEGORIES.reduce((n, c) => n + c.cookies.length, 0);
  const sessionCount = essentialCookies.filter((c) => c.name !== CONSENT_COOKIE).length;
  const totalCount = essentialCookies.length + optionalCount;

  return (
    <section className="cookie" aria-label="Cookies">
      <h2 className="cookie__title">Cookies</h2>
      <p className="cookie__copy">
        {optionalCount === 0 ? (
          <>
            Breno keeps {spell(totalCount)} cookies — {spell(sessionCount)} to keep you signed in and
            one to record this choice. Nothing here is optional, so both buttons below record the
            same thing today.{" "}
            <span className="cookie__elaboration">
              There is no analytics, no advertising and nothing from a third party on this site, and
              saying that is more use than inventing a difference between the two.{" "}
            </span>
          </>
        ) : (
          <>
            Breno keeps {spell(sessionCount)} cookies that are what keep you signed in, one that
            records the choice you make here, and {spell(optionalCount)} optional{" "}
            {optionalCount === 1 ? "cookie" : "cookies"} the site does not need to work.{" "}
          </>
        )}
        <Link href="/cookies">What we set, and how to change this</Link>.
      </p>
      <div className="cookie__actions">
        <button type="button" className="cookie__btn cookie__btn--accept" onClick={() => choose("all")}>
          Accept
        </button>
        <button
          type="button"
          className="cookie__btn cookie__btn--reject"
          onClick={() => choose("essential")}
        >
          Essential only
        </button>
      </div>
    </section>
  );
}
