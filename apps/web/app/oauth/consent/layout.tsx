import type { Metadata } from 'next';

// The consent screen sits outside the dashboard shell: a remote MCP client
// (Claude.ai, ChatGPT…) sends the browser here mid-OAuth flow. Framing is
// refused in next.config.ts (frame-ancestors 'none') against clickjacking.
export const metadata: Metadata = {
  title: 'Authorize app · Breno',
  robots: { index: false, follow: false },
};

export default function OAuthConsentLayout({ children }: { children: React.ReactNode }) {
  return children;
}
