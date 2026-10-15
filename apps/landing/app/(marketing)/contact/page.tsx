import type { Metadata } from "next";
import { Fragment } from "react";

import { ContactForm } from "@/components/contact/ContactForm";
import { MapEmbed } from "@/components/contact/MapEmbed";
import DocPage from "@/components/marketing/doc-page";
import { CONTACT_EMAIL, OFFICE } from "@/lib/site";
import "@/components/contact/contact.css";

export const metadata: Metadata = {
  title: "Contact",
  description:
    "Write to Breno: a form that sends your message to a person, the email address, and the office in Jos, Plateau State, Nigeria, on a map.",
};

/**
 * `/contact`.
 *
 * The form is real. It posts to `/api/contact`, which sends the message to
 * CONTACT_EMAIL through Resend, or refuses with a reason when the deployment has
 * no mail key; the form reports which and never shows a message as sent that was
 * not. (The previous version of this page had no form for exactly that reason:
 * there was nothing behind one. See app/api/contact/route.ts.)
 *
 * The map loads only on request, because it is a third-party embed and the rest
 * of the site loads none (components/contact/MapEmbed.tsx, and the privacy and
 * cookie notices say so).
 */
export default function ContactPage() {
  return (
    <DocPage
      label="Contact"
      title={["Talk to", "a person."]}
      lede={`Write to us and a person replies. Use the form, or email ${CONTACT_EMAIL}.`}
      wide="full"
    >
      <div className="ct">
        <section className="ct-card" data-theme="light" aria-labelledby="ct-form-title">
          <span className="ct-tag">Message</span>
          <h2 id="ct-form-title">Send us a message</h2>
          <ContactForm />
        </section>

        <div className="ct-side">
          <section className="ct-card" data-theme="dark">
            <span className="ct-tag">Email</span>
            <h3>The fastest way to a person</h3>
            <a className="ct-big" href={`mailto:${CONTACT_EMAIL}`}>{CONTACT_EMAIL}</a>
          </section>

          <section className="ct-card" data-theme="dark">
            <span className="ct-tag">Office</span>
            <h3>Where we are</h3>
            <address className="ct-address">
              {OFFICE.lines.map((l) => (
                <Fragment key={l}>{l}<br /></Fragment>
              ))}
            </address>
          </section>

          <section className="ct-card" data-theme="light">
            <span className="ct-tag">Before you write</span>
            <h3>Some of it you can do yourself</h3>
            <ul className="ct-list">
              <li>To try it, create a workspace: no card is needed, and a new workspace is granted 100 coins to spend.</li>
              <li>Export and deletion are self-service inside the product, with no request to make.</li>
              <li>What is done with your data is in the <a href="/privacy">privacy notice</a>.</li>
            </ul>
          </section>
        </div>
      </div>

      <div className="ct-mapwrap">
        <MapEmbed />
      </div>
    </DocPage>
  );
}
