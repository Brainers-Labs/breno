import "./globals.css";
import type { Metadata } from "next";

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
        {children}
      </body>
    </html>
  );
}
