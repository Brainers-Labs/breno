"use client";

import { useRef } from "react";

import { useTheme } from "@/components/theme/theme-provider";
import { THEME_OPTIONS, type ThemePreference } from "@/lib/theme";

function Icon({ name }: { name: ThemePreference }) {
  const common = {
    width: 14,
    height: 14,
    viewBox: "0 0 24 24",
    fill: "none",
    stroke: "currentColor",
    strokeWidth: 1.6,
    strokeLinecap: "round" as const,
    strokeLinejoin: "round" as const,
    "aria-hidden": true,
  };

  if (name === "light") {
    return (
      <svg {...common}>
        <circle cx="12" cy="12" r="4.2" />
        <path d="M12 2.4v2.2M12 19.4v2.2M4.2 12H2M22 12h-2.2M6.3 6.3 4.8 4.8M19.2 19.2l-1.5-1.5M17.7 6.3l1.5-1.5M4.8 19.2l1.5-1.5" />
      </svg>
    );
  }

  if (name === "dark") {
    return (
      <svg {...common}>
        <path d="M20.5 14.3A8.5 8.5 0 0 1 9.7 3.5a8.5 8.5 0 1 0 10.8 10.8Z" />
      </svg>
    );
  }

  return (
    <svg {...common}>
      <rect x="2.8" y="4" width="18.4" height="13" rx="1.6" />
      <path d="M9 20.4h6M12 17v3.4" />
    </svg>
  );
}

/**
 * Three-state theme control. Rendered as a radiogroup rather than a cycling
 * button so the current mode is always legible, and so keyboard users get the
 * expected arrow-key behaviour instead of having to guess how many presses
 * away the mode they want is.
 */
export function ThemeToggle({ className = "" }: { className?: string }) {
  const { preference, setPreference } = useTheme();
  const refs = useRef<Record<string, HTMLButtonElement | null>>({});

  const onKeyDown = (event: React.KeyboardEvent, index: number) => {
    const keys = ["ArrowRight", "ArrowDown", "ArrowLeft", "ArrowUp", "Home", "End"];
    if (!keys.includes(event.key)) return;
    event.preventDefault();

    const last = THEME_OPTIONS.length - 1;
    let next = index;
    if (event.key === "ArrowRight" || event.key === "ArrowDown") next = index === last ? 0 : index + 1;
    if (event.key === "ArrowLeft" || event.key === "ArrowUp") next = index === 0 ? last : index - 1;
    if (event.key === "Home") next = 0;
    if (event.key === "End") next = last;

    const option = THEME_OPTIONS[next];
    setPreference(option.value);
    refs.current[option.value]?.focus();
  };

  return (
    <div
      role="radiogroup"
      aria-label="Colour theme"
      className={`inline-flex items-center gap-0.5 rounded-sm border border-line p-0.5 ${className}`}
    >
      {THEME_OPTIONS.map((option, index) => {
        const active = preference === option.value;
        return (
          <button
            key={option.value}
            ref={(node) => {
              refs.current[option.value] = node;
            }}
            type="button"
            role="radio"
            aria-checked={active}
            aria-label={`${option.label} theme`}
            title={`${option.label} theme`}
            // Roving tabindex: the group is one tab stop, arrows move within it.
            tabIndex={active ? 0 : -1}
            onClick={() => setPreference(option.value)}
            onKeyDown={(event) => onKeyDown(event, index)}
            className={`flex h-8 w-8 items-center justify-center rounded-xs transition-colors duration-200 ${
              active
                ? "bg-inverted text-on-inverted"
                : "text-faint hover:text-ink hover:bg-sunken"
            }`}
          >
            <Icon name={option.value} />
          </button>
        );
      })}
    </div>
  );
}
