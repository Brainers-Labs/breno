import type { Metadata } from "next";
import { Lock, ScrollText, ShieldCheck } from "lucide-react";
import { Logo } from "@/components/brand";
import { ThemeToggle } from "@/components/theme-toggle";
import { LoginForm } from "./login-form";

export const metadata: Metadata = { title: "Sign in" };

const POINTS = [
  { icon: ShieldCheck, text: "Password and an authenticator code, every time." },
  { icon: ScrollText, text: "Every action is recorded in the admin audit." },
  { icon: Lock, text: "Customer content is never shown here, only counts and status." },
];

export default function LoginPage() {
  return (
    <main className="relative grid min-h-screen lg:grid-cols-[1.05fr_1fr]">
      <div className="absolute right-4 top-4 z-10"><ThemeToggle /></div>

      {/* The statement side: flat canvas, no imagery. */}
      <section className="hidden flex-col justify-between px-[5vw] py-12 lg:flex">
        <Logo size={30} />
        <div className="max-w-md">
          <p className="eyebrow">Internal console</p>
          <h1 className="mt-3 font-display text-[2.6rem] font-bold leading-[1.05] tracking-[-0.04em]">How the platform is doing, and the tools to help a customer.</h1>
          <ul className="mt-8 space-y-3.5">
            {POINTS.map(({ icon: Icon, text }) => (
              <li key={text} className="flex items-start gap-3 text-sm text-secondary">
                <span className="mt-0.5 grid h-7 w-7 shrink-0 place-items-center rounded-lg border border-hairline bg-surface"><Icon size={14} aria-hidden /></span>
                <span className="pt-1">{text}</span>
              </li>
            ))}
          </ul>
        </div>
        <p className="text-xs text-muted">Breno · Your knowledge stays with you.</p>
      </section>

      <section className="grid place-items-center px-5 py-12">
        <div className="w-full max-w-[400px]">
          <div className="mb-8 lg:hidden"><Logo size={28} /></div>
          <div className="panel-firm p-7 sm:p-8">
            <p className="eyebrow">Breno Console</p>
            <h2 className="mt-2 font-display text-2xl font-bold tracking-[-0.03em]">Sign in</h2>
            <p className="mb-6 mt-1.5 text-sm text-secondary">Authorised staff only.</p>
            <LoginForm />
          </div>
          <p className="mt-5 text-center text-xs text-muted">There is no sign-up. Access is created on the server by whoever runs Breno.</p>
        </div>
      </section>
    </main>
  );
}
