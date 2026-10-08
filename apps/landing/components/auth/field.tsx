"use client";

import { useId, useState, type ComponentPropsWithoutRef } from "react";

import { CrossMark } from "@/components/ui/icons";

const CONTROL =
  "h-11 w-full rounded-sm border bg-canvas px-3 text-[0.9375rem] text-ink " +
  "placeholder:text-faint transition-colors duration-200 " +
  "focus:outline-none focus-visible:outline-none focus:border-ink " +
  "disabled:opacity-50";

function borderFor(error?: string) {
  // Error state is carried by weight and the ✕ mark as well as the border, so
  // it does not depend on colour — the system has none to spend.
  return error ? "border-ink" : "border-line-strong";
}

interface FieldProps extends ComponentPropsWithoutRef<"input"> {
  label: string;
  error?: string;
  hint?: string;
}

export function Field({ label, error, hint, id, className = "", ...rest }: FieldProps) {
  const generatedId = useId();
  const fieldId = id ?? generatedId;
  const describedBy = error ? `${fieldId}-error` : hint ? `${fieldId}-hint` : undefined;

  return (
    <div>
      <label
        htmlFor={fieldId}
        className="mb-2 block text-[0.8125rem] font-medium text-muted"
      >
        {label}
      </label>
      <input
        id={fieldId}
        aria-invalid={error ? true : undefined}
        aria-describedby={describedBy}
        className={`${CONTROL} ${borderFor(error)} ${className}`}
        {...rest}
      />
      {error ? (
        <p
          id={`${fieldId}-error`}
          className="mt-2 flex items-center gap-1.5 text-[0.8125rem] font-medium text-ink"
        >
          <CrossMark size={12} />
          {error}
        </p>
      ) : hint ? (
        <p id={`${fieldId}-hint`} className="mt-2 text-[0.8125rem] text-faint">
          {hint}
        </p>
      ) : null}
    </div>
  );
}

export function PasswordField({ label, error, hint, id, ...rest }: FieldProps) {
  const [visible, setVisible] = useState(false);
  const generatedId = useId();
  const fieldId = id ?? generatedId;
  const describedBy = error ? `${fieldId}-error` : hint ? `${fieldId}-hint` : undefined;

  return (
    <div>
      <label
        htmlFor={fieldId}
        className="mb-2 block text-[0.8125rem] font-medium text-muted"
      >
        {label}
      </label>
      <div className="relative">
        <input
          id={fieldId}
          type={visible ? "text" : "password"}
          aria-invalid={error ? true : undefined}
          aria-describedby={describedBy}
          className={`${CONTROL} ${borderFor(error)} pr-16`}
          {...rest}
        />
        <button
          type="button"
          onClick={() => setVisible((value) => !value)}
          aria-label={visible ? "Hide password" : "Show password"}
          aria-pressed={visible}
          className="absolute right-1 top-1 h-9 rounded-xs px-2.5 text-[0.75rem] font-medium uppercase tracking-[0.1em] text-faint transition-colors duration-200 hover:bg-sunken hover:text-ink"
        >
          {visible ? "Hide" : "Show"}
        </button>
      </div>
      {error ? (
        <p
          id={`${fieldId}-error`}
          className="mt-2 flex items-center gap-1.5 text-[0.8125rem] font-medium text-ink"
        >
          <CrossMark size={12} />
          {error}
        </p>
      ) : hint ? (
        <p id={`${fieldId}-hint`} className="mt-2 text-[0.8125rem] text-faint">
          {hint}
        </p>
      ) : null}
    </div>
  );
}
