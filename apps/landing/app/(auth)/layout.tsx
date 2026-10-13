import Link from "next/link";

import { Wordmark } from "@/components/brand/logo";

/**
 * Shell for sign-in and sign-up. Deliberately quieter than the marketing
 * pages: the same type and rules, and no navigation competing with the form.
 */
export default function AuthLayout({
  children,
}: Readonly<{ children: React.ReactNode }>) {
  return (
    <div className="flex min-h-screen flex-col bg-canvas">
      <header className="border-b border-line">
        <div className="mx-auto flex h-16 w-full max-w-[1200px] items-center justify-between px-6 md:px-10">
          <Link href="/" aria-label="Breno home">
            <Wordmark size={36} />
          </Link>
        </div>
      </header>

      <div className="flex flex-1">
        <aside className="hidden w-[40%] max-w-[480px] flex-col justify-between border-r border-line p-10 lg:flex xl:p-14">
          <p className="font-display text-[2rem] font-semibold leading-[1.15] tracking-[-0.02em] text-ink">
            Intelligence that stays with you.
          </p>
          <div className="mt-12">
            <p className="text-[0.9375rem] leading-relaxed text-muted">
              Breno preserves the decisions, context and reasoning that are
              hardest to reconstruct — and keeps them with you across the tools
              you already use.
            </p>
            {/* Not "Breno AI". The product is an intelligence layer, and the
                register is banned in every artifact — the hero carries the
                same label, so this is also the one place the two surfaces can
                agree on what the category is called. */}
            <p className="eyebrow mt-8">Knowledge preservation</p>
          </div>
        </aside>

        <main className="flex flex-1 items-center justify-center px-6 py-14 md:px-10">
          <div className="w-full max-w-[400px]">{children}</div>
        </main>
      </div>
    </div>
  );
}
