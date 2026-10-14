import React from 'react';
import './trust/trust.css';
import { ExportTree } from './trust/ExportTree';

/**
 * What the product does today about trust, shown as evidence a buyer can check.
 *
 * This section used to show certification badges (SOC 2 Type II, ISO 27001,
 * HIPAA). Nothing in the repository establishes those, and a claimed
 * certification that cannot be produced on request costs more trust than the
 * badge earns. If a certification is obtained, add it back here with the report
 * or audit date it can be verified against.
 *
 * Four separate cards on the page's light canvas: three dark (data-theme="dark",
 * so the shared tokens resolve to their dark values inside each), the last one
 * light. Each card leads with the evidence and puts the one-line claim under
 * it, so the picture is read first. Every proof is lifted from the code:
 *   - audit log      -> the trigger in migrations/postgres/101_audit_logs_append_only.sql
 *                       (UPDATE and DELETE are both refused with this message)
 *   - one read rule  -> the Access panel's labels (apps/web, knowledge/[id])
 *   - export archive -> the layout in docs/api/export-format.md
 *   - provenance     -> the "Where it came from" panel on a knowledge item
 */
export const Certifications: React.FC = () => {
  return (
    <section className="section" id="security">
      <div className="container">
        <div className="sec">
          <p className="eyebrow reveal">
            <span className="eyebrow-line">TRUST</span>
          </p>
          <h2 className="sec-title reveal">
            Security you can <span className="sec-title__accent">inspect</span>
          </h2>
          <p className="sec-sub reveal">Four things Breno does today, shown as they are.</p>

          <div className="sec-grid">
            {/* 1. the audit trail */}
            <article className="sec-card sec-card--audit reveal" data-theme="dark">
              <div className="sec-proof sec-proof--term" role="img" aria-label="The database accepts a write to the audit log and refuses an update and a delete">
                <code className="sec-line"><span className="sec-prompt">›</span> INSERT INTO audit_logs …</code>
                <code className="sec-line sec-line--ok"><b>OK</b> INSERT 0 1</code>
                <code className="sec-line"><span className="sec-prompt">›</span> UPDATE audit_logs SET …</code>
                <code className="sec-line sec-line--err"><b>ERROR</b> audit_logs is append-only: UPDATE is not allowed</code>
                <code className="sec-line"><span className="sec-prompt">›</span> DELETE FROM audit_logs …</code>
                <code className="sec-line sec-line--err"><b>ERROR</b> audit_logs is append-only: DELETE is not allowed</code>
              </div>
              <div className="sec-copy">
                <span className="sec-tag">ACCOUNTABILITY</span>
                <h3>Append-only audit log</h3>
                <p>The database refuses edits and deletes.</p>
              </div>
            </article>

            {/* 2. the read rule */}
            <article className="sec-card sec-card--access reveal" data-theme="dark">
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
              <div className="sec-copy">
                <span className="sec-tag">PERMISSIONS</span>
                <h3>One rule for every read</h3>
                <p>A model never decides who sees what.</p>
              </div>
            </article>

            {/* 3. export */}
            <article className="sec-card sec-card--export reveal" data-theme="dark">
              <ExportTree />
              <div className="sec-copy">
                <span className="sec-tag">PORTABILITY</span>
                <h3>Everything can leave</h3>
                <p>Markdown, original files, checksums.</p>
              </div>
            </article>

            {/* 4. provenance (the light one) */}
            <article className="sec-card sec-card--source reveal" data-theme="light">
              <div className="sec-proof" role="img" aria-label="Where a piece of knowledge came from">
                <dl className="sec-facts">
                  <div><dt>From</dt><dd>Slack</dd></div>
                  <div><dt>Original</dt><dd><u>Open in Slack</u></dd></div>
                  <div><dt>Author</dt><dd>@maria.k</dd></div>
                  <div><dt>Sync</dt><dd>Kept in sync</dd></div>
                </dl>
              </div>
              <div className="sec-copy">
                <span className="sec-tag">PROVENANCE</span>
                <h3>Sources stay attached</h3>
                <p>Every answer can cite where it came from.</p>
              </div>
            </article>
          </div>
        </div>
      </div>
    </section>
  );
};
