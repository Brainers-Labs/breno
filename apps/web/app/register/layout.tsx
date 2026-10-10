import React from "react";

export default function RegisterLayout({ children }: { children: React.ReactNode }) {
  return (
    <div className="min-h-screen w-screen overflow-x-hidden bg-canvas text-primary">
      {children}
    </div>
  );
}
