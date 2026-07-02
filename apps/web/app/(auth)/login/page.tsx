"use client";

import React from "react";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { KeyRound, Mail, Share2 } from "lucide-react";
import Link from "next/link";

export default function LoginPage() {
  return (
    <div className="space-y-6">
      {/* Logo Header */}
      <div className="flex flex-col items-center justify-center text-center">
        <div className="h-12 w-12 rounded-sm bg-primary flex items-center justify-center text-white mb-3 shadow-sm">
          <Share2 size={24} />
        </div>
        <h2 className="text-lg font-bold tracking-tight text-slate-900 leading-tight">Company Brain</h2>
        <p className="text-xs text-slate-400 mt-1 select-none">
          AI-native Organizational Intelligence Portal
        </p>
      </div>

      {/* Input forms stubs */}
      <form className="space-y-4" onSubmit={(e) => e.preventDefault()}>
        <Input
          type="email"
          label="Corporate Email Address"
          placeholder="name@company.com"
          icon={<Mail size={16} />}
          disabled
        />
        <Input
          type="password"
          label="Access Key Passcode"
          placeholder="••••••••••••"
          icon={<KeyRound size={16} />}
          disabled
        />
        
        <Button variant="primary" className="w-full justify-center opacity-60 cursor-not-allowed" disabled>
          Sign In
        </Button>
      </form>

      {/* Footer redirection stubs */}
      <div className="text-center pt-2 border-t border-slate-100">
        <Link href="/dashboard" className="text-xs font-semibold text-primary hover:underline">
          Bypass Auth (Development Mode)
        </Link>
      </div>
    </div>
  );
}
