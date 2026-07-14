import { clsx, type ClassValue } from 'clsx';
import { twMerge } from 'tailwind-merge';

// cn merges conditional class lists and de-duplicates conflicting Tailwind
// utilities (clsx + tailwind-merge), the standard pattern used across the app's
// newer components.
export function cn(...inputs: ClassValue[]): string {
  return twMerge(clsx(inputs));
}

// timeAgo renders a compact relative time ("just now", "5m ago", "3h ago",
// "2d ago") from an ISO timestamp, falling back to a locale date past a week.
export function timeAgo(iso: string): string {
  const then = new Date(iso).getTime();
  if (Number.isNaN(then)) return '';
  const secs = Math.round((Date.now() - then) / 1000);
  if (secs < 45) return 'just now';
  const mins = Math.round(secs / 60);
  if (mins < 60) return `${mins}m ago`;
  const hours = Math.round(mins / 60);
  if (hours < 24) return `${hours}h ago`;
  const days = Math.round(hours / 24);
  if (days < 7) return `${days}d ago`;
  return new Date(then).toLocaleDateString();
}
