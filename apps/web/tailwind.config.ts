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
        background: "#F7F8F4", // Ivory neutral canvas
        surface: "#FFFFFF",    // Solid card panel surfaces
        primary: {
          DEFAULT: "#176B5B",  // Breno Emerald
          hover: "#21816E",
          light: "#CDEDE0",    // Soft Mint
        },
        secondary: {
          DEFAULT: "#0D2924",  // Breno Forest
          hover: "#112F29",
          light: "#E8EFEB",
        },
        accent: {
          DEFAULT: "#176B5B",  // Primary brand green
          hover: "#21816E",
          light: "#CDEDE0",
        },
        success: {
          DEFAULT: "#176B5B",  // Emerald
          hover: "#21816E",
          light: "#CDEDE0",
        },
        warning: {
          DEFAULT: "#F59E0B",  // Amber
          hover: "#D97706",
          light: "#FFFBEB",
        },
        error: {
          DEFAULT: "#EF4444",  // Red alert status
          hover: "#DC2626",
          light: "#FEF2F2",
        },
        info: {
          DEFAULT: "#176B5B",  // Emerald
          hover: "#21816E",
          light: "#CDEDE0",
        },
        neutral: {
          DEFAULT: "#161B19",  // Graphite base text
          light: "#7C8581",    // Stone muted text
          border: "#E5EBE7",   // Mist standard border
        },
        // Breno core tokens per DESIGN.md
        "brand-deep": "#071412",
        "brand-forest": "#0D2924",
        "brand-emerald": "#176B5B",
        "brand-emerald-hover": "#21816E",
        "brand-mint": "#8FD8BF",
        "brand-soft-mint": "#CDEDE0",
        "brand-ivory": "#F7F8F4",
        "brand-white": "#FFFFFF",
        "brand-graphite": "#161B19",
        "brand-stone": "#7C8581",
        "brand-mist": "#E5EBE7",
        // Monochrome & surface ramp
        "ink-1000": "#161B19",
        "ink-900": "#0D2924",
        "ink-700": "#3D3D3D",
        "ink-500": "#7C8581",
        "ink-300": "#B5B5B5",
        "ink-150": "#E5EBE7",
        "ink-075": "#E8EFEB",
        "paper-0": "#F7F8F4",
        // Landing and dark mode surfaces
        space: "#071412",
        ink: "#0D2924",
        violet: "#176B5B",
        "text-primary": "#F7F8F4",
        "text-secondary": "#9BA8A3",
        "text-muted": "#7C8581",
        edge: "rgba(205, 237, 224, 0.10)",
        "edge-strong": "rgba(143, 216, 191, 0.25)",
        electric: "#176B5B",
        neon: "#8FD8BF",
        holo: "#071412",
        "holo-card": "#0D2924",
        // Breno brand system namespace
        "av-canvas": "#071412",
        "av-surface": "#0D2924",
        "av-surface-2": "#112F29",
        "av-line": "rgba(205, 237, 224, 0.10)",
        "av-white": "#FFFFFF",
        "av-fog": "#F7F8F4",
        "av-mist": "#9BA8A3",
        "av-faint": "#7C8581",
        "av-grad-1": "#0D2924",
        "av-grad-2": "#176B5B",
        "av-grad-3": "#8FD8BF",
        "av-violet": "#176B5B",
        "av-pink": "#8FD8BF",
        "av-cyan": "#8FD8BF",
        "av-emerald": "#176B5B",
        "av-amber": "#FBBF24",
      },
      fontFamily: {
        sans: ["var(--font-geist-sans)", "ui-sans-serif", "system-ui", "sans-serif"],
        mono: ["var(--font-geist-mono)", "ui-monospace", "monospace"],
        display: ["var(--font-satoshi)", "var(--font-dm-sans)", "ui-sans-serif", "system-ui", "sans-serif"],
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
        card: "0 1px 2px rgba(7,20,18,0.04), 0 1px 3px rgba(7,20,18,0.06)",
        "card-hover": "0 4px 12px rgba(7,20,18,0.08), 0 2px 4px rgba(7,20,18,0.04)",
        elevated: "0 10px 30px -8px rgba(7,20,18,0.15), 0 4px 8px -4px rgba(7,20,18,0.06)",
        "primary-glow": "0 8px 24px -6px rgba(23,107,91,0.35)",
      },
      backgroundImage: {
        "brand-gradient": "linear-gradient(135deg, #0D2924 0%, #176B5B 55%, #8FD8BF 100%)",
        "brand-soft": "linear-gradient(135deg, #F7F8F4 0%, #CDEDE0 100%)",
        "av-gradient": "linear-gradient(135deg, #0D2924 0%, #176B5B 55%, #8FD8BF 100%)",
        "av-glow": "radial-gradient(60% 60% at 50% 40%, rgba(23,107,91,0.25) 0%, rgba(143,216,191,0.12) 40%, rgba(7,20,18,0) 75%)",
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
