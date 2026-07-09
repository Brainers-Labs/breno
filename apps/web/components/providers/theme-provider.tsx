"use client";

import React, { createContext, useContext, useEffect, useState, startTransition, ReactNode } from "react";

type Theme = "light" | "dark";

interface ThemeContextType {
  theme: Theme;
  setTheme: (theme: Theme) => void;
  toggleTheme: () => void;
}

const ThemeContext = createContext<ThemeContextType | undefined>(undefined);

export const ThemeProvider: React.FC<{ children: ReactNode }> = ({ children }) => {
  const [theme, setTheme] = useState<Theme>("light");

  useEffect(() => {
    // Read local storage settings if present.
    // startTransition: runs right after shell hydration while page content may
    // still be streaming into a pending Suspense boundary; a sync update here
    // would make React abandon the server-rendered tree and re-render it
    // client-side (see auth-context.tsx for the full story).
    const savedTheme = localStorage.getItem("cb-theme") as Theme | null;
    startTransition(() => {
      if (savedTheme) {
        setTheme(savedTheme);
      } else if (window.matchMedia("(prefers-color-scheme: dark)").matches) {
        // Fallback to system preferences
        setTheme("light"); // Default to light theme for MVP, ready for dark theme
      }
    });
  }, []);

  useEffect(() => {
    const root = window.document.documentElement;
    root.classList.remove("light", "dark");
    root.classList.add(theme);
    localStorage.setItem("cb-theme", theme);
  }, [theme]);

  const toggleTheme = () => {
    setTheme((prev) => (prev === "light" ? "dark" : "light"));
  };

  return (
    <ThemeContext.Provider value={{ theme, setTheme, toggleTheme }}>
      {children}
    </ThemeContext.Provider>
  );
};

export const useTheme = () => {
  const context = useContext(ThemeContext);
  if (!context) {
    throw new Error("useTheme must be executed inside a ThemeProvider context");
  }
  return context;
};
