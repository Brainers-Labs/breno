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
    primary: "bg-primary/10 text-primary border-primary/20 dark:bg-electric/15 dark:text-electric dark:border-transparent",
    secondary: "bg-secondary/10 text-secondary border-secondary/20 dark:bg-white/[0.06] dark:text-av-mist dark:border-transparent",
    accent: "bg-accent/10 text-accent border-accent/20 dark:bg-violet/15 dark:text-violet dark:border-transparent",
    success: "bg-success/10 text-success border-success/20 dark:bg-av-emerald/15 dark:text-av-emerald dark:border-transparent",
    warning: "bg-warning/10 text-warning border-warning/20 dark:bg-av-amber/15 dark:text-av-amber dark:border-transparent",
    danger: "bg-error/10 text-error border-error/20 dark:bg-red-500/15 dark:text-red-400 dark:border-transparent",
    info: "bg-info/10 text-info border-info/20 dark:bg-av-cyan/15 dark:text-av-cyan dark:border-transparent",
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
