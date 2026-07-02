import React from "react";
import { Loader2 } from "lucide-react";

export default function Loading() {
  return (
    <div className="h-screen w-screen flex flex-col items-center justify-center bg-background select-none">
      <Loader2 size={36} className="text-primary animate-spin mb-4" />
      <h2 className="text-sm font-bold text-slate-700 tracking-tight">Loading Company Brain...</h2>
      <p className="text-xs text-slate-400 mt-1">Resolving organizational components</p>
    </div>
  );
}
