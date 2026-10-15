'use client';

import React, { useState } from 'react';

/**
 * A code sample with a copy button. The text is in the DOM as plain text inside
 * <pre><code>, so it is selectable, searchable and readable without script; the
 * button only adds convenience. The copy button says what happened (Copied, or
 * that the browser would not let it), and nothing else about it is simulated.
 */
export const CodeBlock: React.FC<{ code: string; lang?: string; label?: string }> = ({ code, lang, label }) => {
  const [state, setState] = useState<'idle' | 'copied' | 'failed'>('idle');
  const copy = async () => {
    try {
      await navigator.clipboard.writeText(code);
      setState('copied');
    } catch {
      setState('failed');
    }
    window.setTimeout(() => setState('idle'), 1800);
  };
  return (
    <figure className="dv-code" data-theme="dark">
      <figcaption>
        <span>{label ?? lang ?? ''}</span>
        <button type="button" onClick={copy} aria-live="polite">
          {state === 'copied' ? 'Copied' : state === 'failed' ? 'Copy failed' : 'Copy'}
        </button>
      </figcaption>
      <pre tabIndex={0}><code>{code}</code></pre>
    </figure>
  );
};
