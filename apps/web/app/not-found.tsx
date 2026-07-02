import React from "react";
import Link from "next/link";
import { HelpCircle } from "lucide-react";
import { Button } from "../components/ui/button";

export default function NotFound() {
  return (
    <div className="h-screen w-screen flex flex-col items-center justify-center bg-background p-6 text-center select-none">
      <div className="h-16 w-16 rounded-full bg-slate-100 border border-slate-200 flex items-center justify-center text-slate-400 mb-6 shadow-sm">
        <HelpCircle size={28} />
      </div>

      <h2 className="text-xl font-extrabold tracking-tight text-slate-900 mb-2">
        Requested Page Not Found
      </h2>
      <p className="text-sm text-slate-500 max-w-sm leading-relaxed mb-8">
        The route path you are looking for does not exist or has been relocated to another workspace panel.
      </p>

      <Link href="/dashboard">
        <Button variant="primary" size="sm">
          Return to Dashboard
        </Button>
      </Link>
    </div>
  );
}
