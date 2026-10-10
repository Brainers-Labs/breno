import React, { useState } from "react";

export interface TooltipProps {
  content: React.ReactNode;
  children: React.ReactNode;
  position?: "top" | "bottom" | "left" | "right";
  // Multi-line content (e.g. a quoted source snippet) needs to wrap within a
  // bounded width instead of the default single-line nowrap pill.
  wrap?: boolean;
}

export const Tooltip: React.FC<TooltipProps> = ({ content, children, position = "top", wrap = false }) => {
  const [visible, setVisible] = useState(false);

  const positionClasses = {
    top: "bottom-full left-1/2 -translate-x-1/2 mb-2",
    bottom: "top-full left-1/2 -translate-x-1/2 mt-2",
    left: "right-full top-1/2 -translate-y-1/2 mr-2",
    right: "left-full top-1/2 -translate-y-1/2 ml-2",
  };

  return (
    <div
      className="relative inline-block"
      onMouseEnter={() => setVisible(true)}
      onMouseLeave={() => setVisible(false)}
      onFocus={() => setVisible(true)}
      onBlur={() => setVisible(false)}
    >
      {children}
      {visible && (
        <div
          role="tooltip"
          className={`absolute ${positionClasses[position]} z-toast px-2.5 py-1.5 rounded-lg bg-brand-forest text-brand-white text-[10px] font-semibold shadow-md pointer-events-none select-none transition-opacity duration-150 ${
            wrap ? "max-w-[280px] whitespace-normal text-left leading-relaxed" : "whitespace-nowrap"
          }`}
        >
          {content}
        </div>
      )}
    </div>
  );
};
