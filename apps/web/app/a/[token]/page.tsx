'use client';

import { useParams } from 'next/navigation';
import React, { useEffect, useState } from 'react';
import { ArtifactFrame } from '@/components/page/artifact-frame';

interface Shared {
  title: string;
  kind: string;
  description: string;
  content_html: string;
  workspace: string;
  updated_at: string;
}

// Public view of a shared artifact (no sign-in): the share link is the
// access control, and the page runs in a sandboxed frame.
export default function SharedArtifactPage() {
  const { token } = useParams<{ token: string }>();
  const [a, setA] = useState<Shared | null>(null);
  const [missing, setMissing] = useState(false);

  useEffect(() => {
    fetch(`/api/artifacts/shared/${encodeURIComponent(token)}`)
      .then((r) => r.json())
      .then((d) => {
        if (!d?.data) throw new Error();
        setA(d.data);
        document.title = `${d.data.title} · ${d.data.workspace}`;
      })
      .catch(() => setMissing(true));
  }, [token]);

  if (missing) {
    return (
      <main className="flex min-h-screen items-center justify-center bg-canvas p-6 text-center">
        <div>
          <p className="text-lg font-semibold text-primary">This link isn’t available</p>
          <p className="mt-1 text-sm text-secondary">It may have been unshared or deleted.</p>
        </div>
      </main>
    );
  }
  return (
    <main className="flex min-h-screen flex-col bg-canvas">
      <header className="flex items-center justify-between border-b border-hairline bg-surface px-5 py-3">
        <div className="min-w-0">
          <p className="truncate text-sm font-semibold text-primary">{a?.title ?? 'Loading…'}</p>
          {a && <p className="text-xs text-secondary">Shared by {a.workspace} · updated {new Date(a.updated_at).toLocaleDateString()}</p>}
        </div>
        <span className="text-xs text-secondary">Made with Breno</span>
      </header>
      {a && <ArtifactFrame html={a.content_html} title={a.title} className="flex-1 rounded-none border-0" />}
    </main>
  );
}
