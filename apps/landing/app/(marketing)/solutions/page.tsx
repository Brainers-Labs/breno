import type { Metadata } from "next";

import { CardFx } from "@/components/landing/CardFx";
import { AskPreview } from "@/components/landing/screens/AskPreview";
import { DecisionsPreview } from "@/components/landing/screens/DecisionsPreview";
import { MeetingsPreview } from "@/components/landing/screens/MeetingsPreview";
import { SecurityPreview } from "@/components/landing/security/SecurityPreview";
import { ExportTree } from "@/components/landing/trust/ExportTree";
import { SolutionCards, type SolutionCard } from "@/components/solutions/SolutionCards";
import { HeroStage } from "@/components/solutions/HeroStage";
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
 * Organised by how a team uses what it knows, not by industry: every card and
 * every screen here is a real part of the product, drawn with sample data (the
 * screens are the same copies the home page uses). There are no customer names,
 * quotes or logos, because there are no customers to quote yet; the logos shown
 * are the apps Breno brings knowledge in from today (see the home page's
 * connector section and `integrations/sync.go`). Nothing claims a certification,
 * an industry fit or a deployment model that the repository does not back.
 *
 * The look follows the pattern of an enterprise solutions page (a hero with a
 * gradient ribbon behind floating product cards, a row of use-case cards each
 * with an accent bar, then feature rows whose product screen bleeds off the
 * card) in this site's own tokens and gradient.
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

const Chip = ({ children }: { children: React.ReactNode }) => <span className="sl-chip">{children}</span>;

const Arrow = () => (
  <svg viewBox="0 0 16 16" width="12" height="12" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
    <path d="m6 3 5 5-5 5" />
  </svg>
);

export default function SolutionsPage() {
  return (
    <div className="sl" data-motion="pre">
      <CardFx />
      <SolutionsMotion />
      {/* without script nothing is hidden waiting for an arrival that will not come */}
      <noscript>
        <style>{".sl [data-rv]{opacity:1!important;transform:none!important;clip-path:none!important;translate:none!important}.sl .sl-title__line>span{transform:none!important}"}</style>
      </noscript>

      {/* ---- hero: the title, and a ribbon of gradient behind floating product cards ---- */}
      <section className="sl-hero">
        <div className="sl-hero__copy">
          <p className="sl-eyebrow" data-rv="up">Solutions</p>
          <h1 className="sl-title" aria-label="Built around how teams use what they know." data-rv="lines">
            <span className="sl-title__line" aria-hidden="true"><span>Built around how teams</span></span>
            <span className="sl-title__line" aria-hidden="true"><span>use what they know.</span></span>
          </h1>
          <p className="sl-lede" data-rv="up" style={{ "--d": "0.25s" } as React.CSSProperties}>
            One memory for the material an organization produces, kept tied to where it came from.
            Here is what that looks like for the people who rely on it, shown on the real screens.
          </p>
          <div className="sl-actions" data-rv="up" style={{ "--d": "0.4s" } as React.CSSProperties}>
            <a className="sl-btn sl-btn--primary" href={`${APP_URL}/register`}>
              Create your account <Arrow />
            </a>
            <a className="sl-btn sl-btn--link" href="/contact">
              Contact us <Arrow />
            </a>
          </div>
        </div>

        <HeroStage />
      </section>

      {/* ---- use-case cards ---- */}
      <section className="sl-band sl-band--tint">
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

      {/* ---- feature cards: one bento, a step each, the product screen rising from the bottom edge ---- */}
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
            <article className="sl-feat sl-feat--7" data-theme="dark" data-rv="row" id="answers">
              <div className="sl-feat__copy" data-rv-group>
                <div className="sl-feat__top" data-rv="up" data-rv-item>
                  <span className="sl-feat__num">01</span>
                  <span className="sl-feat__chips"><Chip>Ask</Chip><Chip>Citations</Chip></span>
                </div>
                <h3 data-rv="up" data-rv-item>Answer with the source attached</h3>
                <p data-rv="up" data-rv-item>Ask in plain language. The answer is built from your own material, carries numbered citations, and says so when the evidence is not there.</p>
              </div>
              <div className="sl-feat__shot"><div className="sl-shot"><AskPreview /></div></div>
            </article>

            <article className="sl-feat sl-feat--5" data-theme="light" data-rv="row" id="decisions">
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

            <article className="sl-feat sl-feat--5" data-theme="light" data-rv="row" id="meetings">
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

            <article className="sl-feat sl-feat--7" data-theme="dark" data-rv="row" id="control">
              <div className="sl-feat__copy" data-rv-group>
                <div className="sl-feat__top" data-rv="up" data-rv-item>
                  <span className="sl-feat__num">04</span>
                  <span className="sl-feat__chips"><Chip>Access</Chip><Chip>Audit log</Chip></span>
                </div>
                <h3 data-rv="up" data-rv-item>Control who sees what, and prove it</h3>
                <p data-rv="up" data-rv-item>One rule governs every read, and no model decides access. The audit trail is enforced by the database, which refuses edits and deletes.</p>
              </div>
              <div className="sl-feat__shot"><div className="sl-shot"><SecurityPreview /></div></div>
            </article>

            <article className="sl-feat sl-feat--12" data-theme="light" data-rv="row" id="portable">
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

          <div className="sl-reads">
            <a className="sl-tile" href="/changelog" data-rv="up">
              <span className="sl-tile__art sl-tile__art--a" aria-hidden="true" />
              <span className="sl-tile__kind">Changelog</span>
              <span className="sl-tile__title">What has shipped, including what did not go to plan.</span>
              <span className="sl-more">Read it <Arrow /></span>
            </a>
            <a className="sl-tile" href="/about#built" data-rv="up" style={{ "--d": "0.12s" } as React.CSSProperties}>
              <span className="sl-tile__art sl-tile__art--b" aria-hidden="true" />
              <span className="sl-tile__kind">How it is built</span>
              <span className="sl-tile__title">The rules the code enforces, from tenancy to access.</span>
              <span className="sl-more">Read it <Arrow /></span>
            </a>
            <a className="sl-tile" href="/pricing" data-rv="up" style={{ "--d": "0.24s" } as React.CSSProperties}>
              <span className="sl-tile__art sl-tile__art--c" aria-hidden="true" />
              <span className="sl-tile__kind">Pricing</span>
              <span className="sl-tile__title">Pay for what you use. Reading and searching stay free.</span>
              <span className="sl-more">See pricing <Arrow /></span>
            </a>
          </div>
        </div>
      </section>

      {/* ---- closing ---- */}
      <section className="sl-band sl-band--tint sl-end">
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
