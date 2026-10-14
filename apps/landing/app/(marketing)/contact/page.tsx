import type { Metadata } from "next";

import DocPage, { type DocSection } from "@/components/marketing/doc-page";
import { Fact } from "@/components/marketing/legal-facts";

export const metadata: Metadata = {
  title: "Contact",
  description:
    "How to reach a person about Breno: sales, support, data-protection requests and security reports, and what to include so the first reply is a useful one.",
};

const SECTIONS: DocSection[] = [
  { id: "sales", title: "Deciding whether to use it" },
  { id: "support", title: "Something is not working" },
  { id: "data", title: "It is about your data" },
  { id: "security", title: "You found a security problem" },
  { id: "why-no-form", title: "Why there is no form" },
];

/**
 * `/contact`.
 *
 * There is deliberately no contact form on this page.
 *
 * A form needs somewhere to send what it collects, and this site has no such
 * endpoint — nothing behind a form here would do anything but appease the
 * person filling it in. AGENTS.md §3 is explicit that a control which does not
 * work end to end must not exist, and a "Send" button that silently drops a
 * message is the clearest possible case of it. When there is a real inbox
 * behind an endpoint, the form can be added; until then the page routes people
 * to addresses that a human actually reads.
 *
 * The addresses themselves are operator-supplied (`lib/legal.ts`) and render as
 * a visible marker while they are outstanding, for the same reason: an address
 * nobody monitors is worse than an obvious gap.
 */
export default function ContactPage() {
  return (
    <DocPage
      label="Contact"
      title={["Reaching", "a person."]}
      lede="This page has no form, on purpose — see the note at the end. What it has is the routing: who to write to for what, and what to put in the message so the first reply is a useful one."
      sections={SECTIONS}
    >
      <h2 id="sales">If you are deciding whether to use it</h2>
      <p>
        The fastest answer is not an email. Create a workspace — you do not need a card, and a new
        workspace is granted 100 coins to spend — put a few real documents in, and ask it something
        you already know the answer to. That tells you more in twenty minutes than a call will.
      </p>
      <p>
        If you want to talk to somebody first, <Fact name="legalEmail" /> reaches the people who
        decide what gets built. Say what you are trying to keep, roughly how much of it there is, and
        where it lives today.
      </p>

      <h2 id="support">If something is not working</h2>
      <p>
        Write to <Fact name="legalEmail" /> with what you did, what you expected and what happened
        instead. If the product showed you an error, the exact wording helps more than a description
        of it. If it is about a particular item or workspace, name it.
      </p>
      <p>
        If your organization runs the instance you are using, start with your workspace
        administrator — they operate the system you are on and can see things that are not visible
        from outside it.
      </p>

      <h2 id="data">If it is about your data</h2>
      <p>
        Requests to see, correct, export, restrict or erase your personal data go to{" "}
        <Fact name="privacyEmail" />, and are answered within the 30 days the Nigeria Data
        Protection Act 2023 allows. Say which right you are exercising and which workspace or
        account it concerns.
      </p>
      <p>
        Two of those you do not need to ask for. Export and deletion are self-service inside the
        product, and the <a href="/privacy">privacy notice</a> sets out the rest, including how to
        complain to the regulator if the answer you get is not good enough.
      </p>

      <h2 id="security">If you have found a security problem</h2>
      <p>
        Write to <Fact name="privacyEmail" /> and mark the subject as a security report. Say what
        you found, how to reproduce it, and what an attacker could do with it. Do not test it
        against an instance you do not own or have written permission to test, and do not access
        data that is not yours while demonstrating it — a report that respects that is one we can
        act on quickly, and one that does not is a problem in itself.
      </p>

      <h2 id="why-no-form">Why there is no form here</h2>
      <p>
        Because there is nothing behind one yet. A form needs a place to send what it collects, and
        this site does not have one — so a message typed into a box on this page would be accepted,
        acknowledged and then quietly dropped somewhere no person would ever read it. That is worse
        than having no form, and it is the specific failure this project does not allow: a control
        either works end to end or it does not exist.
      </p>
      <p>
        When there is a real inbox behind an endpoint, the form will be here. Until then an address
        that a human reads is the honest version of this page.
      </p>
    </DocPage>
  );
}
