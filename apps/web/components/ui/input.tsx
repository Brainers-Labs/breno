import React from "react";
import { AlertCircle } from "lucide-react";

export interface InputProps extends React.InputHTMLAttributes<HTMLInputElement> {
  label?: string;
  error?: string;
  helperText?: string;
  icon?: React.ReactNode;
}

export const Input = React.forwardRef<HTMLInputElement, InputProps>(
  ({ className = "", label, error, helperText, icon, disabled, type = "text", ...props }, ref) => {
    return (
      <div className="flex flex-col gap-1.5 w-full">
        {label && (
          <label className="text-xs font-semibold text-secondary select-none">
            {label}
          </label>
        )}
        <div className="relative w-full flex items-center">
          {icon && (
            <div className="absolute left-4 text-secondary select-none pointer-events-none">
              {icon}
            </div>
          )}
          <input
            type={type}
            ref={ref}
            disabled={disabled}
            className={`w-full text-sm rounded-btn border bg-surface px-4 py-2.5 transition-all duration-200 focus:outline-none focus:border-action-primary disabled:opacity-50 disabled:cursor-not-allowed ${
              icon ? "pl-11" : ""
            } ${
              error ? "border-hairline-strong focus:border-hairline-strong" : "border-input focus:border-accent focus:ring-2 focus:ring-accent/25"
            } ${className}`}
            {...props}
          />
        </div>
        {error && (
          <span className="flex items-center gap-1 text-[11px] font-semibold text-secondary leading-none mt-0.5">
            <AlertCircle size={11} aria-hidden="true" />
            {error}
          </span>
        )}
        {helperText && !error && (
          <span className="text-[11px] font-medium text-secondary leading-none mt-0.5">
            {helperText}
          </span>
        )}
      </div>
    );
  }
);

Input.displayName = "Input";
