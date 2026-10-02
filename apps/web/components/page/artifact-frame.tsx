'use client';

import React from 'react';
import { cn } from '@/lib/utils';

// Renders an artifact's HTML in a sandboxed frame: scripts may run (charts),
// but the document gets an opaque origin — it can't read Breno's cookies or
// storage, call the API as the viewer, or navigate the app.
export function ArtifactFrame({ html, title, className }: { html: string; title: string; className?: string }) {
  return (
    <iframe
      title={title}
      srcDoc={html}
      sandbox="allow-scripts allow-popups allow-popups-to-escape-sandbox"
      referrerPolicy="no-referrer"
      className={cn('w-full rounded-[12px] border border-hairline bg-brand-white', className)}
    />
  );
}
