"use client";

import React, { useEffect } from "react";
import { AlertTriangle } from "lucide-react";
import { Button } from "../components/ui/button";

export default function ErrorBoundary({
  error,
  reset,
}: {
  error: Error & { digest?: string };
  reset: () => void;
}) {
  useEffect(() => {
    // Log crash parameters to stdout/observability channels
    console.error("Application Render Crash Intercepted:", error);
  }, [error]);

  return (
    <div className="h-screen w-screen flex flex-col items-center justify-center bg-background p-6 text-center select-none">
      <div className="h-16 w-16 rounded-full bg-error-light border border-error/20 flex items-center justify-center text-error mb-6 shadow-sm animate-pulse">
        <AlertTriangle size={28} />
      </div>
      
      <h2 className="text-xl font-extrabold tracking-tight text-slate-900 mb-2">
        An Unexpected UI Error Occurred
      </h2>
      <p className="text-sm text-slate-500 max-w-md leading-relaxed mb-8">
        The layout engine failed to render this component frame safely. If the error persists, please check your network connection logs.
      </p>

      <div className="flex gap-4">
        <Button variant="outline" size="sm" onClick={() => window.location.reload()}>
          Reload Page
        </Button>
        <Button variant="primary" size="sm" onClick={() => reset()}>
          Try Again
        </Button>
      </div>
    </div>
  );
}
