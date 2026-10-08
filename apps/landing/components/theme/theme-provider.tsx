"use client";

import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useState,
  startTransition,
  type ReactNode,
} from "react";

import {
  THEME_STORAGE_KEY,
  isThemePreference,
  systemPrefersDark,
  type ResolvedTheme,
  type ThemePreference,
} from "@/lib/theme";

interface ThemeContextValue {
  /** What the visitor chose: light, dark, or follow the OS. */
  preference: ThemePreference;
  /** What is actually painted right now. */
  resolved: ResolvedTheme;
  setPreference: (preference: ThemePreference) => void;
}

const ThemeContext = createContext<ThemeContextValue | undefined>(undefined);

function resolve(preference: ThemePreference): ResolvedTheme {
  if (preference === "system") return systemPrefersDark() ? "dark" : "light";
  return preference;
}

function paint(resolved: ResolvedTheme): void {
  const root = document.documentElement;
  root.classList.remove("light", "dark");
  root.classList.add(resolved);
  root.setAttribute("data-theme", resolved);
}

export function ThemeProvider({ children }: { children: ReactNode }) {
  // Both start at the same values the server rendered, so the first client
  // render matches the HTML. The real preference is read in the effect below —
  // by which point the pre-paint script has already set the correct class, so
  // nothing visibly moves.
  const [preference, setPreferenceState] = useState<ThemePreference>("system");
  const [resolved, setResolved] = useState<ResolvedTheme>("light");

  useEffect(() => {
    let stored: string | null = null;
    try {
      stored = window.localStorage.getItem(THEME_STORAGE_KEY);
    } catch {
      // Private mode or blocked storage — fall back to the OS setting.
    }
    const initial: ThemePreference = isThemePreference(stored) ? stored : "system";
    const next = resolve(initial);
    // startTransition keeps this off the critical path while streaming content
    // is still being adopted from the server (the same reason apps/web's
    // providers use it) — a sync update here can make React discard the
    // server-rendered tree and re-render it client-side.
    startTransition(() => {
      setPreferenceState(initial);
      setResolved(next);
    });
    paint(next);
  }, []);

  // Re-resolve when the OS setting changes, but only while the visitor has
  // delegated the choice to the system.
  useEffect(() => {
    if (preference !== "system") return;
    const media = window.matchMedia("(prefers-color-scheme: dark)");
    const onChange = () => {
      const next: ResolvedTheme = media.matches ? "dark" : "light";
      setResolved(next);
      paint(next);
    };
    media.addEventListener("change", onChange);
    return () => media.removeEventListener("change", onChange);
  }, [preference]);

  const setPreference = useCallback((next: ThemePreference) => {
    const nextResolved = resolve(next);
    setPreferenceState(next);
    setResolved(nextResolved);
    paint(nextResolved);
    try {
      window.localStorage.setItem(THEME_STORAGE_KEY, next);
    } catch {
      // Persisting is a convenience; the session still themes correctly.
    }
  }, []);

  const value = useMemo(
    () => ({ preference, resolved, setPreference }),
    [preference, resolved, setPreference]
  );

  return <ThemeContext.Provider value={value}>{children}</ThemeContext.Provider>;
}

export function useTheme(): ThemeContextValue {
  const context = useContext(ThemeContext);
  if (!context) {
    throw new Error("useTheme must be used inside a ThemeProvider");
  }
  return context;
}
