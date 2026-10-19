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
  // False until the saved theme has been read: applying the "light" default before that
  // would wipe the class the pre-paint script set and flash the page.
  const [loaded, setLoaded] = useState(false);

  useEffect(() => {
    // Read local storage settings if present.
    // startTransition: runs right after shell hydration while page content may
    // still be streaming into a pending Suspense boundary; a sync update here
    // would make React abandon the server-rendered tree and re-render it
    // client-side (see auth-context.tsx for the full story).
    const savedTheme = localStorage.getItem("cb-theme") as Theme | null;
    const prefersDark = window.matchMedia("(prefers-color-scheme: dark)").matches;
    startTransition(() => {
      // Honor an explicit saved choice, otherwise follow the OS preference.
      setTheme(savedTheme ?? (prefersDark ? "dark" : "light"));
      setLoaded(true);
    });
  }, []);

  useEffect(() => {
    if (!loaded) return;
    const root = window.document.documentElement;
    root.classList.remove("light", "dark");
    root.classList.add(theme);
    localStorage.setItem("cb-theme", theme);
  }, [theme, loaded]);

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
