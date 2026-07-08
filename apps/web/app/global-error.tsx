'use client';

import * as Sentry from '@sentry/nextjs';
import { useEffect } from 'react';

// Root error boundary (R2): catches render crashes anywhere in the tree,
// reports them (no-op when the SDK is unconfigured), and gives the user a
// way back instead of a white screen.
export default function GlobalError({
  error,
  reset,
}: {
  error: Error & { digest?: string };
  reset: () => void;
}) {
  useEffect(() => {
    Sentry.captureException(error);
  }, [error]);

  return (
    <html lang="en">
      <body style={{ background: '#0f172a', color: '#cbd5e1', fontFamily: 'system-ui, sans-serif' }}>
        <div style={{ minHeight: '100vh', display: 'flex', flexDirection: 'column', alignItems: 'center', justifyContent: 'center', gap: 12, padding: 24, textAlign: 'center' }}>
          <h2 style={{ fontSize: 18, fontWeight: 700, color: '#e2e8f0' }}>Something went wrong</h2>
          <p style={{ fontSize: 13, color: '#94a3b8', maxWidth: 420 }}>
            The error has been recorded. You can try again, or reload the app.
          </p>
          <button
            onClick={() => reset()}
            style={{ padding: '8px 16px', borderRadius: 8, background: '#4f46e5', color: 'white', fontWeight: 700, fontSize: 13, border: 'none', cursor: 'pointer' }}
          >
            Try again
          </button>
        </div>
      </body>
    </html>
  );
}
