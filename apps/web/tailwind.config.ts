import type { Config } from "tailwindcss";

const config: Config = {
  darkMode: ["class"],
  content: [
    "./app/**/*.{js,ts,jsx,tsx,mdx}",
    "./components/**/*.{js,ts,jsx,tsx,mdx}",
  ],
  theme: {
    extend: {
      colors: {
        // === Raw brand tokens — DESIGN.md §2 "Raw Hex Tokens", exact names, theme-invariant ===
        "brand-deep": "#09090B",
        "brand-forest": "#18181B",
        "brand-emerald": "rgb(var(--ink-rgb) / <alpha-value>)",
        "brand-emerald-hover": "rgb(var(--ink-hover-rgb) / <alpha-value>)",
        "brand-mint": "rgb(var(--ink-soft-rgb) / <alpha-value>)",
        "brand-soft-mint": "#F4F4F1",
        "brand-lavender": "#C4B5FD",
        "brand-lavender-soft": "#DDD6FE",
        "brand-ivory": "#FFFDF7",
        "brand-white": "#FFFFFF",
        "brand-graphite": "#18181B",
        "brand-stone": "#71717A",
        "brand-mist": "#E4E4E7",

        // === Named, theme-aware tokens (packages/design-tokens/tokens.css) ===
        // Channel-based so opacity modifiers (`bg-ink/10`, `ring-accent/30`) work.
        ink: "rgb(var(--ink-rgb) / <alpha-value>)",
        "ink-hover": "rgb(var(--ink-hover-rgb) / <alpha-value>)",
        "ink-soft": "rgb(var(--ink-soft-rgb) / <alpha-value>)",
        accent: "rgb(var(--accent-rgb) / <alpha-value>)",
        "accent-hover": "var(--accent-hover)",
        "accent-soft": "var(--accent-soft)",
        "accent-text-on": "var(--accent-text-on)",
        faint: "var(--text-faint)",
        success: "rgb(var(--success-rgb) / <alpha-value>)",
        "success-soft": "var(--success-soft)",
        "success-border": "var(--success-border)",
        warning: "rgb(var(--warning-rgb) / <alpha-value>)",
        "warning-soft": "var(--warning-soft)",
        "warning-border": "var(--warning-border)",
        danger: "rgb(var(--danger-rgb) / <alpha-value>)",
        "danger-soft": "var(--danger-soft)",
        "danger-border": "var(--danger-border)",

        // === DESIGN.md §2 "CSS Variables" — theme-aware, defined in globals.css ===
        canvas: "var(--bg-canvas)",
        surface: "var(--bg-surface)",
        "surface-subtle": "var(--bg-surface-subtle)",
        "surface-elevated": "var(--bg-surface-elevated)",
        hairline: "var(--border-default)",
        "hairline-strong": "var(--border-hover)",
        primary: "var(--text-primary)",
        secondary: "var(--text-secondary)",
        muted: "var(--text-muted)",
        inverted: "var(--text-inverted)",
        "action-primary": "var(--action-primary)",
        "action-primary-hover": "var(--action-primary-hover)",
        "action-primary-text": "var(--action-primary-text)",
        "intelligence-accent": "var(--intelligence-accent)",
        "intelligence-soft": "var(--intelligence-soft)",
      },
      borderColor: {
        hairline: "var(--border-default)",
        "hairline-strong": "var(--border-hover)",
      },
      // Typography, one notch lighter and smaller than Tailwind's defaults
      // (revised 2026-10-13): 16px body text is 14px, 14px is 13px, headings
      // step down by 2-6px, and the heavy weights ease off. Inter is a variable
      // font, so the in-between weights render as written.
      fontSize: {
        xs: ["0.71875rem", { lineHeight: "1rem" }],          // 11.5px (was 12)
        sm: ["0.8125rem", { lineHeight: "1.25rem" }],        // 13px   (was 14)
        base: ["0.875rem", { lineHeight: "1.375rem" }],      // 14px   (was 16)
        lg: ["1rem", { lineHeight: "1.5rem" }],              // 16px   (was 18)
        xl: ["1.125rem", { lineHeight: "1.625rem" }],        // 18px   (was 20)
        "2xl": ["1.3125rem", { lineHeight: "1.75rem" }],     // 21px   (was 24)
        "3xl": ["1.625rem", { lineHeight: "2rem" }],         // 26px   (was 30)
        "4xl": ["1.875rem", { lineHeight: "2.25rem" }],      // 30px   (was 36)
      },
      fontWeight: {
        medium: "480",    // was 500
        semibold: "560",  // was 600
        bold: "640",      // was 700
      },
      fontFamily: {
        sans: ["var(--font-inter)", "ui-sans-serif", "system-ui", "sans-serif"],
        mono: ["var(--font-geist-mono)", "ui-monospace", "monospace"],
        display: ["var(--font-inter-tight)", "var(--font-inter)", "ui-sans-serif", "system-ui", "sans-serif"],
        eightgon: ["Eightgon", "sans-serif"],
        "space-grotesk": ["var(--font-space-grotesk)", "sans-serif"],
        satoshi: ["var(--font-satoshi)", "ui-sans-serif", "system-ui", "sans-serif"],
        "av-body": ["var(--font-inter)", "ui-sans-serif", "system-ui", "sans-serif"],
      },
      borderRadius: {
        lg: "20px",  // Large card components
        md: "16px",  // Intermediate elements
        sm: "12px",  // Dropdowns and tags
        btn: "14px", // Buttons spec
      },
      spacing: {
        "4.5": "1.125rem",
        grid1: "4px",
        grid2: "8px",
        grid3: "12px",
        grid4: "16px",
        grid6: "24px",
        grid8: "32px",
        grid12: "48px",
      },
      zIndex: {
        sidebar: "40",
        header: "30",
        modal: "50",
        toast: "60",
      },
      transitionDuration: {
        normal: "200ms",
        fast: "100ms",
        slow: "300ms",
      },
      transitionTimingFunction: {
        smooth: "cubic-bezier(0.4, 0, 0.2, 1)",
      },
      boxShadow: {
        card: "0 1px 2px rgba(24,24,27,0.04), 0 1px 3px rgba(24,24,27,0.06)",
        "card-hover": "0 4px 12px rgba(24,24,27,0.08), 0 2px 4px rgba(24,24,27,0.04)",
        elevated: "0 10px 30px -8px rgba(24,24,27,0.15), 0 4px 8px -4px rgba(24,24,27,0.06)",
        "action-glow": "0 8px 24px -8px rgba(9,9,11,0.35)",
        "intelligence-glow": "0 8px 24px -8px rgba(234,88,12,0.28)",
        "aurora-glow": "0 12px 36px -8px rgba(196,181,253,0.3)",
      },
      backgroundImage: {
        // === DESIGN.md §2 "Gradients" — exact names and stops ===
        "gradient-intelligence": "var(--gradient-intelligence)",
        "gradient-ambient-light": "var(--gradient-ambient-light)",
        "gradient-aurora-amber": "var(--gradient-aurora-amber)",
        "gradient-aurora-purple": "var(--gradient-aurora-purple)",
        "gradient-ambient-dark": "var(--gradient-ambient-dark)",
      },
      keyframes: {
        "fade-up": {
          "0%": { opacity: "0", transform: "translateY(8px)" },
          "100%": { opacity: "1", transform: "translateY(0)" },
        },
        "fade-in": {
          "0%": { opacity: "0" },
          "100%": { opacity: "1" },
        },
        marquee: {
          from: { transform: "translateX(0)" },
          to: { transform: "translateX(-50%)" },
        },
        "pulse-soft": {
          "0%, 100%": { opacity: "0.55", transform: "scale(1)" },
          "50%": { opacity: "1", transform: "scale(1.035)" },
        },
        orbit: {
          from: { transform: "rotate(0deg)" },
          to: { transform: "rotate(360deg)" },
        },
        "spin-slow": {
          from: { transform: "rotate(0deg)" },
          to: { transform: "rotate(360deg)" },
        },
        "aurora-amber": {
          "0%, 100%": {
            opacity: "0.85",
            transform: "translate(-50%, -20%) scale(1)",
          },
          "50%": {
            opacity: "0.3",
            transform: "translate(-50%, -35%) scale(0.85)",
          },
        },
        "aurora-purple": {
          "0%, 100%": {
            opacity: "0.25",
            transform: "translate(-50%, 0%) scale(0.9)",
          },
          "50%": {
            opacity: "0.8",
            transform: "translate(-50%, 15%) scale(1.15)",
          },
        },
        "gradient-spin": {
          from: { transform: "rotate(0deg)" },
          to: { transform: "rotate(360deg)" },
        },
      },
      animation: {
        "fade-up": "fade-up 0.4s cubic-bezier(0.4, 0, 0.2, 1) both",
        "fade-in": "fade-in 0.3s ease-out both",
        marquee: "marquee 18s linear infinite",
        "pulse-soft": "pulse-soft 4s ease-in-out infinite",
        orbit: "orbit 24s linear infinite",
        "spin-slow": "spin-slow 22s linear infinite",
        "aurora-amber": "aurora-amber 8s ease-in-out infinite",
        "aurora-purple": "aurora-purple 8s ease-in-out infinite",
        "gradient-spin": "gradient-spin 4s linear infinite",
      },
    },
  },
  plugins: [],
};

export default config;
