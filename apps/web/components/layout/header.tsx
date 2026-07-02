import React from "react";
import { Database, Network, Server, User } from "lucide-react";

export interface HeaderProps {
  title: string;
}

export const Header: React.FC<HeaderProps> = ({ title }) => {
  return (
    <header className="h-20 bg-surface border-b border-neutral-border px-8 flex items-center justify-between select-none z-header">
      {/* 1. Breadcrumbs / Title */}
      <div className="flex items-center gap-2">
        <span className="text-xs font-semibold text-slate-400">Home</span>
        <span className="text-xs text-slate-300">/</span>
        <span className="text-xs font-bold text-primary capitalize">{title}</span>
      </div>

      {/* 2. Platform Status Indicators & Controls */}
      <div className="flex items-center gap-6">
        <div className="flex items-center gap-4 text-xs font-semibold">
          <div className="flex items-center gap-2 px-3 py-1.5 rounded-sm bg-slate-50 border border-slate-200">
            <Server size={13} className="text-slate-400" />
            <span>API:</span>
            <span className="text-success uppercase">Online</span>
          </div>
          <div className="flex items-center gap-2 px-3 py-1.5 rounded-sm bg-slate-50 border border-slate-200">
            <Database size={13} className="text-slate-400" />
            <span>PG:</span>
            <span className="text-success uppercase">Online</span>
          </div>
          <div className="flex items-center gap-2 px-3 py-1.5 rounded-sm bg-slate-50 border border-slate-200">
            <Network size={13} className="text-slate-400" />
            <span>Graph:</span>
            <span className="text-success uppercase">Online</span>
          </div>
        </div>

        {/* User profile avatar stub */}
        <div className="h-9 w-9 rounded-full bg-slate-100 border border-slate-200 flex items-center justify-center text-slate-500 cursor-pointer hover:bg-slate-200 transition-colors duration-150">
          <User size={16} />
        </div>
      </div>
    </header>
  );
};
