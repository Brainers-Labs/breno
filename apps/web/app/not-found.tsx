import React from "react";
import Link from "next/link";
import { HelpCircle } from "lucide-react";
import { Button } from "../components/ui/button";

export default function NotFound() {
  return (
    <div className="h-screen w-screen flex flex-col items-center justify-center bg-canvas p-6 text-center select-none">
      <div className="h-16 w-16 rounded-full bg-surface-subtle border border-hairline flex items-center justify-center text-secondary mb-6 shadow-sm">
        <HelpCircle size={28} />
      </div>

      <h2 className="text-xl font-extrabold tracking-tight text-primary mb-2">
        Requested Page Not Found
      </h2>
      <p className="text-sm text-secondary max-w-sm leading-relaxed mb-8">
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
