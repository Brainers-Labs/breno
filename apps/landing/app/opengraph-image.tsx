import { ImageResponse } from "next/og";

import { SITE } from "@/lib/site";

export const alt = `${SITE.name} — ${SITE.tagline}`;
export const size = { width: 1200, height: 630 };
export const contentType = "image/png";

/**
 * Open Graph card, generated at build time from the same palette as the site.
 *
 * Deliberately type-only and monochrome: the brand has no illustration
 * language, and a generic AI graphic here would misrepresent the product more
 * than a plain card does.
 */
export default function OpengraphImage() {
  return new ImageResponse(
    (
      <div
        style={{
          width: "100%",
          height: "100%",
          display: "flex",
          flexDirection: "column",
          justifyContent: "space-between",
          backgroundColor: "#000000",
          color: "#FFFFFF",
          padding: "80px",
        }}
      >
        <div style={{ display: "flex", alignItems: "center", gap: "20px" }}>
          {/* The mark, drawn with boxes so it needs no font or asset. */}
          <div style={{ display: "flex", position: "relative", width: "46px", height: "46px" }}>
            <div
              style={{
                position: "absolute",
                top: 0,
                left: 0,
                width: "28px",
                height: "28px",
                border: "3px solid #FFFFFF",
                borderRadius: "8px",
              }}
            />
            <div
              style={{
                position: "absolute",
                bottom: 0,
                right: 0,
                width: "28px",
                height: "28px",
                backgroundColor: "#FFFFFF",
                borderRadius: "8px",
              }}
            />
          </div>
          <div style={{ fontSize: "30px", letterSpacing: "-0.01em" }}>Breno</div>
        </div>

        <div style={{ display: "flex", flexDirection: "column", gap: "24px" }}>
          <div style={{ fontSize: "72px", lineHeight: 1.05, letterSpacing: "-0.03em" }}>
            {SITE.tagline}
          </div>
          <div style={{ fontSize: "28px", color: "#B5B5B5", maxWidth: "860px", lineHeight: 1.4 }}>
            Breno preserves the knowledge and context that matter, and keeps it
            available across the tools you already use.
          </div>
        </div>
      </div>
    ),
    size
  );
}
