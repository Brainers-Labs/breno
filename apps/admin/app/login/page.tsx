import type { Metadata } from "next";
import { LoginForm } from "./login-form";

export const metadata: Metadata = { title: "Sign in" };

export default function LoginPage() {
  return (
    <main className="grid min-h-screen place-items-center px-5">
      <div className="w-full max-w-sm">
        <p className="text-xl font-semibold tracking-tight">Breno Console</p>
        <p className="mb-6 mt-1 text-sm text-secondary">Internal operations. Authorised staff only.</p>
        <LoginForm />
      </div>
    </main>
  );
}
