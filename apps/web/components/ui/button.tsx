import React from "react";
import { Loader2 } from "lucide-react";

export interface ButtonProps extends React.ButtonHTMLAttributes<HTMLButtonElement> {
  variant?: "primary" | "secondary" | "accent" | "danger" | "outline" | "ghost";
  size?: "sm" | "md" | "lg";
  loading?: boolean;
}

export const Button = React.forwardRef<HTMLButtonElement, ButtonProps>(
  ({ className = "", variant = "primary", size = "md", loading, disabled, children, ...props }, ref) => {
    const baseStyles =
      "inline-flex items-center justify-center font-semibold transition-all duration-200 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-offset-2 disabled:opacity-50 disabled:cursor-not-allowed rounded-btn";

    const variantStyles = {
      primary: "bg-action-primary text-action-primary-text hover:bg-action-primary-hover shadow-sm",
      secondary: "bg-brand-forest text-brand-ivory hover:bg-brand-deep shadow-sm",
      accent: "bg-action-primary text-action-primary-text hover:bg-action-primary-hover shadow-sm",
      // No red button — a destructive action is conveyed by its label (e.g. "Delete"),
      // not by color, per the no-color-for-status rule.
      danger: "bg-surface-subtle text-secondary border border-hairline hover:border-hairline-strong shadow-sm",
      outline: "border border-hairline text-primary bg-surface hover:bg-surface-subtle hover:border-hairline-strong",
      ghost: "text-primary hover:bg-surface-subtle",
    };

    const sizeStyles = {
      sm: "px-3 py-1.5 text-xs gap-1.5",
      md: "px-4.5 py-2.5 text-sm gap-2",
      lg: "px-6 py-3.5 text-base gap-2.5",
    };

    return (
      <button
        ref={ref}
        disabled={disabled || loading}
        className={`${baseStyles} ${variantStyles[variant]} ${sizeStyles[size]} ${className}`}
        {...props}
      >
        {loading && <Loader2 size={16} className="animate-spin" />}
        {children}
      </button>
    );
  }
);

Button.displayName = "Button";
