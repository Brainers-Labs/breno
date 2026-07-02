"use client";

import React, { useState } from "react";
import { 
  Activity, 
  Database, 
  HelpCircle, 
  History, 
  Network, 
  ShieldAlert, 
  UploadCloud 
} from "lucide-react";

export default function DashboardHome() {
  const [activeTab, setActiveTab] = useState("dashboard");

  return (
    <div className="flex h-screen w-screen overflow-hidden bg-background text-slate-800 font-sans">
      {/* 1. Left Sidebar Navigation */}
      <aside className="w-64 border-r border-slate-200 bg-surface flex flex-col justify-between p-6">
        <div>
          <div className="flex items-center gap-3 mb-8">
            <div className="h-10 w-10 rounded-sm bg-primary flex items-center justify-center text-white">
              <Network size={22} />
            </div>
            <div>
              <h1 className="text-lg font-bold tracking-tight text-slate-900 leading-tight">Company Brain</h1>
              <span className="text-xs font-semibold text-accent uppercase tracking-widest">MVP v1.0</span>
            </div>
          </div>

          <nav className="space-y-1">
            {[
              { id: "dashboard", label: "Dashboard", icon: Activity },
              { id: "canvas", label: "Knowledge Map", icon: Network },
              { id: "timeline", label: "Timeline", icon: History },
              { id: "risks", label: "Risk Ledger", icon: ShieldAlert }
            ].map((tab) => {
              const Icon = tab.icon;
              return (
                <button
                  key={tab.id}
                  onClick={() => setActiveTab(tab.id)}
                  className={`flex w-full items-center gap-3 px-4 py-3 rounded-sm text-sm font-semibold transition-all duration-200 ${
                    activeTab === tab.id
                      ? "bg-slate-100 text-primary"
                      : "text-slate-500 hover:bg-slate-50 hover:text-slate-900"
                  }`}
                >
                  <Icon size={18} />
                  {tab.label}
                </button>
              );
            })}
          </nav>
        </div>

        {/* Developer / Hackathon details */}
        <div className="border-t border-slate-100 pt-4 text-xs text-slate-400">
          <div className="flex items-center gap-2 mb-1">
            <span className="h-2 w-2 rounded-full bg-success"></span>
            <span className="font-semibold">Local Environment Ready</span>
          </div>
          <p className="leading-relaxed">Running on Port 3000</p>
        </div>
      </aside>

      {/* 2. Main Content Area */}
      <main className="flex-1 flex flex-col overflow-hidden">
        {/* Header Console */}
        <header className="h-20 border-b border-slate-200 bg-surface px-8 flex items-center justify-between">
          <div className="flex items-center gap-3">
            <h2 className="text-xl font-bold tracking-tight text-slate-900 capitalize">{activeTab} View</h2>
            <div className="px-2.5 py-0.5 rounded-full bg-slate-100 text-[10px] font-semibold text-slate-500 border border-slate-200">
              x-hackathon-token Active
            </div>
          </div>

          {/* Database Health Indicators */}
          <div className="flex items-center gap-4 text-xs font-semibold">
            <div className="flex items-center gap-2 px-3 py-1.5 rounded-sm bg-slate-50 border border-slate-200">
              <Database size={13} className="text-slate-400" />
              <span>Postgres:</span>
              <span className="text-success uppercase">Online</span>
            </div>
            <div className="flex items-center gap-2 px-3 py-1.5 rounded-sm bg-slate-50 border border-slate-200">
              <Network size={13} className="text-slate-400" />
              <span>Neo4j:</span>
              <span className="text-success uppercase">Online</span>
            </div>
          </div>
        </header>

        {/* Content Workspace Panel */}
        <div className="flex-1 overflow-y-auto p-8 space-y-8">
          {/* Quick Metrics Stats Bar */}
          <div className="grid grid-cols-5 gap-6">
            {[
              { label: "Knowledge Score", value: "0", color: "text-primary border-primary/20 bg-primary/5" },
              { label: "Ingested Logs", value: "0", color: "text-slate-600 border-slate-200" },
              { label: "Extracted Entities", value: "0", color: "text-accent border-accent/20 bg-accent/5" },
              { label: "Relationship Links", value: "0", color: "text-success border-success/20 bg-success/5" },
              { label: "Open Risks Detected", value: "0", color: "text-error border-error/20 bg-error/5" }
            ].map((stat, i) => (
              <div key={i} className={`p-6 border rounded-lg bg-surface shadow-sm ${stat.color}`}>
                <span className="text-xs font-semibold text-slate-400 uppercase tracking-wider block mb-1">{stat.label}</span>
                <span className="text-2xl font-bold tracking-tight">{stat.value}</span>
              </div>
            ))}
          </div>

          {/* Main Interactions Split Grid */}
          <div className="grid grid-cols-12 gap-8">
            {/* Ask Brain Interrogator playground */}
            <div className="col-span-7 p-8 border border-slate-200 rounded-lg bg-surface shadow-sm flex flex-col justify-between h-[450px]">
              <div>
                <div className="flex items-center gap-2 mb-4">
                  <HelpCircle className="text-primary" size={20} />
                  <h3 className="font-bold text-slate-900 text-base">Ask Brain Interrogation Console</h3>
                </div>
                <p className="text-sm text-slate-500 mb-6 leading-relaxed">
                  Query Company Brain in natural language to traverse the property graph and retrieve grounded, evidence-backed answers.
                </p>

                {/* Suggestions buttons */}
                <div className="space-y-2 mb-6">
                  <span className="text-xs font-semibold text-slate-400 uppercase tracking-wide block mb-2">Example Queries</span>
                  {[
                    "Why was the authentication method updated?",
                    "What risks are currently blocking the roadmap?",
                    "Which repositories are owned by Alice?"
                  ].map((query, idx) => (
                    <button key={idx} className="block w-full text-left text-xs bg-slate-50 border border-slate-200 hover:bg-slate-100 hover:border-slate-300 text-slate-600 px-4 py-2.5 rounded-sm transition-all duration-150 font-medium">
                      "{query}"
                    </button>
                  ))}
                </div>
              </div>

              <div className="flex gap-3">
                <input 
                  type="text" 
                  placeholder="Ask a question about decisions, people, or projects..." 
                  className="flex-1 px-4 py-3 rounded-sm border border-slate-300 focus:outline-none focus:border-primary text-sm shadow-sm"
                  disabled
                />
                <button className="px-6 py-3 bg-primary hover:bg-primary/95 text-white font-semibold rounded-btn text-sm shadow-sm transition-all duration-150 cursor-not-allowed opacity-50" disabled>
                  Submit
                </button>
              </div>
            </div>

            {/* Ingestion Drop Zone Console */}
            <div className="col-span-5 p-8 border border-slate-200 rounded-lg bg-surface shadow-sm flex flex-col justify-between h-[450px]">
              <div>
                <div className="flex items-center gap-2 mb-4">
                  <UploadCloud className="text-accent" size={20} />
                  <h3 className="font-bold text-slate-900 text-base">Multi-Source Data Ingestion</h3>
                </div>
                <p className="text-sm text-slate-500 mb-6 leading-relaxed">
                  Upload raw files (.txt, .json, or markdown files) representing transcripts, Slack logs, or git commits.
                </p>

                <div className="border-2 border-dashed border-slate-200 rounded-lg p-10 flex flex-col items-center justify-center bg-slate-50 hover:bg-slate-100/50 transition-all duration-200 cursor-not-allowed opacity-60">
                  <UploadCloud size={36} className="text-slate-300 mb-3" />
                  <span className="text-sm font-semibold text-slate-500 mb-1">Drag & Drop Files Here</span>
                  <span className="text-xs text-slate-400">Supports .txt, .json, .md</span>
                </div>
              </div>

              <button className="w-full py-3.5 bg-accent hover:bg-accent/95 text-white font-bold rounded-btn text-sm shadow-sm transition-all duration-150 cursor-not-allowed opacity-50" disabled>
                Load Hackathon Sample Document Array
              </button>
            </div>
          </div>
        </div>
      </main>
    </div>
  );
}
