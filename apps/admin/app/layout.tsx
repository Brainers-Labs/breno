import "./globals.css";
import type { Metadata, Viewport } from "next";
import { Inter, Inter_Tight } from "next/font/google";

const inter = Inter({ variable: "--font-inter", subsets: ["latin"], display: "swap" });
// Headings, figures and the wordmark, as on the product.
const interTight = Inter_Tight({ variable: "--font-inter-tight", subsets: ["latin"], display: "swap" });

export const metadata: Metadata = {
  title: { default: "Breno Console", template: "%s · Breno Console" },
  description: "Internal monitoring and operations for the Breno team.",
  robots: { index: false, follow: false },
  icons: {
    icon: [
      { url: "/brand/fav-dark.png", type: "image/png", media: "(prefers-color-scheme: dark)" },
      { url: "/brand/fav-light.png", type: "image/png", media: "(prefers-color-scheme: light)" },
    ],
  },
};

export const viewport: Viewport = { colorScheme: "light dark" };

// The saved choice wins; with none, follow the system. Runs before the first paint so the page
// never flashes the wrong theme. components/theme-toggle.tsx writes the same key.
const themeScript = `try{var s=localStorage.getItem('breno-admin-theme');var d=s?s==='dark':matchMedia('(prefers-color-scheme: dark)').matches;document.documentElement.classList.toggle('dark',d)}catch(e){}`;

export default function RootLayout({ children }: { children: React.ReactNode }) {
  return (
    <html lang="en" className={`${inter.variable} ${interTight.variable}`} suppressHydrationWarning>
      <head>
        <script dangerouslySetInnerHTML={{ __html: themeScript }} />
      </head>
      <body>{children}</body>
    </html>
  );
}
