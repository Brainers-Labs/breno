import React from "react";
import { Info } from "lucide-react";

export interface EmptyStateProps extends React.HTMLAttributes<HTMLDivElement> {
  title: string;
  description: string;
  icon?: React.ReactNode;
  action?: React.ReactNode;
}

export const EmptyState: React.FC<EmptyStateProps> = ({
  className = "",
  title,
  description,
  icon = <Info size={36} className="text-slate-300" />,
  action,
  ...props
}) => {
  return (
    <div
      className={`flex flex-col items-center justify-center p-12 border-2 border-dashed border-slate-200 dark:border-white/[0.08] rounded-lg text-center bg-slate-50/50 dark:bg-white/[0.03] ${className}`}
      {...props}
    >
      <div className="mb-4 text-slate-400 select-none">{icon}</div>
      <h3 className="text-sm font-bold text-slate-800 dark:text-white tracking-tight mb-1">{title}</h3>
      <p className="text-xs text-slate-400 dark:text-av-faint max-w-sm leading-relaxed mb-6">{description}</p>
      {action && <div className="flex items-center justify-center">{action}</div>}
    </div>
  );
};
