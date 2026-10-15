import type { Metadata } from "next";

import CookiePreferences from "@/components/marketing/cookie-preferences";
import DocPage, { type DocSection } from "@/components/marketing/doc-page";
import { Fact, OperatorNotice } from "@/components/marketing/legal-facts";
import { COOKIE_CATEGORIES, OPTIONAL_CATEGORIES } from "@/lib/consent";
import { UPDATED } from "@/lib/legal";
import { APP_URL } from "@/lib/site";

export const metadata: Metadata = {
  title: "Cookies",
  description:
    "Every cookie the Breno landing site sets, what each one is for, and how to change the choice you recorded. No analytics, no advertising, and no third-party scripts of any kind.",
};

const SECTIONS: DocSection[] = [
  { id: "what-we-set", title: "Every cookie this site sets" },
  { id: "what-we-do-not-set", title: "What it does not set" },
  { id: "your-choice", title: "Your choice" },
  { id: "browser-storage", title: "Storage in your browser" },
  { id: "managing", title: "Managing them yourself" },
  { id: "contact", title: "Contact" },
];

/**
 * `/cookies`.
 *
 * The table is rendered from `COOKIE_CATEGORIES` in `lib/consent.ts` rather
 * than written out here, so the page cannot describe a set of cookies the code
 * does not set. If a cookie is added to the registry it appears here without
 * this file changing, and if one is removed it disappears.
 *
 * The one thing that must NOT be copied from `apps/web/app/cookies/page.tsx`
 * is its count. That page says two cookies and states that `sirmx_edition` is
 * never set; both are true of the application's own BFF and false of this site,
 * whose sign-in route does set it (`lib/server/backend.ts`, `setEditionCookie`,
 * called by both `app/api/auth/login/route.ts` and `.../register/route.ts`).
 * The two surfaces are genuinely different and a shared count would have been
 * wrong on one of them.
 */
export default function CookiesPage() {
  const essential = COOKIE_CATEGORIES.find((c) => c.id === "essential");
  const optionalCount = OPTIONAL_CATEGORIES.reduce((n, c) => n + c.cookies.length, 0);

  return (
    <DocPage
      label="Legal"
      title="Cookie Notice"
      lede="This site sets four cookies, every one of them to run a sign-in or to remember the choice you made below. It runs no analytics, no advertising, no heat-mapping and no third-party scripts unless you ask for one, which only the map on the contact page is — and none in the product behind it."
      updated={UPDATED}
      sections={SECTIONS}
    >
      <OperatorNotice />

      <h2 id="what-we-set">Every cookie this site sets</h2>
      <p>
        Each of these is set by this site itself, from its own origin. None comes from a third
        party, and none is shared with one.
      </p>
      <table>
        <thead>
          <tr>
            <th>Name</th>
            <th>What it is for</th>
            <th>Lifetime</th>
            <th>Readable by page scripts?</th>
          </tr>
        </thead>
        <tbody>
          {(essential?.cookies ?? []).map((cookie) => (
            <tr key={cookie.name}>
              <td>
                <code>{cookie.name}</code>
              </td>
              <td>{cookie.purpose}</td>
              <td>{cookie.lifetime}</td>
              <td>
                {cookie.scriptReadable
                  ? "Yes — it carries no credential"
                  : "No — the browser refuses to expose it to JavaScript"}
              </td>
            </tr>
          ))}
        </tbody>
      </table>
      <p>
        The three session cookies live in the domain that served the page. If this site and the
        product application are deployed under a common parent domain, the operator may set a
        shared cookie domain so that signing in here also signs you in there; when that is not
        configured the cookies stay host-only and the two are signed in separately.
      </p>

      <h2 id="what-we-do-not-set">What it does not set</h2>
      <p>
        There is no analytics service, no tag manager, no advertising network, no session-replay
        tool and no third-party embed, with one exception: the map on the contact page is not loaded
        until you press its button. Loading it connects your browser to Google Maps, which may set its
        own cookies; those are Google&rsquo;s, they are not set by this site, and they are not set at all if you never load
        the map. Apart from that, the site loads its fonts and images from its own origin, and
        its only runtime dependencies are the web framework and the framework's own view library —
        there is no vendor script in the page. You can confirm all of it from the network panel of
        your browser's developer tools; nothing here asks you to take our word for it.
      </p>

      <h2 id="your-choice">Your choice</h2>
      <p>
        There is nothing optional on this site today. Every cookie above is strictly necessary —
        take them away and signing in stops working — which is why the notice offers a choice that
        currently changes nothing, and says so instead of implying otherwise.
      </p>
      <p>
        It is still a real choice, recorded and honoured: the moment a non-essential cookie exists
        it will be listed in the{" "}
        {optionalCount === 0 ? (
          <>category reserved for it</>
        ) : (
          <>{optionalCount === 1 ? "category" : "categories"} below</>
        )}
        , and it will not be set unless you have allowed it.
      </p>
      <CookiePreferences />

      <h2 id="browser-storage">Storage in your browser</h2>
      <p>
        This site writes nothing to <code>localStorage</code> or <code>sessionStorage</code>. The
        product application does keep some of your own settings and a few one-time notices there —
        never a credential — and{" "}
        <a href={`${APP_URL}/cookies`}>the application&rsquo;s own cookie notice</a> lists them,
        because that is the origin that writes them.
      </p>

      <h2 id="managing">Managing them yourself</h2>
      <ul>
        <li>Signing out clears all three session cookies immediately.</li>
        <li>
          Your browser&rsquo;s own settings will show you every cookie set for this site and let you
          delete any of them. Deleting the session cookies signs you out; deleting the consent
          record brings the notice back on your next page load.
        </li>
        <li>
          Blocking cookies entirely will stop you from signing in. They are the mechanism by which a
          session exists, not an add-on, so there is no version of this site that works without
          them.
        </li>
      </ul>

      <h2 id="contact">Contact</h2>
      <p>
        Questions about this notice, or about anything the site stores: <Fact name="privacyEmail" />
        . If the instance you are using is operated by your own organization, its administrator can
        answer for any change it has made to what is stored.
      </p>
    </DocPage>
  );
}
