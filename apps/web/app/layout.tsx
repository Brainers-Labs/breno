import "./globals.css";
import type { Metadata } from "next";
import { UIProvider } from "../store/ui-context";
import { ThemeProvider } from "../components/providers/theme-provider";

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
      <body className="bg-background text-slate-800 antialiased">
        <ThemeProvider>
          <UIProvider>
            {children}
          </UIProvider>
        </ThemeProvider>
      </body>
    </html>
  );
}
