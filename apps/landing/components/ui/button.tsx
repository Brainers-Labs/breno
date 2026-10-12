import Link from "next/link";
import type { ComponentPropsWithoutRef, ReactNode } from "react";

type Variant = "primary" | "secondary" | "quiet";
type Size = "md" | "lg";

const VARIANTS: Record<Variant, string> = {
  // Inversion is the loudest treatment on a monochrome page, so it is spent on
  // exactly one thing: the primary action.
  primary:
    "bg-inverted text-on-inverted border border-transparent hover:opacity-85",
  secondary:
    "bg-transparent text-ink border border-line-strong hover:border-ink hover:bg-sunken",
  quiet:
    "bg-transparent text-muted border border-transparent hover:text-ink hover:bg-sunken",
};

const SIZES: Record<Size, string> = {
  md: "h-10 px-4 text-[0.9375rem]",
  lg: "h-12 px-6 text-base",
};

const BASE =
  "inline-flex items-center justify-center gap-2 rounded-sm font-medium tracking-[-0.01em] " +
  "transition-[opacity,background-color,border-color,color] duration-200 " +
  "disabled:cursor-not-allowed disabled:opacity-45";

type CommonProps = {
  variant?: Variant;
  size?: Size;
  className?: string;
  children: ReactNode;
};

export function Button({
  variant = "primary",
  size = "md",
  className = "",
  children,
  ...rest
}: CommonProps & ComponentPropsWithoutRef<"button">) {
  return (
    <button
      className={`${BASE} ${VARIANTS[variant]} ${SIZES[size]} ${className}`}
      {...rest}
    >
      {children}
    </button>
  );
}

export function ButtonLink({
  variant = "primary",
  size = "md",
  className = "",
  children,
  href,
  ...rest
}: CommonProps & { href: string } & Omit<
    ComponentPropsWithoutRef<typeof Link>,
    "href" | "children" | "className"
  >) {
  return (
    <Link
      href={href}
      className={`${BASE} ${VARIANTS[variant]} ${SIZES[size]} ${className}`}
      {...rest}
    >
      {children}
    </Link>
  );
}
