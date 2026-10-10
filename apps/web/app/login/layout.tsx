import React from "react";

export default function LoginLayout({ children }: { children: React.ReactNode }) {
  return (
    <div className="min-h-screen w-screen overflow-x-hidden bg-canvas text-primary">
      {children}
    </div>
  );
}
