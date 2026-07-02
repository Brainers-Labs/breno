import React from "react";

export default function AuthLayout({
  children,
}: {
  children: React.ReactNode;
}) {
  return (
    <div className="h-screen w-screen flex items-center justify-center bg-slate-50 select-none">
      <div className="w-full max-w-md p-8 bg-surface border border-neutral-border rounded-lg shadow-md">
        {children}
      </div>
    </div>
  );
}
