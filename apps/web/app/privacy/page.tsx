import type { Metadata } from "next";
import { LegalDocument, LegalSection, LegalList } from "@/components/legal/legal-document";

export const metadata: Metadata = {
  title: "Privacy Policy — Breno",
  description:
    "What Breno stores, what leaves the instance when an answer is generated, how long each kind of record is kept, and how to export or delete it.",
};

export default function PrivacyPage() {
  return (
    <LegalDocument
      title="Privacy Policy"
      updated="9 October 2026"
      summary="Breno is a knowledge layer: it keeps the material you and your workspace put into it, together with where that material came from. This policy says exactly what is stored, the one kind of traffic that leaves the instance when you ask a question, how long each record is kept, and how to take your data out or have it deleted."
    >
      <LegalSection title="1. Who is responsible for your data">
        <p>
          Breno is self-hostable software. Who controls the data therefore depends on who runs
          the instance you are using:
        </p>
        <LegalList
          items={[
            <>
              <strong className="font-semibold text-primary">An instance your organization
              operates</strong> (on your own servers, or on infrastructure you rent). Your
              organization is the controller, and the operator of this instance is the party to
              ask about access, export and deletion. The vendor receives no content from it.
            </>,
            <>
              <strong className="font-semibold text-primary">An instance operated as a hosted
              service by {"[LEGAL ENTITY]"}</strong>, {"[REGISTERED ADDRESS]"}. That entity is
              the controller for the purposes of applicable data protection law.
            </>,
          ]}
        />
        <p>
          If you are not sure which applies to you, the administrator of your workspace can tell
          you — the answer is the same for everyone in a workspace.
        </p>
      </LegalSection>

      <LegalSection title="2. What we collect">
        <LegalList
          items={[
            <>
              <strong className="font-semibold text-primary">Account details.</strong> Your name,
              email address, and workspace membership and role. Passwords are stored only as a
              salted hash; if you sign in through a provider, we store the identifier that
              provider returns, not your password there.
            </>,
            <>
              <strong className="font-semibold text-primary">Content you put in.</strong>
              Documents you upload, notes captured through the API or MCP, and the derived data
              built from them: text chunks, embeddings, extracted entities and relationships,
              citations, and the history of questions you have asked.
            </>,
            <>
              <strong className="font-semibold text-primary">Content from connected sources.</strong>{" "}
              When you connect a source such as Slack, GitHub, Notion or Drive, Breno reads the
              material that source makes available to the credentials you granted, and keeps a
              copy of it with its provenance so it can be searched and cited. You choose the
              sources; disconnecting one stops future reads and leaves what was already ingested
              until you delete it.
            </>,
            <>
              <strong className="font-semibold text-primary">Connection credentials.</strong>{" "}
              OAuth tokens and API keys for connected sources, encrypted at rest with AES-256-GCM
              under a key held by the operator of the instance. They are used only to read from
              the source you connected.
            </>,
            <>
              <strong className="font-semibold text-primary">Usage records.</strong> Which
              answers were generated, the credits they consumed, and which model provider served
              them — needed for billing and for knowing what the instance has spent.
            </>,
            <>
              <strong className="font-semibold text-primary">Technical and audit records.</strong>{" "}
              Request logs (path, status, latency, IP address, and a trace identifier), and an
              audit log of administrative actions such as permission changes and deletions.
            </>,
          ]}
        />
        <p>
          We do not use advertising or analytics trackers. See the{" "}
          <a href="/cookies" className="text-action-primary hover:underline">
            Cookie Notice
          </a>{" "}
          for the complete list of what the browser stores.
        </p>
      </LegalSection>

      <LegalSection title="3. What leaves the instance">
        <p>
          This is the part worth reading closely. An instance stores everything locally —
          documents, embeddings, the graph, memory records, audit logs. Exactly one class of
          traffic leaves it: the text needed to answer a question, and the text needed to compute
          an embedding, are sent to the model provider configured for that instance.
        </p>
        <LegalList
          items={[
            <>
              For a search or an answer, the retrieved passages that the answer is built from
              are sent to the configured provider so it can generate the response and cite them.
            </>,
            <>
              For ingestion, the text of an item is sent to the configured provider to compute
              the embedding that makes it searchable.
            </>,
            <>
              Which provider that is — and whether it is a hosted service or a model running on
              your own infrastructure — is a configuration decision made by the operator of the
              instance, not by us. A self-hosted model means nothing leaves at all.
            </>,
          ]}
        />
        <p>
          We do not use your content to train or fine-tune models, and we do not permit a
          provider to do so. Where a provider is used, the material is sent to it for the
          purpose of answering that one request.
        </p>
        <p>
          If the instance is configured with connectors, it also makes ordinary outbound
          requests to those third-party APIs to read the sources you connected — that is the
          product working, and their own privacy policies govern their side of it.
        </p>
      </LegalSection>

      <LegalSection title="4. How long we keep it">
        <LegalList
          items={[
            <>
              <strong className="font-semibold text-primary">Items you delete</strong> go to the
              trash and are purged, with everything derived from them,{" "}
              <strong className="font-semibold text-primary">30 days</strong> later. You can
              purge an individual item immediately instead of waiting.
            </>,
            <>
              <strong className="font-semibold text-primary">Sync history</strong> (the record of
              what each connection fetched and when) is kept for{" "}
              <strong className="font-semibold text-primary">30 days</strong>, and the latest
              run for each connection is always kept.
            </>,
            <>
              <strong className="font-semibold text-primary">Finished sync jobs</strong> are kept
              for <strong className="font-semibold text-primary">90 days</strong>.
            </>,
            <>
              <strong className="font-semibold text-primary">Search history, answer traces and
              memory records</strong> are not swept on a timer; they stay until you delete them
              or delete the workspace. They are what makes an answer reproducible.
            </>,
            <>
              <strong className="font-semibold text-primary">Audit records</strong> are retained
              for the period the operator sets, because their purpose is to survive the events
              they describe.
            </>,
            <>
              A workspace under <strong className="font-semibold text-primary">legal hold</strong>{" "}
              is exempt from the scheduled purges above until the hold is lifted.
            </>,
          ]}
        />
        <p>
          Deleting your account erases your personal data and, where you are the last owner of a
          workspace, the workspace and its content.
        </p>
      </LegalSection>

      <LegalSection title="5. Who we share it with">
        <p>We do not sell personal data, and we do not share it for advertising.</p>
        <LegalList
          items={[
            <>
              <strong className="font-semibold text-primary">Model providers.</strong> As
              described in section 3, and only the text needed for the request in hand.
            </>,
            <>
              <strong className="font-semibold text-primary">Infrastructure the operator
              chose</strong> — hosting, the object storage that holds backups, and email delivery
              if it is configured. For a hosted instance these are named in the operator's
              subprocessor list; ask the administrator. For a self-hosted instance the operator
              is the only one who can answer, because the choices are theirs.
            </>,
            <>
              <strong className="font-semibold text-primary">Legal requirements.</strong> If we
              are compelled by law to disclose something, we will disclose the minimum required
              and, unless prohibited, tell the affected workspace.
            </>,
          ]}
        />
      </LegalSection>

      <LegalSection title="6. How it is protected">
        <LegalList
          items={[
            "Credentials for connected sources are encrypted at rest; the key never leaves the operator's control.",
            "Tenant isolation is enforced in the database itself through row-level security, not only by application code, so a query that forgets to name a workspace returns nothing rather than someone else's rows.",
            "Sessions are held in httpOnly cookies, out of reach of page scripts.",
            "Administrative actions — permission changes, deletions, exports — are written to an audit log.",
            "Backups are encrypted before they leave the instance.",
          ]}
        />
        <p>
          No system is perfect. If a breach affects your data, we will notify affected
          administrators without undue delay and describe what was exposed.
        </p>
      </LegalSection>

      <LegalSection title="7. Your rights">
        <p>
          Depending on where you are, you may have the right to see the data held about you,
          correct it, export it, delete it, and object to or restrict certain processing.
        </p>
        <LegalList
          items={[
            <>
              <strong className="font-semibold text-primary">Export</strong> is self-service and
              complete: a workspace export produces a file with your items, their sources and
              their relationships, without needing to ask anyone.
            </>,
            <>
              <strong className="font-semibold text-primary">Deletion</strong> is self-service
              too — individual items, or the whole account.
            </>,
            <>
              <strong className="font-semibold text-primary">Access and correction</strong> are
              available through the product, or by contacting the administrator of your
              workspace.
            </>,
          ]}
        />
        <p>
          If your organization operates the instance, requests go to that organization. For a
          hosted instance, contact {"[PRIVACY CONTACT EMAIL]"}.
        </p>
      </LegalSection>

      <LegalSection title="8. Where data is stored">
        <p>
          Everything an instance stores stays wherever that instance was deployed. A hosted
          instance is operated from {"[HOSTING REGION]"}; a self-hosted instance never transfers
          anything across a border as a result of using Breno, though the model provider it is
          configured with may be in another country, which the operator chooses.
        </p>
      </LegalSection>

      <LegalSection title="9. Children">
        <p>
          Breno is a workplace product and is not directed at children. We do not knowingly
          collect personal data from anyone under 16.
        </p>
      </LegalSection>

      <LegalSection title="10. Changes to this policy">
        <p>
          When this policy changes materially, we will change the date at the top and tell
          workspace administrators before the change takes effect. Continuing to use the
          instance after that means you accept the updated policy.
        </p>
      </LegalSection>

      <LegalSection title="11. Contact">
        <p>
          Privacy questions: {"[PRIVACY CONTACT EMAIL]"}. If your organization runs the
          instance, start with your workspace administrator — they can answer most questions
          about what your instance stores and who can reach it.
        </p>
      </LegalSection>
    </LegalDocument>
  );
}
