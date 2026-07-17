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
        background: "#F8FAFC", // Slate-50 neutral background
        surface: "#FFFFFF",    // Solid card panel surfaces
        primary: {
          DEFAULT: "#2563EB",  // Royal brand blue
          hover: "#1D4ED8",
          light: "#EFF6FF",
        },
        secondary: {
          DEFAULT: "#475569",  // Slate-600 secondary color
          hover: "#334155",
          light: "#F1F5F9",
        },
        accent: {
          DEFAULT: "#7C3AED",  // Purple graph highlights
          hover: "#6D28D9",
          light: "#F5F3FF",
        },
        success: {
          DEFAULT: "#10B981",  // emerald green
          hover: "#059669",
          light: "#ECFDF5",
        },
        warning: {
          DEFAULT: "#F59E0B",  // amber yellow
          hover: "#D97706",
          light: "#FFFBEB",
        },
        error: {
          DEFAULT: "#EF4444",  // red alert status
          hover: "#DC2626",
          light: "#FEF2F2",
        },
        info: {
          DEFAULT: "#0EA5E9",  // sky blue
          hover: "#0284C7",
          light: "#F0F9FF",
        },
        neutral: {
          DEFAULT: "#0F172A",  // slate-900 base text
          light: "#64748B",    // slate-500 muted text
          border: "#E2E8F0",   // slate-200 standard border
        },
        // sirmX Ink & Paper ramp (SIRMX_BRAND.md). One pure-neutral ramp, no
        // hue: ink on paper in light mode, paper on ink in dark. New surfaces
        // are born monochrome, so they use these rather than the slate/indigo
        // the pre-transition pages still carry.
        "ink-1000": "#000000",
        "ink-900": "#111111",
        "ink-700": "#3D3D3D",
        "ink-500": "#6F6F6F",
        "ink-300": "#B5B5B5",
        "ink-150": "#DEDEDE",
        "ink-075": "#EFEFEF",
        "paper-0": "#FFFFFF",
        // Landing page monochrome tokens
        space: "#05070a",
        ink: "#0b1020",
        violet: "#7c5cfc",
        "text-primary": "#ffffff",
        "text-secondary": "#b8c2d1",
        "text-muted": "#7a8797",
        edge: "rgba(255, 255, 255, 0.08)",
        "edge-strong": "rgba(255, 255, 255, 0.14)",
        electric: "#3d7bff",
        neon: "#35d6ff",
        holo: "#050505",
        "holo-card": "#0d0d0d",
      },
      fontFamily: {
        sans: ["var(--font-geist-sans)", "ui-sans-serif", "system-ui", "sans-serif"],
        mono: ["var(--font-geist-mono)", "ui-monospace", "monospace"],
        display: ["var(--font-dm-sans)", "var(--font-geist-sans)", "ui-sans-serif", "system-ui", "sans-serif"],
        eightgon: ["Eightgon", "sans-serif"],
        "space-grotesk": ["var(--font-space-grotesk)", "sans-serif"],
      },
      borderRadius: {
        lg: "20px",  // Large card components
        md: "16px",  // Intermediate elements
        sm: "12px",  // Dropdowns and tags
        btn: "14px", // Buttons spec
      },
      spacing: {
        "4.5": "1.125rem", // 18px — button md horizontal padding (12/18/24 size scale)
        grid1: "4px",   // Spacing scale base
        grid2: "8px",   // Double spacing
        grid3: "12px",  // Triple spacing
        grid4: "16px",  // Standard layout gap
        grid6: "24px",  // Large panel spacing
        grid8: "32px",  // Container bounds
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
        // Soft, layered elevations for a premium dashboard surface.
        card: "0 1px 2px rgba(15,23,42,0.04), 0 1px 3px rgba(15,23,42,0.06)",
        "card-hover": "0 4px 12px rgba(15,23,42,0.08), 0 2px 4px rgba(15,23,42,0.04)",
        elevated: "0 10px 30px -8px rgba(15,23,42,0.15), 0 4px 8px -4px rgba(15,23,42,0.06)",
        "primary-glow": "0 8px 24px -6px rgba(37,99,235,0.35)",
      },
      backgroundImage: {
        "brand-gradient": "linear-gradient(135deg, #2563EB 0%, #7C3AED 100%)",
        "brand-soft": "linear-gradient(135deg, #EFF6FF 0%, #F5F3FF 100%)",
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
        "gradient-spin": {
          from: { transform: "rotate(0deg)" },
          to: { transform: "rotate(360deg)" },
        },
      },
      animation: {
        "fade-up": "fade-up 0.4s cubic-bezier(0.4, 0, 0.2, 1) both",
        "fade-in": "fade-in 0.3s ease-out both",
        marquee: "marquee 42s linear infinite",
        "pulse-soft": "pulse-soft 4s ease-in-out infinite",
        orbit: "orbit 24s linear infinite",
        "gradient-spin": "gradient-spin 4s linear infinite",
      },
    },
  },
  plugins: [],
};

export default config;
