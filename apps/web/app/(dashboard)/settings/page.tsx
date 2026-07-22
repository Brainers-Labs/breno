'use client';

import { useEffect } from 'react';
import { useRouter } from 'next/navigation';
import { useAuth } from '@/contexts/auth-context';

// A personal account has no /admin/settings (an org-only page) to redirect
// to — its real settings live in the SettingsModal, opened via the
// 'open-settings' event from the personal rail/topbar rather than a route.
// Landing here (a stale bookmark, a typed URL) sends it to /library and
// opens that modal instead of bouncing it into an org page it can't use.
export default function SettingsPage() {
  const router = useRouter();
  const { user, loading } = useAuth();

  useEffect(() => {
    if (loading) return;
    if (user?.account_type === 'personal') {
      router.replace('/library');
      window.dispatchEvent(new Event('open-settings'));
    } else {
      router.replace('/admin/settings');
    }
  }, [router, user, loading]);

  return null;
}
