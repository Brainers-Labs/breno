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
  // Status is conveyed by icon shape (CheckCircle2/AlertCircle/Info) + the message
  // text, not color — all three toast types render on the same neutral chip.
  const iconMap = {
    success: <CheckCircle2 size={16} className="text-secondary" />,
    error: <AlertCircle size={16} className="text-secondary" />,
    info: <Info size={16} className="text-secondary" />,
  };

  const borderClass = {
    success: "border-hairline bg-surface-subtle",
    error: "border-hairline bg-surface-subtle",
    info: "border-hairline bg-surface-subtle",
  };

  return (
    <div
      role="alert"
      className={`flex items-center gap-3 px-4 py-3 rounded-md border backdrop-blur-md shadow-lg max-w-sm transition-all duration-300 pointer-events-auto ${borderClass[type]}`}
    >
      <div className="flex-shrink-0">{iconMap[type]}</div>
      <p className="text-xs font-semibold text-primary flex-1 leading-relaxed select-none">
        {message}
      </p>
      <button
        onClick={() => onClose(id)}
        className="flex-shrink-0 text-secondary hover:text-primary p-0.5 rounded-full transition-colors duration-150"
        aria-label="Close notification"
      >
        <X size={14} />
      </button>
    </div>
  );
};
