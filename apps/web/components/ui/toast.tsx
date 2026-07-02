import React from "react";
import { AlertCircle, CheckCircle2, Info, X } from "lucide-react";

export type ToastType = "success" | "error" | "info";

export interface ToastProps {
  id: string;
  type: ToastType;
  message: string;
  onClose: (id: string) => void;
}

export const Toast: React.FC<ToastProps> = ({ id, type, message, onClose }) => {
  const iconMap = {
    success: <CheckCircle2 size={16} className="text-success" />,
    error: <AlertCircle size={16} className="text-error" />,
    info: <Info size={16} className="text-info" />,
  };

  const borderClass = {
    success: "border-success/30 bg-success-light/80",
    error: "border-error/30 bg-error-light/80",
    info: "border-info/30 bg-info-light/80",
  };

  return (
    <div
      role="alert"
      className={`flex items-center gap-3 px-4 py-3 rounded-md border backdrop-blur-md shadow-lg max-w-sm transition-all duration-300 pointer-events-auto ${borderClass[type]}`}
    >
      <div className="flex-shrink-0">{iconMap[type]}</div>
      <p className="text-xs font-semibold text-slate-800 flex-1 leading-relaxed select-none">
        {message}
      </p>
      <button
        onClick={() => onClose(id)}
        className="flex-shrink-0 text-slate-400 hover:text-slate-600 p-0.5 rounded-full transition-colors duration-150"
        aria-label="Close notification"
      >
        <X size={14} />
      </button>
    </div>
  );
};
