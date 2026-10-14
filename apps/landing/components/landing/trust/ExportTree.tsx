import React from 'react';
import './trust.css';

/** The archive, grouped by what each part is (docs/api/export-format.md). */
export const EXPORT_GROUPS: { label: string; rows: { name: string; ext?: string; dir?: boolean }[] }[] = [
  { label: 'Your content', rows: [{ name: 'markdown', dir: true }, { name: 'files', dir: true }] },
  { label: 'What Breno understood', rows: [{ name: 'memory', dir: true }, { name: 'decisions', dir: true }, { name: 'graph', dir: true }] },
  { label: 'Index and proof', rows: [{ name: 'bundle', ext: '.json' }, { name: 'checksums', ext: '.sha256' }] },
];

export const Ico: React.FC<{ k: 'zip' | 'folder' | 'file' }> = ({ k }) => (
  <svg className="sec-ico" viewBox="0 0 16 16" width="15" height="15" fill="none" stroke="currentColor" strokeWidth="1.3" strokeLinejoin="round" strokeLinecap="round" aria-hidden="true">
    {k === 'folder' && <path d="M1.8 4.6c0-.7.5-1.2 1.2-1.2h2.7l1.4 1.6H13c.7 0 1.2.5 1.2 1.2v5.4c0 .7-.5 1.2-1.2 1.2H3c-.7 0-1.2-.5-1.2-1.2V4.6Z" />}
    {k === 'file' && <path d="M4 1.8h5l3 3v8.4c0 .6-.4 1-1 1H4c-.6 0-1-.4-1-1V2.8c0-.6.4-1 1-1Zm5 0v3h3" />}
    {k === 'zip' && <path d="M2.5 4.2 8 1.8l5.5 2.4v7.6L8 14.2l-5.5-2.4V4.2Zm0 0L8 6.6m0 0 5.5-2.4M8 6.6v7.6" />}
  </svg>
);


/** The export archive drawn as a file explorer; shared by the Security section and /about. */
export const ExportTree: React.FC = () => (
  <div className="sec-proof sec-zip" role="img" aria-label="The layout of an export archive: your content, what Breno understood, and an index with checksums">
    <div className="sec-zip__bar"><Ico k="zip" /><span>breno-export.zip</span></div>
    {EXPORT_GROUPS.map((g) => (
      <div className="sec-zip__group" key={g.label}>
        <span className="sec-zip__label">{g.label}</span>
        {g.rows.map((r) => (
          <div className="sec-zip__row" key={r.name}>
            <Ico k={r.dir ? 'folder' : 'file'} />
            <span className="sec-zip__name">
              {r.name}
              {r.ext ? <i>{r.ext}</i> : null}
              {r.dir ? <i>/</i> : null}
            </span>
          </div>
        ))}
      </div>
    ))}
    <code className="sec-zip__verify"><span className="sec-prompt">›</span> sha256sum -c checksums.sha256</code>
  </div>
);
