import React from "react";

export interface BadgeProps extends React.HTMLAttributes<HTMLSpanElement> {
  variant?: "primary" | "secondary" | "accent" | "success" | "warning" | "danger" | "info";
}

export const Badge: React.FC<BadgeProps> = ({
  className = "",
  variant = "primary",
  children,
  ...props
}) => {
  const variantStyles = {
    primary: "bg-action-primary/10 text-action-primary border-action-primary/20",
    secondary: "bg-surface-subtle text-secondary border-hairline",
    accent: "bg-brand-lavender/15 text-brand-lavender border-brand-lavender/20",
    // Status is conveyed by icon + label, not color — success/warning/danger/info
    // all render as the same neutral chip; callers pair this with a lucide icon.
    success: "bg-surface-subtle text-secondary border-hairline",
    warning: "bg-surface-subtle text-secondary border-hairline",
    danger: "bg-surface-subtle text-secondary border-hairline",
    info: "bg-surface-subtle text-secondary border-hairline",
  };

  return (
    <span
      className={`inline-flex items-center px-2 py-0.5 rounded-full text-[11px] font-semibold border ${variantStyles[variant]} ${className}`}
      {...props}
    >
      {children}
    </span>
  );
};
