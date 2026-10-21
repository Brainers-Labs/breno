import "./globals.css";
import type { Metadata, Viewport } from "next";
import { DM_Sans, Inter, Inter_Tight, Space_Grotesk } from "next/font/google";
import { satoshi } from "@/lib/landing/fonts";
import { AskBreno } from "@/components/ask-breno/AskBreno";
import { UIProvider } from "../contexts/ui-context";
import { ThemeProvider } from "../components/providers/theme-provider";
import { AuthProvider } from "../contexts/auth-context";
import { ServiceWorkerRegistration } from "@/components/pwa/service-worker-registration";

const dmSans = DM_Sans({
  variable: "--font-dm-sans",
  subsets: ["latin"],
  weight: ["400", "500", "600", "700"],
});

const inter = Inter({
  variable: "--font-inter",
  subsets: ["latin"],
  display: "swap",
});

const interTight = Inter_Tight({
  variable: "--font-inter-tight",
  subsets: ["latin"],
  display: "swap",
});

const spaceGrotesk = Space_Grotesk({
  variable: "--font-space-grotesk",
  subsets: ["latin"],
});

export const metadata: Metadata = {
  title: "Breno — Your knowledge stays with you",
  description: "Breno preserves your knowledge with its sources and lets you carry it across tools — the foundation of a persistent intelligence layer for people and organizations.",
  icons: {
    icon: [
      { url: "/brand/fav-dark.png", type: "image/png", media: "(prefers-color-scheme: dark)" },
      { url: "/brand/fav-light.png", type: "image/png", media: "(prefers-color-scheme: light)" },
    ],
    apple: "/apple-touch-icon.png",
  },
  // iOS Safari ignores the web manifest for "add to home screen" behavior —
  // these are the tags it actually reads. Android/Chrome uses manifest.ts.
  appleWebApp: {
    capable: true,
    statusBarStyle: "black-translucent",
    title: "Breno",
  },
};

// Separate from `metadata` per Next.js 15's split (themeColor/viewport moved
// out of Metadata in 14→15) — same dark tone the manifest and the existing
// marketing Preloader boot into.
export const viewport: Viewport = {
  themeColor: "#0F0F12",
  width: "device-width",
  initialScale: 1,
  maximumScale: 1,
  viewportFit: "cover", // lets safe-area-inset-* resolve on notched devices
};

export default function RootLayout({
  children,
}: Readonly<{
  children: React.ReactNode;
}>) {
  return (
    <html lang="en" suppressHydrationWarning>
      <head>
        {/* Applies the saved (or OS) theme before the first paint, so a dark-mode visitor never
            sees a light page that then fades to dark. ThemeProvider keeps it in sync afterwards. */}
        <script
          dangerouslySetInnerHTML={{
            __html:
              "(function(){try{var t=localStorage.getItem('cb-theme');if(t!=='light'&&t!=='dark'){t=window.matchMedia('(prefers-color-scheme: dark)').matches?'dark':'light'}document.documentElement.classList.add(t)}catch(e){}try{if(sessionStorage.getItem('breno_splash_seen')==='1')document.documentElement.setAttribute('data-booted','')}catch(e){}})();",
          }}
        />
      </head>
      <body className={`${inter.variable} ${interTight.variable} ${dmSans.variable} ${spaceGrotesk.variable} ${satoshi.variable} bg-canvas text-primary antialiased`}>
        <ServiceWorkerRegistration />
        <ThemeProvider>
          <UIProvider>
            <AuthProvider>
              {children}
              <AskBreno endpoint="/api/ask-breno" docsBase={process.env.NEXT_PUBLIC_SITE_URL || "https://breno.ng"} />
            </AuthProvider>
          </UIProvider>
        </ThemeProvider>
      </body>
    </html>
  );
}
