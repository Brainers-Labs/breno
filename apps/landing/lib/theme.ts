/**
 * Theme preference plumbing, shared by the server layout (which inlines the
 * pre-paint script), the provider, and the header toggle.
 */

export type ThemePreference = "light" | "dark" | "system";
export type ResolvedTheme = "light" | "dark";

export const THEME_STORAGE_KEY = "breno-theme";

export const THEME_OPTIONS: { value: ThemePreference; label: string }[] = [
  { value: "light", label: "Light" },
  { value: "dark", label: "Dark" },
  { value: "system", label: "System" },
];

/**
 * Runs before first paint, inline in <head>.
 *
 * This exists because the alternative — letting React apply the class after
 * hydration — paints the light theme first for a dark-mode visitor and then
 * snaps to dark. The script resolves the stored preference (falling back to
 * the OS setting when it is "system" or absent), sets the class on <html>, and
 * swallows its own errors so a blocked localStorage can never blank the page.
 */
export const themeInitScript = `(function(){try{
var s=localStorage.getItem(${JSON.stringify(THEME_STORAGE_KEY)});
var prefersDark=window.matchMedia('(prefers-color-scheme: dark)').matches;
var dark=(s==='dark')||((s===null||s==='system')&&prefersDark);
var r=document.documentElement;
r.classList.remove('light','dark');
r.classList.add(dark?'dark':'light');
r.setAttribute('data-theme',dark?'dark':'light');
}catch(e){document.documentElement.classList.add('light');}})();`;

export function isThemePreference(value: unknown): value is ThemePreference {
  return value === "light" || value === "dark" || value === "system";
}

export function systemPrefersDark(): boolean {
  return (
    typeof window !== "undefined" &&
    window.matchMedia("(prefers-color-scheme: dark)").matches
  );
}
