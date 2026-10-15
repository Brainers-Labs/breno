import type { Metadata } from "next";

import DocPage, { type DocSection } from "@/components/marketing/doc-page";
import { Fact, OperatorNotice } from "@/components/marketing/legal-facts";
import { UPDATED } from "@/lib/legal";
import { APP_URL } from "@/lib/site";

export const metadata: Metadata = {
  title: "Privacy",
  description:
    "What Breno collects, why it is allowed to hold it, the one kind of traffic that leaves an instance when you ask a question, how long each record is kept, and how to exercise your rights under the Nigeria Data Protection Act 2023.",
};

const SECTIONS: DocSection[] = [
  { id: "controller", title: "Who is responsible" },
  { id: "this-site", title: "What this site collects" },
  { id: "product", title: "What the product stores" },
  { id: "leaves", title: "What leaves an instance" },
  { id: "lawful-basis", title: "Why we may process it" },
  { id: "retention", title: "How long we keep it" },
  { id: "sharing", title: "Who we share it with" },
  { id: "transfers", title: "Sending data abroad" },
  { id: "rights", title: "Your rights" },
  { id: "security", title: "How it is protected" },
  { id: "children", title: "Children" },
  { id: "changes", title: "Changes to this notice" },
  { id: "complaints", title: "How to complain" },
  { id: "contact", title: "Contact" },
];

/**
 * `/privacy`.
 *
 * Three deliberate choices in what follows.
 *
 * **It separates this site from the product.** They collect different things —
 * the marketing site sets four cookies and runs two forms, the application
 * stores everything you put in it — and a policy that blurred them would be
 * wrong about both.
 *
 * **It states the law it is written under and does not cite section numbers it
 * cannot stand behind.** The Nigeria Data Protection Act 2023 is named, the
 * Commission is named, and the six lawful bases are attributed to section 25,
 * which every source agrees on. The rights are described in full but not
 * numbered: the commentaries disagree with each other about which section gives
 * which right, and a policy that misnumbers a reader's remedy is worse than one
 * that simply tells them what the remedy is.
 *
 * **It describes behaviour, not intentions.** Every retention window and every
 * technical claim below is taken from the code and can be re-checked against it.
 */
export default function PrivacyPage() {
  return (
    <DocPage
      label="Legal"
      title="Privacy Notice"
      lede="Breno is a memory layer: it keeps the material you put into it, together with where that material came from. This notice says what is collected, why it is allowed to be held, the one kind of traffic that leaves an instance when you ask a question, how long each record survives, and how to get your data out or have it deleted."
      updated={UPDATED}
      sections={SECTIONS}
    >
      <OperatorNotice />

      <h2 id="controller">Who is responsible for your data</h2>
      <p>
        Breno is software that can be run by anyone. Who controls the data therefore depends on
        which instance you are using, and the answer is the same for everyone in a workspace:
      </p>
      <ul>
        <li>
          <strong>An instance your organization operates</strong> — on its own servers, or on
          infrastructure it rents. Your organization is the data controller. It decides what is
          stored, who can reach it and how long it is kept, and it is the party to ask about access,
          export and deletion.
        </li>
        <li>
          <strong>An instance operated as a hosted service by <Fact name="entity" /></strong>, of{" "}
          <Fact name="address" />. In the language of the Nigeria Data Protection Act 2023, that
          entity is the data controller for this instance, and this notice is its notice.
        </li>
      </ul>
      <p>
        If you are not sure which applies to you, the administrator of your workspace can tell you.
        The distinction matters, because it decides who you write to in order to exercise a right.
      </p>
      <p>
        <strong>Data Protection Officer.</strong> Where the Act requires the operator to appoint
        one, the officer can be reached at <Fact name="dpo" />. Until that is filled in, write to{" "}
        <Fact name="privacyEmail" /> and say that the message is for the Data Protection Officer.
      </p>

      <h2 id="this-site">What this site collects</h2>
      <p>
        The site you are reading is the marketing site. It collects very little, and most of what it
        does collect is described in the{" "}
        <a href="/cookies">cookie notice</a> rather than repeated here:
      </p>
      <ul>
        <li>
          <strong>Cookies.</strong> Four, all of them strictly necessary — three that hold a
          signed-in session and one that remembers the cookie choice you made. There is no analytics
          cookie, and no third-party cookie unless you load the map on the contact page (see below).
        </li>
        <li>
          <strong>What you type into the sign-up or sign-in form.</strong> Your name, email address
          and password, plus an organization name if you ask for an organization workspace. That
          form posts to this site&rsquo;s own server, which forwards it to the API and never writes
          your password anywhere but the request in flight.
        </li>
        <li>
          <strong>What you type into the contact form.</strong> Your name, email address, an
          organization if you give one, what the message is about, and the message. The form posts to
          this site&rsquo;s own server, which emails it to the contact address through an email
          provider and does not keep a copy of it. It is used to reply to you and for nothing else.
        </li>
        <li>
          <strong>The map on the contact page.</strong> It is not requested until you press
          &ldquo;Load the interactive map&rdquo;. Doing so connects your browser to Google Maps, which
          receives the usual details of a request (your IP address and browser information) and may
          set its own cookies. If you never press the button, nothing is sent to Google.
        </li>
        <li>
          <strong>Server logs.</strong> As on any web service, the server records the requests it
          answers: path, status, timing, the address the request came from, and a trace identifier
          for correlating them. These exist to keep the service up and to investigate abuse.
        </li>
      </ul>
      <p>
        This site writes nothing to <code>localStorage</code> or <code>sessionStorage</code>, runs
        no analytics and no session recording, and loads no third-party script, font or embed other than the
        contact page&rsquo;s map, which you have to ask for. Its
        own runtime dependencies are the web framework and that framework&rsquo;s view library;
        there is no vendor code in the page at all.
      </p>

      <h2 id="product">What the product stores</h2>
      <p>
        Once you have an account, the application stores what it needs to be a memory layer. The
        list is not short, because the product is one that keeps things:
      </p>
      <ul>
        <li>
          <strong>Account details.</strong> Name, email address, workspace membership and role.
          Passwords are stored only as a salted hash. Where you sign in through a provider, the
          identifier that provider returns is stored and your password there is not.
        </li>
        <li>
          <strong>Content you put in.</strong> Documents you upload, notes captured through the API,
          and the derived data built from them: text chunks, embeddings, extracted entities and
          relationships, citations, and the questions you have asked.
        </li>
        <li>
          <strong>Content from sources you connect.</strong> When you connect a source such as
          Slack, GitHub, Notion or Drive, the instance reads what that source makes available to the
          credentials you granted, and keeps a copy with its provenance so the material can be
          searched and cited. You choose the sources. Disconnecting one stops future reads and
          leaves what was already ingested until you delete it.
        </li>
        <li>
          <strong>Connection credentials.</strong> OAuth tokens and API keys for connected sources,
          encrypted at rest. They are used only to read from the source you connected.
        </li>
        <li>
          <strong>Usage records.</strong> Which answers were generated, what they consumed, and
          which model provider served them — needed to know what the instance has spent.
        </li>
        <li>
          <strong>Audit records.</strong> An append-only log of administrative actions such as
          permission changes and deletions, so that those events survive the thing they describe.
        </li>
      </ul>

      <h2 id="leaves">What leaves an instance</h2>
      <p>
        This is the part worth reading closely, and it is the answer to the question people actually
        have: <em>who else sees what I put in?</em>
      </p>
      <p>
        An instance keeps everything on its own infrastructure — documents, embeddings, the graph,
        memory records, audit logs. Exactly one class of traffic leaves it: the text needed to
        answer a question, and the text needed to compute an embedding, are sent to the model
        provider that the operator of that instance has configured.
      </p>
      <ul>
        <li>
          For a search or an answer, the retrieved passages the answer is built from are sent to
          that provider so it can generate the response and cite them.
        </li>
        <li>
          For ingestion, the text of an item is sent to that provider to compute the embedding that
          makes it searchable.
        </li>
        <li>
          Which provider that is — a hosted service, or a model running on the operator&rsquo;s own
          infrastructure — is a configuration decision made by the operator. A self-hosted model
          means nothing leaves at all.
        </li>
      </ul>
      <p>
        Your content is not used to train or fine-tune a model, and providers are not permitted to
        do so. Where a provider is used, material is sent for the purpose of answering that one
        request. If the instance has connectors, it also makes ordinary outbound requests to those
        providers&rsquo; APIs to read the sources you connected — that is the product working, and
        their own terms and privacy notices govern their side of it.
      </p>

      <h2 id="lawful-basis">Why we may process it</h2>
      <p>
        The Nigeria Data Protection Act 2023 permits personal data to be processed only on one of
        six lawful bases, set out in section 25. The bases relied on here are these:
      </p>
      <table>
        <thead>
          <tr>
            <th>What we do</th>
            <th>Why we are allowed to</th>
          </tr>
        </thead>
        <tbody>
          <tr>
            <td>Creating and running your account, and providing the service</td>
            <td>
              Performance of the contract between you and the operator of the instance — using the
              service requires an account, and the account requires these records
            </td>
          </tr>
          <tr>
            <td>Storing and indexing the content you put in</td>
            <td>
              Performance of that contract, and your consent where the content is not needed to run
              the service at all
            </td>
          </tr>
          <tr>
            <td>Sending your content to the configured model provider to answer a question</td>
            <td>
              Performance of the contract — it is how the feature you asked for works. Where an
              instance is configured to use a third-party provider, the operator relies on
              legitimate interests in delivering the service, and you can ask the operator which
              provider it is
            </td>
          </tr>
          <tr>
            <td>Server logs, audit records and security monitoring</td>
            <td>
              Legitimate interests in keeping the service available and detecting misuse, and legal
              obligations where a record must be kept
            </td>
          </tr>
          <tr>
            <td>Reading a message you send through the contact form, and replying</td>
            <td>
              Taking steps at your request before a contract, and legitimate interests in answering
              the people who write to us. The message is used for that and for nothing else
            </td>
          </tr>
          <tr>
            <td>Emails about your account, such as verification and password reset</td>
            <td>Performance of the contract</td>
          </tr>
        </tbody>
      </table>
      <p>
        <strong>Whether you have to provide it.</strong> A name, an email address and a password are
        needed to make an account, because the service cannot be provided to someone who cannot be
        identified; without them you cannot use it. Everything you put into a workspace is your
        choice. Nothing here is collected because a law obliges you to give it.
      </p>
      <p>
        Where a lawful basis is consent, you may withdraw it at any time and the processing stops —
        see <a href="#rights">your rights</a> below. Withdrawing consent does not make unlawful
        anything done before it was withdrawn.
      </p>
      <p>
        Under the Nigeria Data Protection Regulation 2019, whose principles the Act carries
        forward, processing is also bound by the ordinary rules: it must be for a specific and
        lawful purpose, adequate and not excessive for that purpose, accurate, kept no longer than
        necessary, and secured. The rest of this notice is largely an account of how each of those
        is met.
      </p>

      <h2 id="retention">How long we keep it</h2>
      <ul>
        <li>
          <strong>Items you delete</strong> go to the trash and are purged, along with everything
          derived from them, <strong>30 days</strong> later. You can purge an individual item
          immediately instead of waiting.
        </li>
        <li>
          <strong>Sync history</strong> — the record of what each connection fetched and when — is
          kept for <strong>30 days by default</strong>, and the most recent run for each connection
          is always kept.
        </li>
        <li>
          <strong>Finished sync jobs</strong> are kept for <strong>90 days by default</strong>.
        </li>
        <li>
          <strong>Search history, answer traces and memory records</strong> are not swept on a
          timer. They stay until you delete them or delete the workspace, because they are what
          makes an answer reproducible.
        </li>
        <li>
          <strong>Audit records</strong> are kept for the period the operator sets. Their whole
          purpose is to survive the events they describe.
        </li>
        <li>
          A workspace under <strong>legal hold</strong> is exempt from the scheduled purges above
          until the hold is lifted.
        </li>
      </ul>
      <p>
        The two windows marked &ldquo;by default&rdquo; are configuration, not constants: the
        operator of an instance can set them, so an instance you use may keep sync history for
        longer or shorter than this. The 30-day trash window and the exemption for legal hold are
        not configurable.
      </p>
      <p>
        Deleting your account erases your personal data. Where you are the last owner of a
        workspace, the workspace and its content go with it. Content you shared into a workspace
        stays with the workspace, attributed to nobody, because deleting your account should not
        destroy other people&rsquo;s records.
      </p>

      <h2 id="sharing">Who we share it with</h2>
      <p>
        Personal data is not sold, and it is not shared for advertising or for anyone
        else&rsquo;s marketing. Beyond that:
      </p>
      <ul>
        <li>
          <strong>Model providers</strong>, as described under{" "}
          <a href="#leaves">what leaves an instance</a> — only the text needed for the request in
          hand.
        </li>
        <li>
          <strong>Sources you connect</strong>, in the ordinary course of reading from them. You
          chose each one.
        </li>
        <li>
          <strong>Infrastructure providers</strong> the operator uses to run the instance —
          hosting, object storage, database, and an email provider where account email is enabled and for
          delivering what you send through the contact form.
          The operator of your instance can tell you which.
        </li>
        <li>
          <strong>Where the law requires it.</strong> If a competent authority compels disclosure,
          the minimum necessary is disclosed, and the operator will tell you unless it is legally
          barred from doing so.
        </li>
      </ul>
      <p>
        There is no third-party analytics processor, no advertising processor and no data broker in
        that list, because there are none in the product.
      </p>

      <h2 id="transfers">Sending data outside Nigeria</h2>
      <p>
        Everything an instance stores stays wherever that instance was deployed; a hosted instance
        runs in <Fact name="hostingRegion" />. A self-hosted instance does not move anything across
        a border as a result of using Breno.
      </p>
      <p>
        Two things can still cross a border, and both are the operator&rsquo;s decision rather than
        a property of the software. The first is the model provider: if it is a hosted service
        outside Nigeria, the text of your request goes there. The second is a connected source
        whose own infrastructure sits elsewhere. Where that happens, the transfer is made on one of
        the grounds the Act allows — an adequacy finding, or safeguards such as a contract imposing
        the Act&rsquo;s standards on the recipient — and the operator of your instance is the party
        that has to have put them in place. Ask them which provider and which sources are
        configured before you put material in that you would not want to leave the country.
      </p>

      <h2 id="rights">Your rights</h2>
      <p>
        The Nigeria Data Protection Act 2023 gives you rights over your personal data, and they
        apply to this service. You have the right to:
      </p>
      <ul>
        <li>
          <strong>Be told</strong> what is being done with your data — which is what this notice is.
        </li>
        <li>
          <strong>See it.</strong> Ask whether your data is being processed and get a copy of it.
        </li>
        <li>
          <strong>Correct it</strong> where it is wrong or incomplete.
        </li>
        <li>
          <strong>Have it erased</strong> where there is no good reason for it to keep being held.
        </li>
        <li>
          <strong>Restrict or object to</strong> processing, including processing for direct
          marketing.
        </li>
        <li>
          <strong>Take it with you</strong> — receive your data in a portable, structured form, and
          have it sent to another service where that is technically possible.
        </li>
        <li>
          <strong>Withdraw consent</strong> at any time, where consent is the basis relied on.
        </li>
        <li>
          <strong>Not be subject to a decision made only by a machine</strong> where that decision
          has legal or similarly significant effects on you.
        </li>
      </ul>
      <p>
        Section numbers are left out deliberately. Commentaries on the Act disagree about which
        section gives which right, and telling you the wrong number is worse than telling you none:
        the Act itself is the authority, and it is public.
      </p>
      <p>
        <strong>Two of these you can exercise without asking anyone.</strong> Export is
        self-service and complete: a workspace export produces a file with your items, their sources
        and their relationships. Deletion is self-service too — individual items, or your whole
        account, from the product. For the rest, write to the contact below and expect an answer
        within <strong>30 days</strong>, which is the period the Act sets. If a request is complex,
        that period can be extended, and you will be told why.
      </p>
      <p>
        These rights are not absolute. A request can be refused where the law requires the data to
        be kept, or where granting it would override somebody else&rsquo;s rights — the obvious
        case being a document in a shared workspace that is not yours alone. Where a request is
        refused, you will be told which ground was relied on.
      </p>

      <h2 id="security">How it is protected</h2>
      <ul>
        <li>Passwords are stored as salted hashes, never as text.</li>
        <li>
          Session tokens live in cookies the page&rsquo;s own scripts cannot read, so a script
          injected into a page cannot take a session by reading one.
        </li>
        <li>Connector credentials are encrypted at rest with AES-GCM, under a key the operator holds.</li>
        <li>
          Tenancy is enforced in the database itself with row-level security, not only in
          application code — so a query that forgot to scope itself to a workspace still cannot
          return another workspace&rsquo;s rows.
        </li>
        <li>
          Every read path goes through one shared access rule and every mutation through one shared
          write rule. Access decisions are never made by a language model.
        </li>
      </ul>
      <p>
        No system is perfect, and no honest notice claims otherwise. If a breach occurs that is
        likely to result in a risk to your rights, the operator will report it to the Nigeria Data
        Protection Commission within <strong>72 hours</strong> of becoming aware of it, as the Act
        requires, and will tell you without undue delay where the risk to you is high.
      </p>

      <h2 id="children">Children</h2>
      <p>
        Breno is a workplace product and is not directed at children. It is not intended for anyone
        under 18, and personal data from anyone under 18 is not knowingly collected. If you believe
        a child&rsquo;s data has been put into an instance, contact the operator and it will be
        removed.
      </p>

      <h2 id="changes">Changes to this notice</h2>
      <p>
        When this notice changes materially, the date at the top changes and workspace
        administrators are told before the change takes effect. Continuing to use the instance
        after that means you accept the updated notice. Earlier versions are not published; the
        change and its date are, and you can ask for what changed.
      </p>

      <h2 id="complaints">How to complain</h2>
      <p>
        Start with the operator — for an instance your organization runs, that is your workspace
        administrator; for a hosted instance, it is the address below. Most problems are solved
        there, and the Act expects you to give the controller the chance.
      </p>
      <p>
        If that does not resolve it, you have the right to lodge a complaint with the{" "}
        <strong>Nigeria Data Protection Commission</strong>, the regulator established by the Act.
        Its site is{" "}
        <a href="https://ndpc.gov.ng" rel="noreferrer">
          ndpc.gov.ng
        </a>
        . You may also have a remedy in court. Nothing in this notice takes either of those away.
      </p>

      <h2 id="contact">Contact</h2>
      <p>
        Privacy questions and requests to exercise a right: <Fact name="privacyEmail" />. If your
        organization operates the instance you are using, write to your workspace administrator
        first — they can answer most questions about what that instance stores and who can reach
        it, and they are the controller.
      </p>
      <p>
        The application&rsquo;s own notices, which cover the interface rather than this site, are at{" "}
        <a href={`${APP_URL}/privacy`}>{APP_URL.replace(/^https?:\/\//, "")}/privacy</a>.
      </p>
    </DocPage>
  );
}
