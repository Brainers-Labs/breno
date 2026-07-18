import localFont from "next/font/local";
import { Inter } from "next/font/google";

// Satoshi — the Arvix display/heading face (self-hosted from Fontshare, ISF
// license, free for commercial use). Static weights give crisp control for the
// large display type the landing leans on.
export const satoshi = localFont({
  variable: "--font-satoshi",
  display: "swap",
  src: [
    { path: "../../public/fonts/satoshi/Satoshi-Regular.woff2", weight: "400", style: "normal" },
    { path: "../../public/fonts/satoshi/Satoshi-Medium.woff2", weight: "500", style: "normal" },
    { path: "../../public/fonts/satoshi/Satoshi-Bold.woff2", weight: "700", style: "normal" },
    { path: "../../public/fonts/satoshi/Satoshi-Black.woff2", weight: "900", style: "normal" },
  ],
});

// Inter — the body face: SF-Pro-adjacent neutrality that keeps long-form copy
// calm and highly readable, per the brief.
export const inter = Inter({
  variable: "--font-inter",
  subsets: ["latin"],
  display: "swap",
});
