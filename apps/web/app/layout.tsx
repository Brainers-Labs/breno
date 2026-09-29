import "./globals.css";
import type { Metadata, Viewport } from "next";
import { DM_Sans, Space_Grotesk } from "next/font/google";
import { satoshi } from "@/lib/landing/fonts";
import { UIProvider } from "../contexts/ui-context";
import { ThemeProvider } from "../components/providers/theme-provider";
import { AuthProvider } from "../contexts/auth-context";
import { ServiceWorkerRegistration } from "@/components/pwa/service-worker-registration";

const dmSans = DM_Sans({
  variable: "--font-dm-sans",
  subsets: ["latin"],
  weight: ["400", "500", "600", "700"],
});

const spaceGrotesk = Space_Grotesk({
  variable: "--font-space-grotesk",
  subsets: ["latin"],
});

export const metadata: Metadata = {
  title: "Breno — The Operating System for Human Intelligence",
  description: "Breno is your intelligence layer — an Intelligence OS that captures, connects, and activates knowledge for individuals, teams, and organizations.",
  icons: {
    icon: "/favicon.png",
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
  themeColor: "#0A0A0F",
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
    <html lang="en">
      <body className={`${dmSans.variable} ${spaceGrotesk.variable} ${satoshi.variable} bg-background dark:bg-space text-slate-800 dark:text-slate-200 antialiased`}>
        <ServiceWorkerRegistration />
        <ThemeProvider>
          <UIProvider>
            <AuthProvider>
              {children}
            </AuthProvider>
          </UIProvider>
        </ThemeProvider>
      </body>
    </html>
  );
}
