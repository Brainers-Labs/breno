import React from "react";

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
          <label className="text-xs font-semibold text-slate-500 select-none">
            {label}
          </label>
        )}
        <div className="relative w-full flex items-center">
          {icon && (
            <div className="absolute left-4 text-slate-400 select-none pointer-events-none">
              {icon}
            </div>
          )}
          <input
            type={type}
            ref={ref}
            disabled={disabled}
            className={`w-full text-sm rounded-btn border bg-white px-4 py-2.5 transition-all duration-200 focus:outline-none focus:border-primary disabled:opacity-50 disabled:cursor-not-allowed ${
              icon ? "pl-11" : ""
            } ${
              error ? "border-error focus:border-error" : "border-neutral-border focus:border-primary"
            } ${className}`}
            {...props}
          />
        </div>
        {error && (
          <span className="text-[11px] font-semibold text-error leading-none mt-0.5">
            {error}
          </span>
        )}
        {helperText && !error && (
          <span className="text-[11px] font-medium text-slate-400 leading-none mt-0.5">
            {helperText}
          </span>
        )}
      </div>
    );
  }
);

Input.displayName = "Input";
