"use client";

import Link from "next/link";
import { useState } from "react";

import { Field, PasswordField } from "@/components/auth/field";
import { FormError } from "@/components/auth/form-error";
import { Button } from "@/components/ui/button";
import { destinationFor, login } from "@/lib/auth-client";
import { APP_URL } from "@/lib/site";

const EMAIL_PATTERN = /^[^\s@]+@[^\s@]+\.[^\s@]+$/;

/**
 * `redirect` is resolved on the server and passed down. It is deliberately not
 * read with useSearchParams: that hook forces every component up to the nearest
 * Suspense boundary to render on the client, which left this form out of the
 * server-rendered HTML entirely.
 */
export function LoginForm({ redirect }: { redirect: string | null }) {
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [fieldErrors, setFieldErrors] = useState<{ email?: string; password?: string }>({});
  const [formError, setFormError] = useState("");
  const [submitting, setSubmitting] = useState(false);

  const onSubmit = async (event: React.FormEvent) => {
    event.preventDefault();
    if (submitting) return;

    const nextErrors: { email?: string; password?: string } = {};
    if (!email.trim()) nextErrors.email = "Enter your email address.";
    else if (!EMAIL_PATTERN.test(email.trim()))
      nextErrors.email = "Enter a valid email address.";
    if (!password) nextErrors.password = "Enter your password.";

    setFieldErrors(nextErrors);
    setFormError("");
    if (Object.keys(nextErrors).length > 0) return;

    setSubmitting(true);
    const outcome = await login(email.trim(), password);
    setSubmitting(false);

    if (outcome.ok) {
      // The app is a separate origin, so this is a full navigation rather than
      // a client-side route change.
      window.location.assign(destinationFor(outcome.accountType, redirect));
      return;
    }

    setFormError(outcome.message || "Sign-in failed. Please try again.");
  };

  return (
    <div>
      <h1 className="font-display text-display-md font-semibold text-ink">Log in</h1>
      <p className="mt-3 text-[0.9375rem] text-muted">
        Welcome back. Your knowledge is where you left it.
      </p>

      <form onSubmit={onSubmit} noValidate className="mt-9 flex flex-col gap-5">
        {formError && <FormError message={formError} />}

        <Field
          label="Email"
          name="email"
          type="email"
          autoComplete="username"
          placeholder="you@example.com"
          value={email}
          error={fieldErrors.email}
          disabled={submitting}
          onChange={(event) => setEmail(event.target.value)}
        />

        <PasswordField
          label="Password"
          name="password"
          autoComplete="current-password"
          placeholder="Your password"
          value={password}
          error={fieldErrors.password}
          disabled={submitting}
          onChange={(event) => setPassword(event.target.value)}
        />

        <Button type="submit" size="lg" disabled={submitting} className="mt-1 w-full">
          {submitting ? "Signing in…" : "Sign in"}
        </Button>
      </form>

      {/* py-1 lifts both links to a 29px tap target; the -my-1 keeps the row's
          height unchanged so the padding costs nothing visually. */}
      <div className="mt-6 flex items-center justify-between text-[0.875rem]">
        <a
          href={`${APP_URL}/forgot-password`}
          className="inline-flex items-center py-1 -my-1 text-muted transition-colors duration-200 hover:text-ink"
        >
          Forgot password?
        </a>
        <Link
          href="/register"
          className="inline-flex items-center py-1 -my-1 font-medium text-ink transition-opacity duration-200 hover:opacity-70"
        >
          Create an account
        </Link>
      </div>

      <p className="mt-10 border-t border-line pt-6 text-[0.8125rem] leading-relaxed text-faint">
        Single sign-on, Google and GitHub sign-in are available inside the Breno
        app once your account exists.
      </p>
    </div>
  );
}
