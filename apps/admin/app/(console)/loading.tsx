// Shown while a console page fetches its data: still blocks in the shape of the page, no motion.
export default function Loading() {
  return (
    <div aria-busy="true" aria-live="polite">
      <span className="sr-only">Loading…</span>
      <div className="mb-7 space-y-2.5">
        <div className="h-8 w-48 rounded-lg bg-surface-subtle" />
        <div className="h-4 w-80 max-w-full rounded-md bg-surface-subtle" />
      </div>
      <div className="mb-6 grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
        {[0, 1, 2, 3].map((i) => <div key={i} className="h-[116px] rounded-2xl border border-hairline bg-surface" />)}
      </div>
      <div className="h-64 rounded-2xl border border-hairline bg-surface" />
    </div>
  );
}
