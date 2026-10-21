"use client";

import { useEffect, useMemo, useRef, useState } from "react";
import { useRouter } from "next/navigation";
import { CornerDownLeft, Search } from "lucide-react";
import { ALL_NAV } from "@/components/nav";

export const OPEN_PALETTE_EVENT = "console:open-palette";

// Cmd or Ctrl + K opens a box to jump to any page by typing part of its name. It only navigates;
// it reads and changes no data.
export function CommandPalette() {
  const router = useRouter();
  const [open, setOpen] = useState(false);
  const [q, setQ] = useState("");
  const [idx, setIdx] = useState(0);
  const input = useRef<HTMLInputElement>(null);

  const results = useMemo(() => {
    const t = q.trim().toLowerCase();
    return t ? ALL_NAV.filter((i) => `${i.label} ${i.hint}`.toLowerCase().includes(t)) : ALL_NAV;
  }, [q]);

  function close() { setOpen(false); setQ(""); setIdx(0); }
  function go(href: string) { close(); router.push(href); }

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === "k") { e.preventDefault(); setOpen((o) => !o); }
      else if (e.key === "Escape") close();
    };
    const onOpen = () => setOpen(true);
    window.addEventListener("keydown", onKey);
    window.addEventListener(OPEN_PALETTE_EVENT, onOpen);
    return () => { window.removeEventListener("keydown", onKey); window.removeEventListener(OPEN_PALETTE_EVENT, onOpen); };
  }, []);

  useEffect(() => { if (open) input.current?.focus(); }, [open]);
  useEffect(() => setIdx(0), [q]);

  if (!open) return null;

  function onInputKey(e: React.KeyboardEvent) {
    if (e.key === "ArrowDown") { e.preventDefault(); setIdx((i) => Math.min(i + 1, results.length - 1)); }
    else if (e.key === "ArrowUp") { e.preventDefault(); setIdx((i) => Math.max(i - 1, 0)); }
    else if (e.key === "Enter" && results[idx]) { e.preventDefault(); go(results[idx].href); }
  }

  return (
    <div className="fixed inset-0 z-50 grid place-items-start justify-items-center bg-[color-mix(in_srgb,var(--surface-dark)_55%,transparent)] p-4 pt-[14vh]" onMouseDown={close}>
      <div role="dialog" aria-modal="true" aria-label="Jump to a page" onMouseDown={(e) => e.stopPropagation()}
        className="w-full max-w-lg overflow-hidden rounded-2xl border border-hairline bg-surface shadow-elevated">
        <div className="flex items-center gap-2.5 border-b border-hairline px-4">
          <Search size={16} className="shrink-0 text-muted" aria-hidden />
          <input ref={input} value={q} onChange={(e) => setQ(e.target.value)} onKeyDown={onInputKey} placeholder="Jump to a page"
            role="combobox" aria-expanded="true" aria-controls="palette-list" aria-activedescendant={results[idx] ? `palette-${idx}` : undefined}
            className="h-12 flex-1 bg-transparent text-sm outline-none placeholder:text-muted" />
          <span className="kbd">Esc</span>
        </div>
        <ul id="palette-list" role="listbox" className="max-h-[50vh] overflow-y-auto p-2">
          {results.length === 0 && <li className="px-3 py-6 text-center text-sm text-muted">No page matches “{q}”.</li>}
          {results.map((r, i) => (
            <li key={r.href} id={`palette-${i}`} role="option" aria-selected={i === idx}>
              <button type="button" onMouseEnter={() => setIdx(i)} onClick={() => go(r.href)}
                className={`flex w-full items-center gap-3 rounded-xl px-3 py-2.5 text-left ${i === idx ? "bg-surface-subtle" : ""}`}>
                <r.icon size={16} className="shrink-0 text-secondary" aria-hidden />
                <span className="min-w-0 flex-1">
                  <span className="block text-sm font-medium">{r.label}</span>
                  <span className="block truncate text-xs text-muted">{r.hint}</span>
                </span>
                {i === idx && <CornerDownLeft size={14} className="shrink-0 text-muted" aria-hidden />}
              </button>
            </li>
          ))}
        </ul>
      </div>
    </div>
  );
}
