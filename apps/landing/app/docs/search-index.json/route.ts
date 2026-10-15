import { NextResponse } from "next/server";

import { searchIndex } from "@/lib/docs/content";

/** The search index: one small JSON file, built with the site, searched in the browser. */
export const dynamic = "force-static";

export function GET() {
  return NextResponse.json(searchIndex(), { headers: { "Cache-Control": "public, max-age=3600" } });
}
