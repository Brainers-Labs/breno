import React from "react";

export interface SkeletonProps extends React.HTMLAttributes<HTMLDivElement> {
  shape?: "rect" | "circle";
}

export const Skeleton: React.FC<SkeletonProps> = ({
  className = "",
  shape = "rect",
  ...props
}) => {
  const shapeClass = shape === "circle" ? "rounded-full" : "rounded-sm";
  return (
    <div
      className={`animate-pulse bg-slate-200/80 ${shapeClass} ${className}`}
      {...props}
    />
  );
};
