import { NextRequest, NextResponse } from "next/server";
import { resolveCurrency } from "@/lib/pricing/currency";

// Resolves the visitor's country server-side for currency localization on
// the pricing page. Railway (unlike Vercel) doesn't inject a geo header, so
// this falls back to a free, no-key IP-geolocation lookup. Always degrades
// to USD/US rather than failing the page if the lookup is slow or errors —
// the pricing page must render correctly with or without this.
function extractClientIp(request: NextRequest): string | null {
  const forwardedFor = request.headers.get("x-forwarded-for");
  if (forwardedFor) return forwardedFor.split(",")[0].trim();
  return request.headers.get("x-real-ip");
}

function isPrivateIp(ip: string): boolean {
  return (
    ip === "::1" ||
    ip === "127.0.0.1" ||
    ip.startsWith("10.") ||
    ip.startsWith("192.168.") ||
    ip.startsWith("172.16.")
  );
}

export async function GET(request: NextRequest) {
  // Some hosts inject a geo header directly — trust it first, no network call needed.
  const headerCountry =
    request.headers.get("x-vercel-ip-country") || request.headers.get("cf-ipcountry");

  let country = headerCountry;

  if (!country) {
    const ip = extractClientIp(request);
    if (ip && !isPrivateIp(ip)) {
      try {
        const controller = new AbortController();
        const timeout = setTimeout(() => controller.abort(), 2500);
        const res = await fetch(`https://ipapi.co/${ip}/country/`, {
          signal: controller.signal,
          headers: { "User-Agent": "breno-pricing/1.0" },
        });
        clearTimeout(timeout);
        if (res.ok) {
          const text = (await res.text()).trim();
          if (/^[A-Z]{2}$/.test(text)) country = text;
        }
      } catch {
        // Network error or timeout — fall through to the USD default below.
      }
    }
  }

  const info = resolveCurrency(country);
  return NextResponse.json(info, { headers: { "Cache-Control": "private, max-age=3600" } });
}
