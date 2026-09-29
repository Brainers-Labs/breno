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
      primary: "bg-brand-emerald text-white hover:bg-brand-emerald-hover shadow-sm",
      secondary: "bg-brand-forest text-brand-ivory hover:bg-[#112F29] shadow-sm",
      accent: "bg-brand-emerald text-white hover:bg-brand-emerald-hover shadow-sm",
      danger: "bg-error text-white hover:bg-error-hover shadow-sm",
      outline:
        "border border-[#E5EBE7] text-brand-graphite bg-white hover:bg-[#E8EFEB] dark:bg-brand-forest dark:text-brand-ivory dark:border-[rgba(205,237,224,0.10)] dark:hover:border-[rgba(143,216,191,0.25)]",
      ghost:
        "text-brand-graphite hover:bg-[#E8EFEB] dark:text-brand-ivory dark:hover:bg-brand-forest",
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
