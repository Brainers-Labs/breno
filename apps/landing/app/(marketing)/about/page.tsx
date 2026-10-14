import type { Metadata } from "next";

import DocPage from "@/components/marketing/doc-page";
import { Fact } from "@/components/marketing/legal-facts";
import { ExportTree } from "@/components/landing/trust/ExportTree";
import { CardFx } from "@/components/landing/CardFx";
import "@/components/marketing/about.css";

export const metadata: Metadata = {
  title: "About",
  description:
    "Breno is an intelligence layer: it keeps what an organization knows, keeps it connected to where it came from, and makes sure it can leave. What it is, what it is not, and how it is built.",
};

/**
 * `/about`.
 *
 * Every claim here is one the repository can be held to. The portability card
 * shows the real export layout (the same explorer as the home page's Security
 * section); "how it is built" states rules from `docs/ENGINEERING_PRINCIPLES.md`
 * and `AGENTS.md` that the code enforces rather than aspires to; "where it is
 * now" says plainly that the product is early and gives the numbers from the one
 * scale test that is currently red (`docs/baselines/1000-connections.md`).
 *
 * What it deliberately does not have is a team, a founding story or an office.
 * There is none of that in the repository, and a page that invented one would
 * be the first lie on a site whose whole argument is that it does not tell them.
 * The operator of the instance fills that in — see `lib/legal.ts`.
 *
 * The cards are dark (data-theme="dark") on the light page with one light card
 * at the end of each group, as in the Security section. Rows of cards are
 * grids on a desktop and one swipeable row on a phone
 * (components/marketing/about.css).
 */
const Icon = ({ d }: { d: string }) => (
  <svg
    className="ab-icon"
    viewBox="0 0 24 24"
    fill="none"
    stroke="currentColor"
    strokeWidth="1.6"
    strokeLinecap="round"
    strokeLinejoin="round"
    aria-hidden="true"
  >
    <path d={d} />
  </svg>
);

export default function AboutPage() {
  return (
    <DocPage
      label="About"
      title={["An intelligence layer", "for what you know."]}
      lede="Not a place to write things down, and not a search box over a folder. Breno keeps the material an organization produces, keeps it tied to where it came from, and treats being able to leave as a feature rather than a concession."
      wide="full"
    >
      <div className="ab">
        <CardFx />
        <ul className="ab-facts">
          <li><b>Early</b><span>the core works end to end</span></li>
          <li><b>Open formats</b><span>Markdown and your original files</span></li>
          <li><b>Yours to run</b><span>on your own infrastructure if you want</span></li>
        </ul>

        <h2 id="what">What Breno is</h2>
        <p className="ab-intro">
          Every organization already knows a great deal. It is in documents, in meeting notes, in
          decisions that were argued out once and then half-remembered. Most of it is not lost so
          much as unreachable: present in the building, absent at the moment somebody needs it.
          Breno is the layer that holds it.
        </p>
        <div className="ab-grid ab-grid--3">
          <article className="ab-card" data-theme="dark">
            <Icon d="M12 3v12m0 0-4-4m4 4 4-4M4 17v2a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2v-2" />
            <h3>It keeps</h3>
            <p>Uploads, notes, links and the sources you connect, brought into one place.</p>
          </article>
          <article className="ab-card" data-theme="dark">
            <Icon d="M10 13a5 5 0 0 0 7.07 0l2.83-2.83a5 5 0 0 0-7.07-7.07L11.5 4.4M14 11a5 5 0 0 0-7.07 0L4.1 13.83a5 5 0 0 0 7.07 7.07l1.33-1.3" />
            <h3>It connects</h3>
            <p>
              Every passage keeps its provenance: which document it came from, who wrote it, when,
              and what else it relates to.
            </p>
          </article>
          <article className="ab-card" data-theme="light">
            <Icon d="m21 21-4.35-4.35M11 18a7 7 0 1 0 0-14 7 7 0 0 0 0 14Z" />
            <h3>It retrieves</h3>
            <p>
              Search returns passages, not answers alone, so what you are told can be checked
              against where it came from.
            </p>
          </article>
        </div>
        <div className="ab-scope" aria-label="The scope, as the product states it internally">
          <span>capture</span>
          <span>preserve</span>
          <span>organize</span>
          <span>retrieve</span>
          <span>understand</span>
          <span>export</span>
          <span>carry across tools</span>
          <em>target: a thousand connected sources</em>
        </div>

        <h2 id="not">What it is not</h2>
        <div className="ab-grid ab-grid--4">
          <article className="ab-card ab-not" data-theme="dark">
            <span className="ab-tag">Not</span>
            <h3><s>A chatbot</s></h3>
            <p>
              Asking a question is one way in. The point is what the system holds, not the
              conversation in front of it.
            </p>
          </article>
          <article className="ab-card ab-not" data-theme="dark">
            <span className="ab-tag">Not</span>
            <h3><s>A notes app with a search box</s></h3>
            <p>
              A folder of files does not know what a decision was, which document superseded it, or
              that the two are related.
            </p>
          </article>
          <article className="ab-card ab-not" data-theme="dark">
            <span className="ab-tag">Not</span>
            <h3><s>A black box</s></h3>
            <p>
              Answers are built from retrieved passages that carry their citations. Where the
              evidence is not there, it says so instead of guessing.
            </p>
          </article>
          <article className="ab-card ab-not" data-theme="light">
            <span className="ab-tag">Not</span>
            <h3><s>A lock-in</s></h3>
            <p>This is the part worth reading. See the next section.</p>
          </article>
        </div>

        <h2 id="leaving">The part that matters most</h2>
        <p className="ab-intro">
          A memory system is only useful if using it does not cost you the thing it is holding. So
          the ability to leave is not a settings-page afterthought; it is one of the two things the
          product is being built around.
        </p>
        <div className="ab-grid ab-grid--wide">
          <article className="ab-card ab-card--archive" data-theme="dark">
            <ExportTree />
            <div>
              <span className="ab-tag">Export</span>
              <h3>One archive, and it is documented</h3>
              <p>
                Items with their metadata and relationships, the full text of every item and its
                superseded versions as Markdown, your original uploads byte for byte, and a
                checksum file so you can verify you got all of it. It is meant to outlive the
                product.
              </p>
            </div>
          </article>
          <div className="ab-stack">
            <article className="ab-card" data-theme="dark">
              <span className="ab-tag">Import</span>
              <h3>It goes both ways</h3>
              <p>
                The same archive can be read back in, so a workspace can move between instances;
                the round trip is a test rather than a hope. Import also reads an Obsidian or plain
                Markdown vault and a Notion export, auto-detecting which it has been given.
              </p>
            </article>
            <article className="ab-card" data-theme="light">
              <span className="ab-tag">Delete</span>
              <h3>Self-service, same shape</h3>
              <p>
                No request form and nobody to ask. Delete an item, or your whole account, from
                inside the product.
              </p>
            </article>
          </div>
        </div>

        <h2 id="built">How it is built</h2>
        <p className="ab-intro">
          A few rules the code enforces, because they decide whether a memory layer can be trusted.
        </p>
        <div className="ab-grid ab-grid--5">
          <article className="ab-card" data-theme="dark">
            <span className="ab-num">01</span>
            <h3>One rule for every read and write</h3>
            <p>
              Not a check per feature: one shared rule, in one place, that every path must pass
              through.
            </p>
          </article>
          <article className="ab-card" data-theme="dark">
            <span className="ab-num">02</span>
            <h3>Tenancy is the database&rsquo;s job</h3>
            <p>
              A query that forgot to scope itself to a workspace still cannot return another
              workspace&rsquo;s rows.
            </p>
          </article>
          <article className="ab-card" data-theme="dark">
            <span className="ab-num">03</span>
            <h3>No model decides access</h3>
            <p>Who may read what is decided by rules, not by a language model&rsquo;s judgement.</p>
          </article>
          <article className="ab-card" data-theme="dark">
            <span className="ab-num">04</span>
            <h3>No fake functionality</h3>
            <p>
              Every control works end to end or does not exist. A missing credential is an honest
              refusal, never a plausible-looking success.
            </p>
          </article>
          <article className="ab-card" data-theme="light">
            <span className="ab-num">05</span>
            <h3>You can run it</h3>
            <p>
              Operate it on your own infrastructure, with a model on your own hardware if you want
              one. An instance you run sends nothing you have not configured.
            </p>
          </article>
        </div>
        <p className="ab-intro" style={{ marginTop: 20 }}>
          There is a public API and a Model Context Protocol server, so the same knowledge can be
          reached from the tools you already work in: search, fetch, capture and export, over the
          same access rule that governs the interface itself.
        </p>

        <h2 id="now">Where it is now</h2>
        <div className="ab-grid ab-grid--now">
          <article className="ab-card" data-theme="dark">
            <span className="ab-tag">Works today</span>
            <h3>Early, and it works end to end</h3>
            <p>
              Tests run against real infrastructure: a real upload that becomes searchable, a real
              export downloaded and inspected, account deletion proved by the sign-in stopping.
            </p>
          </article>
          <article className="ab-card" data-theme="light">
            <span className="ab-tag">Not yet</span>
            <div className="ab-stat">
              <b>327.66&nbsp;s</b>
              <span>against a 300&nbsp;s budget</span>
            </div>
            <p>
              The load test with a thousand connected sources{" "}
              <strong>failed its latency budget</strong>: scheduling lag at the 95th percentile ran
              over. Throughput held, and every connection completed all four syncs. That is why a
              thousand is written as a target. The <a href="/changelog">changelog</a> has the
              detail, including the parts that did not go well.
            </p>
          </article>
        </div>

        <h2 id="who">Who runs this</h2>
        <div className="ab-grid ab-grid--now">
          <article className="ab-card" data-theme="dark">
            <span className="ab-tag">This instance</span>
            <p className="ab-people">
              Operated by <Fact name="entity" />, of <Fact name="address" />. Breno can also be
              self-hosted, in which case the operator is whoever runs it and the responsibility for
              your data is theirs.
            </p>
          </article>
          <article className="ab-card" data-theme="light">
            <span className="ab-tag">Reach a person</span>
            <p>
              How to reach somebody is on the contact page, and what is done with your data is in
              the privacy notice.
            </p>
            <div className="ab-links">
              <a href="/contact">Contact</a>
              <a href="/privacy">Privacy notice</a>
            </div>
          </article>
        </div>
      </div>
    </DocPage>
  );
}
