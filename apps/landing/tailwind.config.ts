import type { Config } from "tailwindcss";

/**
 * Breno landing — "Ink & Paper" monochrome system.
 *
 * The ramp is eight values and carries no hue (docs/design/SIRMX_BRAND.md):
 * ink-1000 #000000, ink-900 #111111, ink-700 #3D3D3D, ink-500 #6F6F6F,
 * ink-300 #B5B5B5, ink-150 #DEDEDE, ink-075 #EFEFEF, paper-0 #FFFFFF.
 *
 * Components never name a raw ramp value. They name a *role* (canvas, ink,
 * muted, line…) and the role resolves through a CSS variable declared in
 * globals.css. That indirection is what would make a second theme possible
 * without touching a component — and it is kept deliberately, even though the
 * landing now has exactly one theme, so that a future re-skin stays a change
 * to one file.
 *
 * `darkMode` is gone: there is no `dark:` variant and no `.dark` class. See
 * globals.css for why dark mode was removed.
 */
const config: Config = {
  content: [
    "./app/**/*.{js,ts,jsx,tsx,mdx}",
    "./components/**/*.{js,ts,jsx,tsx,mdx}",
    "./lib/**/*.{js,ts,jsx,tsx,mdx}",
  ],
  theme: {
    extend: {
      colors: {
        // Surfaces
        canvas: "rgb(var(--c-canvas) / <alpha-value>)",
        surface: "rgb(var(--c-surface) / <alpha-value>)",
        sunken: "rgb(var(--c-sunken) / <alpha-value>)",
        // Borders
        line: "rgb(var(--c-line) / <alpha-value>)",
        "line-strong": "rgb(var(--c-line-strong) / <alpha-value>)",
        // Text
        ink: "rgb(var(--c-ink) / <alpha-value>)",
        muted: "rgb(var(--c-muted) / <alpha-value>)",
        faint: "rgb(var(--c-faint) / <alpha-value>)",
        // Inverted pair (primary CTA and destructive/danger confirmations)
        inverted: "rgb(var(--c-inverted) / <alpha-value>)",
        "on-inverted": "rgb(var(--c-on-inverted) / <alpha-value>)",
        focus: "rgb(var(--c-focus) / <alpha-value>)",
      },
      fontFamily: {
        // Fraunces carries the editorial display voice; Inter stays neutral for
        // body; JetBrains Mono gives provenance/ids typographic dignity.
        display: ["var(--font-display)", "ui-serif", "Georgia", "serif"],
        sans: ["var(--font-sans)", "ui-sans-serif", "system-ui", "sans-serif"],
        mono: ["var(--font-mono)", "ui-monospace", "SFMono-Regular", "monospace"],
      },
      fontSize: {
        // A tight editorial scale. Display sizes are fluid so the hero never
        // has to be re-tuned per breakpoint by hand.
        "display-xl": ["clamp(2.75rem, 7vw, 5.25rem)", { lineHeight: "0.98", letterSpacing: "-0.03em" }],
        "display-lg": ["clamp(2.25rem, 5vw, 3.5rem)", { lineHeight: "1.02", letterSpacing: "-0.025em" }],
        "display-md": ["clamp(1.75rem, 3.2vw, 2.375rem)", { lineHeight: "1.1", letterSpacing: "-0.02em" }],
        "display-sm": ["clamp(1.375rem, 2.2vw, 1.625rem)", { lineHeight: "1.2", letterSpacing: "-0.015em" }],
        lede: ["clamp(1.0625rem, 1.5vw, 1.25rem)", { lineHeight: "1.6", letterSpacing: "-0.005em" }],
        label: ["0.6875rem", { lineHeight: "1", letterSpacing: "0.18em" }],
      },
      borderRadius: {
        // Small radii — print-precise rather than pill-soft.
        xs: "2px",
        sm: "4px",
        md: "8px",
        lg: "12px",
        xl: "16px",
      },
      maxWidth: {
        prose: "68ch",
        measure: "54ch",
      },
      spacing: {
        // Section rhythm on a 4px grid.
        18: "4.5rem",
        22: "5.5rem",
        30: "7.5rem",
      },
      transitionTimingFunction: {
        smooth: "cubic-bezier(0.4, 0, 0.2, 1)",
      },
      keyframes: {
        "rise-in": {
          "0%": { opacity: "0", transform: "translateY(10px)" },
          "100%": { opacity: "1", transform: "translateY(0)" },
        },
        "rule-draw": {
          "0%": { transform: "scaleX(0)" },
          "100%": { transform: "scaleX(1)" },
        },
      },
      animation: {
        "rise-in": "rise-in 0.5s cubic-bezier(0.4, 0, 0.2, 1) both",
        "rule-draw": "rule-draw 0.7s cubic-bezier(0.4, 0, 0.2, 1) both",
      },
    },
  },
  plugins: [],
};

export default config;
