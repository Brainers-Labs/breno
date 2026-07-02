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
        }
      },
      borderRadius: {
        lg: "20px",  // Large card components
        md: "16px",  // Intermediate elements
        sm: "12px",  // Dropdowns and tags
        btn: "14px", // Buttons spec
      },
      spacing: {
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
      }
    },
  },
  plugins: [],
};

export default config;
