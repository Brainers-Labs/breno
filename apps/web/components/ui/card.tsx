import React from "react";

export interface CardProps extends React.HTMLAttributes<HTMLDivElement> {
  glass?: boolean;
}

export const Card = React.forwardRef<HTMLDivElement, CardProps>(
  ({ className = "", glass, children, ...props }, ref) => {
    return (
      <div
        ref={ref}
        className={`rounded-lg bg-surface dark:bg-brand-forest dark:backdrop-blur-xl border border-[#E5EBE7] dark:border-[rgba(205,237,224,0.10)] shadow-card hover:shadow-card-hover dark:shadow-[0_1px_2px_rgba(7,20,18,0.24),0_1px_3px_rgba(7,20,18,0.32)] dark:hover:shadow-[0_4px_16px_rgba(7,20,18,0.35)] dark:hover:border-[rgba(143,216,191,0.25)] transition-all duration-200 p-6 overflow-hidden ${
          glass ? "glass-panel dark:bg-brand-forest/70" : ""
        } ${className}`}
        {...props}
      >
        {children}
      </div>
    );
  }
);
Card.displayName = "Card";

export const CardHeader: React.FC<React.HTMLAttributes<HTMLDivElement>> = ({
  className = "",
  children,
  ...props
}) => (
  <div className={`flex flex-col gap-1.5 mb-4 ${className}`} {...props}>
    {children}
  </div>
);

export const CardTitle: React.FC<React.HTMLAttributes<HTMLHeadingElement>> = ({
  className = "",
  children,
  ...props
}) => (
  <h3 className={`font-display text-base font-bold text-slate-900 dark:text-white tracking-tight ${className}`} {...props}>
    {children}
  </h3>
);

export const CardDescription: React.FC<React.HTMLAttributes<HTMLParagraphElement>> = ({
  className = "",
  children,
  ...props
}) => (
  <p className={`text-xs text-slate-400 dark:text-av-faint font-medium ${className}`} {...props}>
    {children}
  </p>
);

export const CardContent: React.FC<React.HTMLAttributes<HTMLDivElement>> = ({
  className = "",
  children,
  ...props
}) => <div className={`${className}`} {...props}>{children}</div>;

export const CardFooter: React.FC<React.HTMLAttributes<HTMLDivElement>> = ({
  className = "",
  children,
  ...props
}) => <div className={`flex items-center justify-end gap-3 mt-6 pt-4 border-t border-slate-100 dark:border-white/[0.08] ${className}`} {...props}>{children}</div>;
