"use client";

import Link from "next/link";
import { useState } from "react";

import { Field, PasswordField } from "@/components/auth/field";
import { FormError } from "@/components/auth/form-error";
import { Button } from "@/components/ui/button";
import { destinationFor, register } from "@/lib/auth-client";
import { isPersonalEmail } from "@/lib/personal-email";

type AccountType = "personal" | "organization";

const EMAIL_PATTERN = /^[^\s@]+@[^\s@]+\.[^\s@]+$/;
const MIN_PASSWORD_LENGTH = 8;

const ACCOUNT_TYPES: { value: AccountType; label: string; blurb: string }[] = [
  {
    value: "personal",
    label: "For myself",
    blurb: "Your own knowledge, kept with you.",
  },
  {
    value: "organization",
    label: "For my organisation",
    blurb: "Shared context across a team.",
  },
];

interface FieldErrors {
  name?: string;
  organizationName?: string;
  email?: string;
  password?: string;
  confirmPassword?: string;
}

/**
 * `redirect` is resolved on the server and passed down. It is deliberately not
 * read with useSearchParams: that hook forces every component up to the nearest
 * Suspense boundary to render on the client, which left this form out of the
 * server-rendered HTML entirely.
 */
export function RegisterForm({ redirect }: { redirect: string | null }) {
  const [accountType, setAccountType] = useState<AccountType>("personal");
  const [name, setName] = useState("");
  const [organizationName, setOrganizationName] = useState("");
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [confirmPassword, setConfirmPassword] = useState("");
  const [errors, setErrors] = useState<FieldErrors>({});
  const [formError, setFormError] = useState("");
  const [submitting, setSubmitting] = useState(false);

  const isOrg = accountType === "organization";

  const validate = (): FieldErrors => {
    const next: FieldErrors = {};
    if (!name.trim()) next.name = "Enter your name.";

    const trimmedEmail = email.trim();
    if (!trimmedEmail) next.email = "Enter your email address.";
    else if (!EMAIL_PATTERN.test(trimmedEmail)) next.email = "Enter a valid email address.";
    else if (isOrg && isPersonalEmail(trimmedEmail))
      next.email = "Organisation accounts need a work email address.";

    if (isOrg && !organizationName.trim())
      next.organizationName = "Enter your organisation name.";

    if (!password) next.password = "Choose a password.";
    else if (password.length < MIN_PASSWORD_LENGTH)
      next.password = `Use at least ${MIN_PASSWORD_LENGTH} characters.`;

    if (!confirmPassword) next.confirmPassword = "Re-enter your password.";
    else if (password !== confirmPassword) next.confirmPassword = "Passwords do not match.";

    return next;
  };

  const onSubmit = async (event: React.FormEvent) => {
    event.preventDefault();
    if (submitting) return;

    const nextErrors = validate();
    setErrors(nextErrors);
    setFormError("");
    if (Object.keys(nextErrors).length > 0) return;

    setSubmitting(true);
    const outcome = await register({
      name: name.trim(),
      email: email.trim().toLowerCase(),
      password,
      accountType,
      organizationName: isOrg ? organizationName.trim() : undefined,
    });
    setSubmitting(false);

    if (outcome.ok) {
      window.location.assign(destinationFor(outcome.accountType ?? accountType, redirect));
      return;
    }

    setFormError(outcome.message || "Could not create your account. Please try again.");
  };

  return (
    <div>
      <h1 className="font-display text-display-md font-semibold text-ink">
        Create your account
      </h1>
      <p className="mt-3 text-[0.9375rem] text-muted">
        Start preserving the knowledge that is hardest to reconstruct.
      </p>

      <form onSubmit={onSubmit} noValidate className="mt-9 flex flex-col gap-5">
        {formError && <FormError message={formError} />}

        <fieldset>
          <legend className="mb-2 block text-[0.8125rem] font-medium text-muted">
            Account type
          </legend>
          <div className="grid grid-cols-2 gap-2">
            {ACCOUNT_TYPES.map((option) => {
              const active = accountType === option.value;
              return (
                <label
                  key={option.value}
                  className={`cursor-pointer rounded-sm border p-3 transition-colors duration-200 has-[:focus-visible]:outline has-[:focus-visible]:outline-2 has-[:focus-visible]:outline-offset-2 has-[:focus-visible]:outline-focus ${
                    active ? "border-ink bg-sunken" : "border-line-strong hover:border-ink"
                  }`}
                >
                  <input
                    type="radio"
                    name="account_type"
                    value={option.value}
                    checked={active}
                    onChange={() => setAccountType(option.value)}
                    disabled={submitting}
                    className="sr-only"
                  />
                  <span className="block text-[0.875rem] font-medium text-ink">
                    {option.label}
                  </span>
                  <span className="mt-1 block text-[0.75rem] leading-snug text-faint">
                    {option.blurb}
                  </span>
                </label>
              );
            })}
          </div>
        </fieldset>

        <Field
          label="Your name"
          name="name"
          autoComplete="name"
          placeholder="Ada Lovelace"
          value={name}
          error={errors.name}
          disabled={submitting}
          onChange={(event) => setName(event.target.value)}
        />

        {isOrg && (
          <Field
            label="Organisation name"
            name="organization_name"
            autoComplete="organization"
            placeholder="Your company"
            value={organizationName}
            error={errors.organizationName}
            disabled={submitting}
            onChange={(event) => setOrganizationName(event.target.value)}
          />
        )}

        <Field
          label="Email"
          name="email"
          type="email"
          autoComplete="username"
          placeholder={isOrg ? "you@company.com" : "you@example.com"}
          value={email}
          error={errors.email}
          hint={isOrg ? "A work address — personal domains are not accepted." : undefined}
          disabled={submitting}
          onChange={(event) => setEmail(event.target.value)}
        />

        <PasswordField
          label="Password"
          name="password"
          autoComplete="new-password"
          placeholder="At least 8 characters"
          value={password}
          error={errors.password}
          disabled={submitting}
          onChange={(event) => setPassword(event.target.value)}
        />

        <PasswordField
          label="Confirm password"
          name="confirm_password"
          autoComplete="new-password"
          placeholder="Repeat your password"
          value={confirmPassword}
          error={errors.confirmPassword}
          disabled={submitting}
          onChange={(event) => setConfirmPassword(event.target.value)}
        />

        <Button type="submit" size="lg" disabled={submitting} className="mt-1 w-full">
          {submitting ? "Creating your account…" : "Create account"}
        </Button>
      </form>

      <p className="mt-6 text-[0.875rem] text-muted">
        Already have an account?{" "}
        <Link
          href="/login"
          className="font-medium text-ink transition-opacity duration-200 hover:opacity-70"
        >
          Log in
        </Link>
      </p>
    </div>
  );
}
