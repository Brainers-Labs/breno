import type { Metadata } from "next";
import { LegalDocument, LegalSection, LegalList, LegalTable } from "@/components/legal/legal-document";

export const metadata: Metadata = {
  title: "Cookie Notice — Breno",
  description:
    "Every cookie Breno sets, what each one is for and how long it lasts, plus the browser storage the app uses for your own preferences. No analytics, no advertising, no third-party trackers.",
};

export default function CookiesPage() {
  return (
    <LegalDocument
      title="Cookie Notice"
      updated="9 October 2026"
      summary="Breno sets two cookies, both of them to keep you signed in, and neither of them readable by page scripts. Everything else the browser remembers is your own preferences, stored locally and never sent to the server. There are no analytics, advertising or third-party tracking cookies."
    >
      <LegalSection title="1. The cookies we set">
        <p>
          Both cookies are set by this application itself, not by a third party, and both are
          strictly necessary — without them you cannot stay signed in.
        </p>
        <LegalTable
          head={["Name", "What it is for", "Lifetime", "Attributes"]}
          rows={[
            [
              <code key="n" className="font-mono text-[11.5px] text-primary">token</code>,
              "Your session. The BFF sends it to the API as a Bearer credential on your behalf.",
              "24 hours",
              "HttpOnly; Secure in production; SameSite=Lax; Path=/",
            ],
            [
              <code key="n" className="font-mono text-[11.5px] text-primary">refresh_token</code>,
              "Renews the session after the short-lived access token expires. It is sent only to the refresh endpoint, never with ordinary requests.",
              "14 days",
              "HttpOnly; Secure in production; SameSite=Lax; Path=/api/auth",
            ],
          ]}
        />
        <p>
          <strong className="font-semibold text-primary">HttpOnly</strong> means the cookie cannot
          be read by JavaScript, so a script injected into a page cannot steal your session. The
          session token is never written to <code className="font-mono text-[11.5px]">localStorage</code>.
          On logout both cookies are cleared.
        </p>
        <p>
          Two further names may appear in a browser that has used an older version of the product:{" "}
          <code className="font-mono text-[11.5px]">sirmx_edition</code>, which is no longer set and
          is cleared when you log out, and the workspace hints{" "}
          <code className="font-mono text-[11.5px]">breno_active_workspace</code> and{" "}
          <code className="font-mono text-[11.5px]">sirmx_active_org</code>, which are only read as a
          fallback when deciding which workspace a request belongs to. Nothing in this version
          writes them.
        </p>
      </LegalSection>

      <LegalSection title="2. Why there is no consent banner">
        <p>
          Every cookie above is strictly necessary to deliver the service you asked for — signing
          in and staying signed in. There is no analytics cookie, no advertising cookie, and no
          third-party cookie of any kind, so there is nothing to ask your permission for.
        </p>
        <p>
          If the operator of an instance adds analytics or any other non-essential cookie, this
          notice no longer describes that instance and a consent mechanism would be required.
        </p>
      </LegalSection>

      <LegalSection title="3. Storage in your browser (not cookies)">
        <p>
          The application also remembers some settings locally. This storage stays in your browser,
          is never sent to the server, and is not a cookie — deleting it costs you nothing but the
          preferences it holds.
        </p>
        <p className="font-semibold text-primary">In local storage:</p>
        <LegalList
          items={[
            <>
              <code className="font-mono text-[11.5px]">cb-theme</code> — whether you chose the light
              or dark interface.
            </>,
            <>
              <code className="font-mono text-[11.5px]">cb_user</code> — a cached copy of your own
              profile, so the interface can render immediately instead of waiting for a round trip.
              It holds no credential.
            </>,
            <>
              Preferences: <code className="font-mono text-[11.5px]">breno-default-depth</code>,{" "}
              <code className="font-mono text-[11.5px]">breno-autonomy-max-level</code>,{" "}
              <code className="font-mono text-[11.5px]">breno-tts-voice</code>,{" "}
              <code className="font-mono text-[11.5px]">breno-tts-rate</code>,{" "}
              <code className="font-mono text-[11.5px]">breno-library-view</code>,{" "}
              <code className="font-mono text-[11.5px]">breno-library-sort</code>,{" "}
              <code className="font-mono text-[11.5px]">breno-sidebar-collapsed</code>.
            </>,
            <>
              One-time notices you have already dismissed:{" "}
              <code className="font-mono text-[11.5px]">breno-intro-seen</code>,{" "}
              <code className="font-mono text-[11.5px]">breno-install-dismissed</code>,{" "}
              <code className="font-mono text-[11.5px]">breno-verify-banner-dismissed</code>,{" "}
              <code className="font-mono text-[11.5px]">breno-howto-*</code>.
            </>,
          ]}
        />
        <p className="font-semibold text-primary">In session storage</p>
        <p>
          A handful of values that only need to survive while the tab is open: where to send you
          after signing in (<code className="font-mono text-[11.5px]">post_login_redirect</code>), a
          first-login hint, whether the splash screen has been shown, and the transient{" "}
          <code className="font-mono text-[11.5px]">state</code> and{" "}
          <code className="font-mono text-[11.5px]">nonce</code> values that protect the Google,
          GitHub and OIDC sign-in round trips. They are removed as soon as the sign-in completes.
          Closing the tab clears all of it.
        </p>
      </LegalSection>

      <LegalSection title="4. Nothing else">
        <p>
          There is no analytics service, no advertising network, no session-replay tool and no
          third-party embed on these pages. The application loads its fonts and assets from its own
          origin.
        </p>
        <p>
          The pages that talk to a model provider do so from the server, using credentials that
          never reach your browser — see section 3 of the{" "}
          <a href="/privacy" className="text-action-primary hover:underline">
            Privacy Policy
          </a>
          .
        </p>
      </LegalSection>

      <LegalSection title="5. Managing them">
        <LegalList
          items={[
            "Signing out clears both cookies immediately.",
            "Your browser's settings let you view and delete cookies and site data for this site. Deleting the session cookies signs you out; deleting local storage resets your preferences.",
            "Blocking cookies entirely will stop you from signing in — they are the mechanism by which the session exists, not a tracking add-on.",
          ]}
        />
      </LegalSection>

      <LegalSection title="6. Contact">
        <p>
          Questions about this notice: {"[PRIVACY CONTACT EMAIL]"}. If your organization operates
          this instance, its administrator can answer for any change it has made to what is stored.
        </p>
      </LegalSection>
    </LegalDocument>
  );
}
