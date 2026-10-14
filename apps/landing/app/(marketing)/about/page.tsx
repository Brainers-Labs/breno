import type { Metadata } from "next";

import DocPage, { type DocSection } from "@/components/marketing/doc-page";
import { Fact } from "@/components/marketing/legal-facts";

export const metadata: Metadata = {
  title: "About",
  description:
    "Breno is an intelligence layer: it keeps what an organization knows, keeps it connected to where it came from, and makes sure it can leave. What it is, what it is not, and how it is built.",
};

const SECTIONS: DocSection[] = [
  { id: "what", title: "What Breno is" },
  { id: "not", title: "What it is not" },
  { id: "leaving", title: "The part that matters most" },
  { id: "built", title: "How it is built" },
  { id: "now", title: "Where it is now" },
  { id: "who", title: "Who runs this" },
];

/**
 * `/about`.
 *
 * Every claim here is one the repository can be held to. The portability
 * section names the actual export format and its real contents; the "how it is
 * built" section states rules from `docs/ENGINEERING_PRINCIPLES.md` and
 * `AGENTS.md` that the code enforces rather than aspires to; the "where it is
 * now" section says plainly that the product is early and that one of its own
 * scale tests is currently red.
 *
 * What it deliberately does not have is a team, a founding story or an office.
 * There is none of that in the repository, and a page that invented one would
 * be the first lie on a site whose whole argument is that it does not tell them.
 * The operator of the instance fills that in — see `lib/legal.ts`.
 */
export default function AboutPage() {
  return (
    <DocPage
      label="About"
      title="Breno is an intelligence layer for what an organization knows."
      mobileTitle="An intelligence layer for what an organization knows."
      lede="Not a place to write things down, and not a search box over a folder. Breno keeps the material an organization produces, keeps it tied to where it came from, and treats being able to leave as a feature rather than a concession."
      sections={SECTIONS}
    >
      <h2 id="what">What Breno is</h2>
      <p>
        Every organization already knows a great deal. It is in documents, in meeting notes, in
        decisions that were argued out once and then half-remembered, in the reasoning that
        connected two things a year apart. Most of it is not lost so much as unreachable — present
        in the building, absent at the moment somebody needs it.
      </p>
      <p>
        Breno is the layer that holds it. It brings material in — uploads, notes, links, and the
        sources you connect — and keeps it together with its provenance: which document a passage
        came from, who wrote it, when, and what else it relates to. Retrieval returns passages
        rather than answers-only, so the thing you are told can be checked against the thing it came
        from.
      </p>
      <p>
        The scope, stated as the product states it internally: <strong>capture, preserve, organize,
        retrieve, understand, export and carry knowledge across tools</strong>, with a target of a
        thousand connected sources.
      </p>

      <h2 id="not">What it is not</h2>
      <ul>
        <li>
          <strong>Not a chatbot.</strong> Asking a question is one way in. The point of the system is
          what it holds, not the conversation in front of it.
        </li>
        <li>
          <strong>Not a notes app with a search box bolted on.</strong> A folder of files does not
          know what a decision was, which document superseded it, or that the two are related.
        </li>
        <li>
          <strong>Not a black box.</strong> Answers are assembled from retrieved passages that carry
          their citations, and the system is built to refuse rather than guess when the evidence is
          not there. Where it cannot support a claim, it says so.
        </li>
        <li>
          <strong>Not a lock-in.</strong> See below — this is the part worth reading.
        </li>
      </ul>

      <h2 id="leaving">The part that matters most</h2>
      <p>
        A memory system is only useful if using it does not cost you the thing it is holding. So the
        ability to leave is not a settings-page afterthought here; it is one of the two things the
        product is being built around.
      </p>
      <p>
        Export produces a single archive, and the archive is documented: a{" "}
        <code>bundle.json</code> with the items, their metadata and their relationships; a{" "}
        <code>markdown/</code> directory of the full text of every item and its superseded versions;
        a <code>files/</code> directory holding your original uploads byte for byte;{" "}
        <code>memory/</code>, <code>decisions/</code> and <code>graph/</code>; and a{" "}
        <code>checksums.sha256</code> so you can verify you got all of it. Markdown and plain files,
        because the point of an export is that it outlives the product.
      </p>
      <p>
        It goes both ways. The same archive can be read back in, so a workspace can be moved between
        instances, and the round trip is a test rather than a hope. Import also reads an Obsidian or
        plain Markdown vault and a Notion export, auto-detecting which it has been given.
      </p>
      <p>
        Deletion is the same shape as export: self-service, no request form and nobody to ask. You
        can delete an item, or your whole account, from inside the product.
      </p>

      <h2 id="built">How it is built</h2>
      <p>
        A few rules the code enforces, because they are the ones that decide whether a memory layer
        can be trusted:
      </p>
      <ul>
        <li>
          <strong>Every read goes through one access rule, and every write through one write
          rule.</strong> Not a check per feature — one shared rule, in one place, that every path
          must pass through.
        </li>
        <li>
          <strong>Tenancy is enforced by the database, not only by the application.</strong> A query
          that forgot to scope itself to a workspace still cannot return another workspace&rsquo;s
          rows.
        </li>
        <li>
          <strong>Authorization never depends on a language model.</strong> Who may read what is
          decided by rules, not by a model&rsquo;s judgement.
        </li>
        <li>
          <strong>No fake functionality.</strong> Every control works end to end or does not exist.
          A missing credential produces an honest refusal, never a plausible-looking success.
        </li>
        <li>
          <strong>It can be run by you.</strong> Breno is software you can operate on your own
          infrastructure, with a model running on your own hardware if you want one. An instance you
          run sends nothing anywhere you have not configured.
        </li>
      </ul>
      <p>
        There is a public API and a Model Context Protocol server, so the same knowledge can be
        reached from the tools you already work in rather than only from this product&rsquo;s
        interface — search, fetch, capture and export, over the same access rule that governs the
        interface itself.
      </p>

      <h2 id="now">Where it is now</h2>
      <p>
        <strong>Breno is early.</strong> The core of it works end to end and is exercised by tests
        that run against real infrastructure — a real upload that becomes searchable, a real export
        downloaded and inspected, account deletion proved by the sign-in stopping. But the honest
        account of any system this young includes the parts that are not finished, and this one has
        a real example: the load test that runs a thousand connected sources at once was executed,
        and it <strong>failed its latency budget</strong> — throughput held, scheduling lag did not.
        That is recorded rather than rounded off, and it is why the number above is written as a
        target.
      </p>
      <p>
        <a href="/changelog">The changelog</a> is the detailed version, including the parts that did
        not go well. It is the page to read if you want to know what you are actually getting.
      </p>

      <h2 id="who">Who runs this</h2>
      <p>
        This instance is operated by <Fact name="entity" />, of <Fact name="address" />. Breno can
        also be self-hosted, in which case the operator is whoever runs it and the responsibility
        for your data is theirs.
      </p>
      <p>
        How to reach a person is on <a href="/contact">the contact page</a>, and what is done with
        your data is in the <a href="/privacy">privacy notice</a>.
      </p>
    </DocPage>
  );
}
