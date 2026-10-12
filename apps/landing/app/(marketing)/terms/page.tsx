import type { Metadata } from "next";

import DocPage, { type DocSection } from "@/components/marketing/doc-page";
import { Fact, OperatorNotice } from "@/components/marketing/legal-facts";
import { UPDATED } from "@/lib/legal";

export const metadata: Metadata = {
  title: "Terms",
  description:
    "The terms you agree to when you use Breno: what you own, what you may and may not do, how the coin pricing works, and what happens when you stop using it.",
};

const SECTIONS: DocSection[] = [
  { id: "agreement", title: "This agreement" },
  { id: "who", title: "Who you are contracting with" },
  { id: "account", title: "Your account" },
  { id: "your-content", title: "Your content" },
  { id: "our-content", title: "Our content and the software" },
  { id: "acceptable-use", title: "Acceptable use" },
  { id: "coins", title: "Coins and what they cost" },
  { id: "availability", title: "Availability and early access" },
  { id: "warranties", title: "Warranties and liability" },
  { id: "ending", title: "Ending it" },
  { id: "changes", title: "Changes to these terms" },
  { id: "law", title: "Governing law" },
  { id: "contact", title: "Contact" },
];

export default function TermsPage() {
  return (
    <DocPage
      label="Legal"
      title="Terms of Service"
      lede="What you agree to when you use Breno, what you keep, what we may and may not do with it, and how the coin pricing works. Written to be read, not to be impressive."
      updated={UPDATED}
      sections={SECTIONS}
    >
      <OperatorNotice />

      <h2 id="agreement">This agreement</h2>
      <p>
        These terms are an agreement between you and the party that operates the instance you are
        using. By creating an account, or by using an instance in any other way, you accept them. If
        you do not accept them, do not use the service.
      </p>
      <p>
        Where you accept them on behalf of an organization, you confirm you are entitled to bind
        that organization, and &ldquo;you&rdquo; in the rest of this document means the
        organization.
      </p>

      <h2 id="who">Who you are contracting with</h2>
      <p>
        Breno is software that can be run by anyone, so the answer depends on the instance:
      </p>
      <ul>
        <li>
          <strong>An instance your organization runs.</strong> Your contract is with your own
          organization. The party you deal with is whoever inside it operates the instance, and the
          vendor of the software is not a party to this agreement and receives no content from it.
        </li>
        <li>
          <strong>A hosted instance.</strong> Your contract is with <Fact name="entity" />, of{" "}
          <Fact name="address" />.
        </li>
      </ul>

      <h2 id="account">Your account</h2>
      <ul>
        <li>You need an account to use the product. Give accurate details and keep them current.</li>
        <li>
          Keep your credentials to yourself. You are responsible for what is done through your
          account — so tell the operator promptly if you think somebody else has it.
        </li>
        <li>
          You must be at least 18. The product is a workplace tool and is not designed for, or
          offered to, children.
        </li>
        <li>
          If you sign people up into a workspace, you are responsible for having the right to do
          that, and for what you then let them reach.
        </li>
      </ul>

      <h2 id="your-content">Your content</h2>
      <p>
        <strong>You keep everything you put in.</strong> Breno claims no ownership of your
        documents, notes, connected-source material or the derived data built from them. Nothing in
        this agreement transfers your rights in that content to anyone.
      </p>
      <p>
        You grant the operator of your instance the permission it needs to run the service: to
        store your content, index it, derive embeddings and relationships from it, send the parts
        needed to answer a question to the configured model provider, and show it back to you and to
        the people you have given access to. That permission exists only to operate the service, and
        ends when the content is deleted.
      </p>
      <p>
        Two things you are promising. First, that you have the right to put the content in —
        including anything you have connected from another system, which means you had the authority
        to grant that access. Second, that the content is not unlawful, and not something this
        agreement prohibits under <a href="#acceptable-use">acceptable use</a> below.
      </p>
      <p>
        Your content is not used to train or fine-tune a model, and providers are not permitted to
        do so. See the <a href="/privacy">privacy notice</a> for the full picture of what is stored,
        what leaves an instance and for how long.
      </p>

      <h2 id="our-content">Our content and the software</h2>
      <p>
        The software, the interface, the name, the marks and this site belong to their respective
        owners. You get a licence to use the hosted service for its intended purpose while these
        terms are in force — no more, and nothing exclusive.
      </p>
      <p>
        Where an instance runs software published under an open-source licence, that licence governs
        the software itself and prevails over anything here that conflicts with it. These terms
        govern the service, not the source code.
      </p>
      <p>
        Feedback you send us may be used without restriction or obligation. Do not send us anything
        confidential that you expect to keep confidential.
      </p>

      <h2 id="acceptable-use">Acceptable use</h2>
      <p>Do not use Breno to:</p>
      <ul>
        <li>
          break the law, infringe anyone&rsquo;s rights, or store material you have no right to
          hold;
        </li>
        <li>
          get into an account, workspace or system you have not been given access to, or try to
          circumvent the access rules that decide what you can read and write;
        </li>
        <li>
          put other people&rsquo;s personal data into the service without a lawful basis for doing
          so;
        </li>
        <li>
          probe, scan or overload the service, or work around its rate limits and spending controls;
        </li>
        <li>
          resell the service, or present it as your own, without the operator&rsquo;s written
          agreement;
        </li>
        <li>
          send material designed to extract data from, or disrupt the behaviour of, a model the
          service is configured with.
        </li>
      </ul>
      <p>
        Where the operator finds a breach, it may suspend the account or the workspace. Where it
        reasonably can, it will tell you what the problem is and give you a chance to fix it.
      </p>

      <h2 id="coins">Coins and what they cost</h2>
      <p>
        Breno is not sold by subscription. It is paid for with coins, held in the workspace&rsquo;s
        wallet, and spent on the operations that cost the operator something to run. One coin is one
        US cent.
      </p>
      <table>
        <thead>
          <tr>
            <th>Pack</th>
            <th>Coins</th>
            <th>Price</th>
          </tr>
        </thead>
        <tbody>
          <tr>
            <td>USD, card via Stripe</td>
            <td>500</td>
            <td>US$5</td>
          </tr>
          <tr>
            <td>USD, card via Stripe</td>
            <td>2,000</td>
            <td>US$20</td>
          </tr>
          <tr>
            <td>USD, card via Stripe</td>
            <td>5,000</td>
            <td>US$50</td>
          </tr>
          <tr>
            <td>USD, card via Stripe</td>
            <td>10,000</td>
            <td>US$100</td>
          </tr>
          <tr>
            <td>Naira, via Paystack</td>
            <td>500</td>
            <td>₦4,500 plus 7.5% VAT</td>
          </tr>
          <tr>
            <td>Naira, via Paystack</td>
            <td>2,000</td>
            <td>₦16,000 plus 7.5% VAT</td>
          </tr>
          <tr>
            <td>Naira, via Paystack</td>
            <td>5,000</td>
            <td>₦38,000 plus 7.5% VAT</td>
          </tr>
        </tbody>
      </table>
      <p>
        The two rails exist because card processing for Nigerian cards is unreliable through
        international providers. The Naira packs are priced for Nigeria rather than converted from
        the dollar packs at the exchange rate, which is why they are materially cheaper per coin.
        VAT is added as its own line at checkout and is never folded silently into the sticker
        price.
      </p>
      <p>What the coins are spent on, at the current rate:</p>
      <table>
        <thead>
          <tr>
            <th>Operation</th>
            <th>Cost</th>
          </tr>
        </thead>
        <tbody>
          <tr>
            <td>Reading, searching, and viewing what the workspace already holds</td>
            <td>Free — using what you already own is never charged</td>
          </tr>
          <tr>
            <td>Asking a question in chat</td>
            <td>1 coin, plus model cost above a threshold</td>
          </tr>
          <tr>
            <td>Adding a document</td>
            <td>1 coin per page started</td>
          </tr>
          <tr>
            <td>Anything else that spends a model call</td>
            <td>The model&rsquo;s cost plus a margin, shown before it runs</td>
          </tr>
        </tbody>
      </table>
      <p>
        Three things about this that matter. <strong>A new workspace is granted 100 coins</strong> —
        one dollar&rsquo;s worth — when it is created, with no card and no commitment.{" "}
        <strong>Coins do not expire.</strong> And <strong>a request that cannot be paid for is
        refused before it runs</strong>, so a workspace with an empty wallet never burns a model
        call on something it cannot pay for, and is asked to top up instead.
      </p>
      <p>
        Prices and the rate card can change. A change applies to what you buy or spend after it
        takes effect, never to coins already in the wallet, which keep the value they were bought
        at. Nothing is charged for work that has already been done at the old rate.
      </p>
      <p>
        Coins are a prepaid credit for using the service. They are not a currency, not a deposit,
        and not transferable between workspaces. Purchases are refundable where the law requires it,
        and where coins have not been spent. Write to the contact below.
      </p>

      <h2 id="availability">Availability and early access</h2>
      <p>
        Breno is early, and this section is the honest statement of what that means rather than a
        disclaimer.
      </p>
      <p>
        The service is provided as it is. There is no uptime commitment, no service-level agreement
        and no guaranteed support response time, unless the operator has signed a separate
        agreement with you that says otherwise. Features change, and some are withdrawn. Anything
        described as in development may never ship in the form described, or at all.
      </p>
      <p>
        <strong>Keep your own copy of anything you cannot afford to lose.</strong> The product
        exists so that you can export everything, and the export is complete and self-service — use
        it. Running a memory layer without an export you have actually tested is a choice, and not
        one this agreement makes for you.
      </p>
      <p>
        Where the operator plans to shut a hosted instance down, it will give reasonable notice and
        leave the export working for a period afterwards, so that you can take your data out.
      </p>

      <h2 id="warranties">Warranties and liability</h2>
      <p>
        Beyond what the law does not allow to be excluded, the service is provided without
        warranties of any kind. In particular, nothing here promises that it will be uninterrupted,
        that it will be free of errors, or that an answer it produces will be correct. Breno is a
        memory system: it retrieves what it holds and cites where that came from, and it can be
        wrong. Check anything that matters against the source it cites.
      </p>
      <p>
        To the extent the law permits, the operator is not liable for indirect or consequential
        loss, lost profits, lost business, or the cost of substitute services. Where liability
        cannot be excluded, it is limited to the greater of the amount you paid for the service in
        the twelve months before the claim, or the minimum the law requires.
      </p>
      <p>
        Nothing in this section limits liability for fraud, for death or personal injury caused by
        negligence, or for anything else that cannot lawfully be limited. If you are a consumer,
        your statutory rights are unaffected by anything in these terms.
      </p>

      <h2 id="ending">Ending it</h2>
      <p>
        You can stop using the service at any time, and you can delete your account from the product
        without asking anyone. Deleting your account erases your personal data, and where you are
        the last owner of a workspace, the workspace and its content go with it. Content you shared
        into a workspace stays with the workspace, attributed to nobody, because your leaving should
        not destroy other people&rsquo;s records.
      </p>
      <p>
        The operator may suspend or end your access where these terms are breached, where the law
        requires it, or where continuing would put the service or another customer at risk. Where
        it can, it will give notice and a chance to export first. Unspent coins on an account ended
        for breach are not refunded; on an account ended for any other reason, they are.
      </p>
      <p>
        The sections that by their nature should survive — your content ownership, acceptable use,
        warranties and liability, governing law — survive the end of this agreement.
      </p>

      <h2 id="changes">Changes to these terms</h2>
      <p>
        These terms can change. When a change is material, the date at the top changes and
        workspace administrators are told before it takes effect. Continuing to use the service
        after that means you accept the new terms. If you do not accept them, stop using the service
        and export your data.
      </p>

      <h2 id="law">Governing law</h2>
      <p>
        These terms are governed by the laws of <Fact name="jurisdiction" />, and the courts of{" "}
        <Fact name="jurisdiction" /> have exclusive jurisdiction over any dispute — unless a
        separate written agreement between you and the operator says something different, in which
        case that agreement wins.
      </p>
      <p>
        If any part of these terms turns out to be unenforceable, the rest stands. If the operator
        does not enforce a term on one occasion, that is not a waiver of it.
      </p>

      <h2 id="contact">Contact</h2>
      <p>
        Questions about these terms: <Fact name="legalEmail" />. Questions about data, and requests
        to exercise a right over it, go to the addresses in the{" "}
        <a href="/privacy">privacy notice</a> instead.
      </p>
    </DocPage>
  );
}
