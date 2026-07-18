import "./globals.css";
import type { Metadata } from "next";
import { DM_Sans, Space_Grotesk } from "next/font/google";
import { satoshi } from "@/lib/landing/fonts";
import { UIProvider } from "../contexts/ui-context";
import { ThemeProvider } from "../components/providers/theme-provider";
import { AuthProvider } from "../contexts/auth-context";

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
  title: "Arvix — The Operating System for Human Intelligence",
  description: "Arvix is your second brain — an Intelligence OS that captures, connects, and activates knowledge for individuals, teams, and organizations.",
  icons: {
    icon: [
      { url: "/favicon-light.png", media: "(prefers-color-scheme: light)" },
      { url: "/favicon-dark.png", media: "(prefers-color-scheme: dark)" },
    ],
  },
};

export default function RootLayout({
  children,
}: Readonly<{
  children: React.ReactNode;
}>) {
  return (
    <html lang="en">
      <body className={`${dmSans.variable} ${spaceGrotesk.variable} ${satoshi.variable} bg-background dark:bg-space text-slate-800 dark:text-slate-200 antialiased`}>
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
