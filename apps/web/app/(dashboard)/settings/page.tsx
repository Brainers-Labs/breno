'use client';

import { useEffect } from 'react';
import { useRouter } from 'next/navigation';

// Settings live in the SettingsModal (opened from the rail/top bar); workspace
// administration lives in the Workspace hub. Landing here (a stale bookmark,
// a typed URL) goes home and opens the modal.
export default function SettingsPage() {
  const router = useRouter();

  useEffect(() => {
    router.replace('/library');
    window.dispatchEvent(new Event('open-settings'));
  }, [router]);

  return null;
}
