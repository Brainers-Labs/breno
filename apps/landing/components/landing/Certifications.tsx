import React from 'react';
import './trust/trust.css';

/**
 * What the product does today about trust, shown as evidence a buyer can check.
 *
 * This section used to show certification badges (SOC 2 Type II, ISO 27001,
 * HIPAA). Nothing in the repository establishes those, and a claimed
 * certification that cannot be produced on request costs more trust than the
 * badge earns. If a certification is obtained, add it back here with the report
 * or audit date it can be verified against.
 *
 * It is drawn in the app's own dark theme (data-theme="dark" on the panel, so
 * the shared tokens resolve to their dark values). Four cards in one row, one
 * short line each, and a piece of the real thing instead of a paragraph. Every
 * proof is lifted from the code:
 *   - audit log      -> the error text in migrations/postgres/101_audit_logs_append_only.sql
 *   - one read rule  -> the Access panel's labels (apps/web, knowledge/[id])
 *   - export archive -> the layout in docs/api/export-format.md
 *   - provenance     -> the "Where it came from" panel on a knowledge item
 */
export const Certifications: React.FC = () => {
  return (
    <section className="section" id="security">
      <div className="container">
        <div className="sec reveal" data-theme="dark">
          <p className="eyebrow eyebrow-light">
            <span className="eyebrow-line eyebrow-line-light">TRUST</span>
          </p>
          <h2 className="sec-title">
            Security you can <span className="sec-title__accent">inspect</span>
          </h2>
          <p className="sec-sub">Four things Breno does today, shown as they are.</p>

          <div className="sec-grid">
            {/* 1. the audit trail */}
            <article className="sec-card">
              <span className="sec-tag">ACCOUNTABILITY</span>
              <h3>Append-only audit log</h3>
              <p>The database refuses edits and deletes.</p>
              <div className="sec-proof sec-proof--mono" role="img" aria-label="A delete on the audit log is refused by the database">
                <code className="sec-code">
                  <span className="sec-code__muted">›</span> DELETE FROM audit_logs …
                </code>
                <code className="sec-code sec-code--err">
                  <b>ERROR</b> audit_logs is append-only: DELETE is not allowed
                </code>
              </div>
            </article>

            {/* 2. the read rule */}
            <article className="sec-card">
              <span className="sec-tag">PERMISSIONS</span>
              <h3>One rule for every read</h3>
              <p>A model never decides who sees what.</p>
              <div className="sec-proof" role="img" aria-label="The Access panel: who can find this item, and its sensitivity">
                <div className="sec-field">
                  <span className="sec-field__name">Visibility</span>
                  <span className="sec-seg">
                    <b className="is-on">Workspace</b>
                    <b>Only me</b>
                  </span>
                </div>
                <div className="sec-field">
                  <span className="sec-field__name">Sensitivity</span>
                  <span className="sec-select">Internal</span>
                </div>
              </div>
            </article>

            {/* 3. export */}
            <article className="sec-card">
              <span className="sec-tag">PORTABILITY</span>
              <h3>Everything can leave</h3>
              <p>Markdown, original files, checksums.</p>
              <div className="sec-proof sec-proof--mono" role="img" aria-label="The layout of an export archive">
                <pre className="sec-tree">{`breno-export.zip
├─ bundle.json
├─ markdown/
├─ files/
├─ memory/
├─ decisions/
├─ graph/
└─ checksums.sha256`}</pre>
              </div>
            </article>

            {/* 4. provenance */}
            <article className="sec-card">
              <span className="sec-tag">PROVENANCE</span>
              <h3>Sources stay attached</h3>
              <p>Every answer can cite where it came from.</p>
              <div className="sec-proof" role="img" aria-label="Where a piece of knowledge came from">
                <dl className="sec-facts">
                  <div><dt>From</dt><dd>Slack</dd></div>
                  <div><dt>Original</dt><dd><u>Open in Slack</u></dd></div>
                  <div><dt>Author</dt><dd>@maria.k</dd></div>
                  <div><dt>Sync</dt><dd>Kept in sync</dd></div>
                </dl>
              </div>
            </article>
          </div>
        </div>
      </div>
    </section>
  );
};
