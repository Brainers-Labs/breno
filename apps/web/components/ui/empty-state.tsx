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
      className={`flex flex-col items-center justify-center p-12 border-2 border-dashed border-slate-200 dark:border-slate-700 rounded-lg text-center bg-slate-50/50 dark:bg-slate-800/30 ${className}`}
      {...props}
    >
      <div className="mb-4 text-slate-400 select-none">{icon}</div>
      <h3 className="text-sm font-bold text-slate-800 dark:text-slate-200 tracking-tight mb-1">{title}</h3>
      <p className="text-xs text-slate-400 dark:text-slate-500 max-w-sm leading-relaxed mb-6">{description}</p>
      {action && <div className="flex items-center justify-center">{action}</div>}
    </div>
  );
};
