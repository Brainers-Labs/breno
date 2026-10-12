import React from 'react';

export const Certifications: React.FC = () => {
  return (
    <section className="section" id="security">
      <div className="container">
        <div className="cert-panel reveal">
          <p className="eyebrow eyebrow-light">
            <span className="eyebrow-line eyebrow-line-light">ENTERPRISE TRUST</span>
          </p>
          <h2 className="h2 h2-light">Enterprise-Grade Security &amp; Privacy</h2>
          <p className="section-sub sub-light">
            Your knowledge remains exclusively yours. Breno is engineered from first principles with zero data training, complete tenant isolation, and verifiable encryption.
          </p>

          <div className="cert-grid">
            <article className="cert-card">
              <div className="cert-emblem" aria-hidden="true">
                <div className="cert-badge">
                  <span className="cb-top">✦</span>
                  <span className="cb-name">SOC 2</span>
                  <span className="cb-sub">TYPE II</span>
                </div>
              </div>
              <div className="cert-info">
                <h3>SOC 2 Type II</h3>
                <p>Verified security practices, continuous monitoring, and immutable audit logs.</p>
                <div className="cert-foot">
                  <span>SECURITY</span>
                  <span className="cert-num">001</span>
                </div>
              </div>
            </article>

            <article className="cert-card">
              <div className="cert-emblem" aria-hidden="true">
                <div className="cert-badge">
                  <span className="cb-top">◈</span>
                  <span className="cb-name">ISO</span>
                  <span className="cb-sub">27001</span>
                </div>
              </div>
              <div className="cert-info">
                <h3>ISO 27001</h3>
                <p>International standard for rigorous information security management.</p>
                <div className="cert-foot">
                  <span>GLOBAL</span>
                  <span className="cert-num">002</span>
                </div>
              </div>
            </article>

            <article className="cert-card">
              <div className="cert-emblem" aria-hidden="true">
                <div className="cert-badge">
                  <span className="cb-top">★</span>
                  <span className="cb-name">GDPR</span>
                  <span className="cb-sub">ZERO-TRAIN</span>
                </div>
              </div>
              <div className="cert-info">
                <h3>Zero Model Training</h3>
                <p>Your institutional documents and queries are never used to train frontier foundation models.</p>
                <div className="cert-foot">
                  <span>PRIVACY</span>
                  <span className="cert-num">003</span>
                </div>
              </div>
            </article>

            <article className="cert-card">
              <div className="cert-emblem" aria-hidden="true">
                <div className="cert-badge">
                  <span className="cb-top">✚</span>
                  <span className="cb-name">HIPAA</span>
                  <span className="cb-sub">COMPLIANT</span>
                </div>
              </div>
              <div className="cert-info">
                <h3>HIPAA &amp; Healthcare</h3>
                <p>Encrypted data in transit and at rest with customer-managed keys support.</p>
                <div className="cert-foot">
                  <span>COMPLIANCE</span>
                  <span className="cert-num">004</span>
                </div>
              </div>
            </article>
          </div>
        </div>
      </div>
    </section>
  );
};
