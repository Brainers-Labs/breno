import type { Metadata } from "next";

import { ExportTree } from "@/components/landing/trust/ExportTree";
import { AskPreview } from "@/components/landing/screens/AskPreview";
import { DecisionsPreview } from "@/components/landing/screens/DecisionsPreview";
import { MeetingsPreview } from "@/components/landing/screens/MeetingsPreview";
import { SecurityPreview } from "@/components/landing/security/SecurityPreview";
import { SolutionCards, type SolutionCard } from "@/components/solutions/SolutionCards";
import { HeroStage } from "@/components/solutions/HeroStage";
import { Bubbles, type Bubble } from "@/components/solutions/Bubbles";
import { Figures } from "@/components/solutions/Figures";
import { SilkCanvas } from "@/components/solutions/SilkCanvas";
import { SolutionsMotion } from "@/components/solutions/SolutionsMotion";
import { APP_URL, CONTACT_EMAIL } from "@/lib/site";
import "@/components/landing/screens/screens.css";
import "@/components/landing/security/security-preview.css";
import "@/components/solutions/solutions.css";

export const metadata: Metadata = {
  title: "Solutions",
  description:
    "How teams use Breno: answers that cite their sources, decisions kept with their reasoning, meetings turned into a record, access you can prove, and a memory you can take with you.",
};

/**
 * `/solutions`.
 *
 * Organised by how a team uses what it knows, not by industry. Every card and
 * every screen here is a real part of the product, drawn with sample data (and
 * labelled as such). There are no customer names, quotes or logos, because there are no customers to quote yet; the logos shown
 * are the apps Breno brings knowledge in from today (see the home page's
 * connector section and `integrations/sync.go`). Nothing claims a certification,
 * an industry fit or a deployment model that the repository does not back.
 *
 * The look follows the pattern of an enterprise solutions page (a hero with a
 * moving gradient behind a desktop and a phone, a row of use-case cards each with
 * an accent bar, then feature cards whose product screens sit in a well) in this
 * site's own tokens and gradient.
 */
const L = (key: string, name: string, dir = "connectors") => ({ src: `/assets/${dir}/${key}.svg`, name });

const CARDS: SolutionCard[] = [
  {
    title: "Engineering",
    text: "Keep the decisions and the threads behind them. Ask a question and get an answer with numbered citations you can open.",
    href: "#answers",
    logos: [L("github-app", "GitHub"), L("jira", "Jira"), L("linear", "Linear")],
  },
  {
    title: "Operations",
    text: "Meetings become minutes you can search, with the decisions they made recorded alongside.",
    href: "#meetings",
    logos: [L("google-drive", "Google Drive"), L("google-mail", "Gmail"), L("slack", "Slack", "logos")],
  },
  {
    title: "Leadership",
    text: "A record of what was decided, by whom and when, and the graph as it stood on any date.",
    href: "#decisions",
    logos: [L("notion", "Notion"), L("slack", "Slack", "logos"), L("google-drive", "Google Drive")],
  },
  {
    title: "Security and compliance",
    text: "Choose who can find each item. Every change lands in an audit trail that is only ever added to.",
    href: "#control",
    logos: [L("google-drive", "Google Drive"), L("notion", "Notion"), L("jira", "Jira")],
  },
  {
    title: "Knowledge and IT",
    text: "Connect your tools, import from Obsidian or Notion, and take everything with you in an open archive.",
    href: "#portable",
    logos: [L("notion", "Notion"), L("github-app", "GitHub"), L("google-mail", "Gmail")],
  },
];

/* Figures that are true of the product today, each backed by code the site
   already checks: the catalog's size and the apps that sync are verified by
   scripts/check-connectors.mjs, the one read rule by the shared access package,
   and the starter grant by the platform service. */
const FIGURES = [
  { value: "1,000+", label: "apps in the connector catalog" },
  { value: "7", label: "apps bring knowledge in today: GitHub, Slack, Google Drive, Gmail, Notion, Linear and Jira" },
  { value: "100", label: "coins free on every new workspace, with no card" },
];

const B = (src: string, name: string, x: number, y: number, size: number, speed: number): Bubble => ({ src, name, x, y, size, speed });
const BUBBLES: Bubble[] = [
  B("/assets/connectors/github-app.svg", "GitHub", 8, 16, 96, 70),
  B("/assets/logos/slack.svg", "Slack", 24, 58, 120, 40),
  B("/assets/connectors/google-drive.svg", "Google Drive", 40, 12, 84, 90),
  B("/assets/connectors/notion.svg", "Notion", 52, 52, 132, 30),
  B("/assets/connectors/google-mail.svg", "Gmail", 66, 14, 104, 60),
  B("/assets/connectors/linear.svg", "Linear", 80, 56, 88, 80),
  B("/assets/connectors/jira.svg", "Jira", 90, 18, 78, 100),
  B("/assets/connectors/confluence.svg", "Confluence", 14, 70, 72, 110),
  B("/assets/connectors/hubspot.svg", "HubSpot", 60, 80, 70, 50),
];

const HELP = [
  { title: "Read the docs", text: "Guides for connecting sources, asking, exporting and running Breno yourself.", href: "/docs", link: "Open the docs" },
  { title: "Build on it", text: "A REST API, an MCP server and an export format documented member by member.", href: "/developers", link: "For developers" },
  { title: "See the price", text: "Coins instead of seats. Reading and searching stay free.", href: "/pricing", link: "Pricing" },
  { title: "See what shipped", text: "The changelog, including what did not go to plan.", href: "/changelog", link: "Changelog" },
  { title: "Ask us", text: "Questions about your team, security or self-hosting.", href: "/contact", link: "Contact us" },
];

const Chip = ({ children }: { children: React.ReactNode }) => <span className="sl-chip">{children}</span>;

const Arrow = () => (
  <svg viewBox="0 0 16 16" width="12" height="12" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
    <path d="m6 3 5 5-5 5" />
  </svg>
);

export default function SolutionsPage() {
  return (
    <div className="sl" data-motion="pre">
      <SolutionsMotion />
      {/* without script nothing is hidden waiting for an arrival that will not come */}
      <noscript>
        <style>{".sl [data-rv]{opacity:1!important;transform:none!important;clip-path:none!important;translate:none!important}.sl .sl-title__line>span{transform:none!important}"}</style>
      </noscript>

      {/* ---- hero: the silk, four product cards, and the title ---- */}
      <section className="sl-hero" id="top">
        <div className="sl-hero__silk" aria-hidden="true">
          <SilkCanvas mode="silk" />
        </div>
        <div className="sl-hero__copy">
          <h1 className="sl-title sl-title--words" aria-label="Keep. Ask. Carry." data-rv="lines">
            <span className="sl-title__line" aria-hidden="true">
              <span>
                <span className="sl-w" data-w="Keep." style={{ "--k": 0 } as React.CSSProperties}>Keep.</span>{" "}
                <span className="sl-w" data-w="Ask." style={{ "--k": 1 } as React.CSSProperties}>Ask.</span>{" "}
                <span className="sl-w" data-w="Carry." style={{ "--k": 2 } as React.CSSProperties}>Carry.</span>
              </span>
            </span>
          </h1>
          <p className="sl-lede" data-rv="up" style={{ "--d": "0.25s" } as React.CSSProperties}>
            Teams keep what they know in one memory, ask it questions and get answers with their sources,
            and can take all of it with them. Here is how that works.
          </p>
          <div className="sl-actions" data-rv="up" style={{ "--d": "0.4s" } as React.CSSProperties}>
            <a className="sl-btn sl-btn--primary" href={`${APP_URL}/register`}>
              Create your account <Arrow />
            </a>
            <a className="sl-btn sl-btn--link" href="/contact">
              Contact us <Arrow />
            </a>
          </div>
          <a className="sl-promo" href="#teams" data-rv="up" style={{ "--d": "0.55s" } as React.CSSProperties}>
            <span className="sl-promo__tag">Free to try</span>
            <b>100 coins on every new workspace</b>
            <span>No card, no expiry, and reading and searching stay free.</span>
            <span className="sl-promo__go">
              Explore
              <svg viewBox="0 0 16 16" width="12" height="12" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true"><path d="M8 3v10m0 0 4-4m-4 4L4 9" /></svg>
            </span>
          </a>
        </div>

        <HeroStage />
      </section>

      {/* ---- use-case cards ---- */}
      <section className="sl-band sl-band--tint" id="teams">
        <i className="sl-sep" aria-hidden="true" data-rv="rule" />
        <div className="sl-wrap">
          <div className="sl-head">
            <div>
              <h2 className="sl-h2" data-rv="up">Built around how your team works</h2>
              <p className="sl-sub" data-rv="up" style={{ "--d": "0.1s" } as React.CSSProperties}>
                The same memory, used five ways. Pick the one that sounds like your day.
              </p>
            </div>
          </div>
          <SolutionCards cards={CARDS} />
        </div>
      </section>

      {/* ---- feature cards: one bento, a step each ---- */}
      <section className="sl-band">
        <div className="sl-wrap">
          <div className="sl-head">
            <div>
              <h2 className="sl-h2" data-rv="up">From scattered to answered</h2>
              <p className="sl-sub" data-rv="up" style={{ "--d": "0.1s" } as React.CSSProperties}>
                Five steps, each a real screen drawn with sample data.
              </p>
            </div>
          </div>

          <div className="sl-feats">
            <article data-scrub className="sl-feat sl-feat--7" data-theme="light" data-rv="row" id="answers">
              <div className="sl-feat__copy" data-rv-group>
                <div className="sl-feat__top" data-rv="up" data-rv-item>
                  <span className="sl-feat__num">01</span>
                  <span className="sl-feat__chips"><Chip>Ask</Chip><Chip>Citations</Chip></span>
                </div>
                <h3 data-rv="up" data-rv-item>Answer with the source attached</h3>
                <p data-rv="up" data-rv-item>Ask in plain language. The answer is built from your own material, carries numbered citations, and says so when the evidence is not there.</p>
              </div>
              <div className="sl-feat__shot"><div className="sl-shot" data-theme="dark"><AskPreview mode="dark" /></div></div>
            </article>

            <article data-scrub className="sl-feat sl-feat--5" data-theme="light" data-rv="row" id="decisions">
              <div className="sl-feat__copy" data-rv-group>
                <div className="sl-feat__top" data-rv="up" data-rv-item>
                  <span className="sl-feat__num">02</span>
                  <span className="sl-feat__chips"><Chip>Decisions</Chip><Chip>Time travel</Chip></span>
                </div>
                <h3 data-rv="up" data-rv-item>Keep the decisions, not just the documents</h3>
                <p data-rv="up" data-rv-item>Who decided, when, and what it rested on. Read the graph as it stood on a date to see what was known at the time.</p>
              </div>
              <div className="sl-feat__shot"><div className="sl-shot"><DecisionsPreview /></div></div>
            </article>

            <article data-scrub className="sl-feat sl-feat--5" data-theme="light" data-rv="row" id="meetings">
              <div className="sl-feat__copy" data-rv-group>
                <div className="sl-feat__top" data-rv="up" data-rv-item>
                  <span className="sl-feat__num">03</span>
                  <span className="sl-feat__chips"><Chip>Meeting minutes</Chip></span>
                </div>
                <h3 data-rv="up" data-rv-item>Turn meetings into a record</h3>
                <p data-rv="up" data-rv-item>Minutes land in the same memory as everything else, searchable and tied to the decisions they produced.</p>
              </div>
              <div className="sl-feat__shot"><div className="sl-shot"><MeetingsPreview /></div></div>
            </article>

            <article data-scrub className="sl-feat sl-feat--7" data-theme="light" data-rv="row" id="control">
              <div className="sl-feat__copy" data-rv-group>
                <div className="sl-feat__top" data-rv="up" data-rv-item>
                  <span className="sl-feat__num">04</span>
                  <span className="sl-feat__chips"><Chip>Access</Chip><Chip>Audit log</Chip></span>
                </div>
                <h3 data-rv="up" data-rv-item>Control who sees what, and prove it</h3>
                <p data-rv="up" data-rv-item>One rule governs every read, and no model decides access. The audit trail is enforced by the database, which refuses edits and deletes.</p>
              </div>
              <div className="sl-feat__shot"><div className="sl-shot" data-theme="dark"><SecurityPreview mode="dark" /></div></div>
            </article>

            <article data-scrub className="sl-feat sl-feat--12" data-theme="light" data-rv="row" id="portable">
              <div className="sl-feat__copy" data-rv-group>
                <div className="sl-feat__top" data-rv="up" data-rv-item>
                  <span className="sl-feat__num">05</span>
                  <span className="sl-feat__chips"><Chip>Export</Chip><Chip>Import</Chip></span>
                </div>
                <h3 data-rv="up" data-rv-item>Take it with you</h3>
                <p data-rv="up" data-rv-item>Export everything as Markdown with your original files and a checksum, or as a bundle another workspace can import. Obsidian, Notion and Markdown can come in.</p>
              </div>
              <div className="sl-feat__shot sl-feat__shot--tree">
                <div className="sl-shot sl-shot--tree" data-theme="dark"><ExportTree /></div>
              </div>
            </article>
          </div>

        </div>
      </section>

      {/* ---- figures: one number at a time, over the rolling dune ---- */}
      <section className="sl-figures" id="figures" aria-label="Figures">
        <Figures items={FIGURES} />
      </section>

      {/* ---- tools: round tiles drifting at their own speeds ---- */}
      <section className="sl-band sl-tools" id="tools">
        <div className="sl-wrap sl-tools__grid">
          <div className="sl-tools__copy">
            <h2 className="sl-h2" data-rv="up">Start from the tools you already use</h2>
            <p className="sl-sub" data-rv="up" style={{ "--d": "0.1s" } as React.CSSProperties}>
              Seven apps bring their knowledge in today, and the catalog holds more than a thousand. Whatever comes
              in keeps a link back to where it came from.
            </p>
            <div className="sl-actions" data-rv="up" style={{ "--d": "0.2s" } as React.CSSProperties}>
              <a className="sl-btn sl-btn--link" href="/products/sources">
                How sources work <Arrow />
              </a>
            </div>
          </div>
          <Bubbles items={BUBBLES} />
        </div>
      </section>

      {/* ---- where next ---- */}
      <section className="sl-band sl-band--tint" id="help">
        <i className="sl-sep" aria-hidden="true" data-rv="rule" />
        <div className="sl-wrap">
          <h2 className="sl-h2" data-rv="up">Where to go next</h2>
          <ul className="sl-help" data-rv-group>
            {HELP.map((h) => (
              <li key={h.title} data-rv="up" data-rv-item>
                <span className="sl-help__bar" aria-hidden="true" />
                <h3>{h.title}</h3>
                <p>{h.text}</p>
                <a className="sl-more" href={h.href}>
                  {h.link} <Arrow />
                </a>
              </li>
            ))}
          </ul>
        </div>
      </section>

      {/* ---- closing ---- */}
      <section className="sl-band sl-end" id="start">
        <i className="sl-sep" aria-hidden="true" data-rv="rule" />
        <div className="sl-wrap">
          <h2 className="sl-h2" data-rv="up">Ready to start?</h2>
          <p className="sl-sub" data-rv="up" style={{ "--d": "0.1s" } as React.CSSProperties}>
            Create an account and put your first documents in, or write to <a href={`mailto:${CONTACT_EMAIL}`}>{CONTACT_EMAIL}</a>.
          </p>
          <div className="sl-actions" data-rv="up" style={{ "--d": "0.2s" } as React.CSSProperties}>
            <a className="sl-btn sl-btn--primary" href={`${APP_URL}/register`}>
              Create your account <Arrow />
            </a>
            <a className="sl-btn sl-btn--link" href="/contact">
              Contact us <Arrow />
            </a>
          </div>
        </div>
      </section>
    </div>
  );
}
