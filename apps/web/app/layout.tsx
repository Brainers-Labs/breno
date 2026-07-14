import "./globals.css";
import type { Metadata } from "next";
import { UIProvider } from "../contexts/ui-context";
import { ThemeProvider } from "../components/providers/theme-provider";
import { AuthProvider } from "../contexts/auth-context";

export const metadata: Metadata = {
  title: "Company Brain — Organizational Intelligence",
  description: "AI-native explainable organizational memory graph.",
};

export default function RootLayout({
  children,
}: Readonly<{
  children: React.ReactNode;
}>) {
  return (
    <html lang="en">
      <body className="bg-background dark:bg-slate-950 text-slate-800 dark:text-slate-200 antialiased">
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
