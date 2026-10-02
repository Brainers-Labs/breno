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
      <body style={{ background: '#09090B', color: '#A1A1AA', fontFamily: 'system-ui, sans-serif' }}>
        <div style={{ minHeight: '100vh', display: 'flex', flexDirection: 'column', alignItems: 'center', justifyContent: 'center', gap: 12, padding: 24, textAlign: 'center' }}>
          <h2 style={{ fontSize: 18, fontWeight: 700, color: '#FAFAFA' }}>Something went wrong</h2>
          <p style={{ fontSize: 13, color: '#A1A1AA', maxWidth: 420 }}>
            The error has been recorded. You can try again, or reload the app.
          </p>
          <button
            onClick={() => reset()}
            style={{ padding: '8px 16px', borderRadius: 8, background: '#F97316', color: 'white', fontWeight: 700, fontSize: 13, border: 'none', cursor: 'pointer' }}
          >
            Try again
          </button>
        </div>
      </body>
    </html>
  );
}
