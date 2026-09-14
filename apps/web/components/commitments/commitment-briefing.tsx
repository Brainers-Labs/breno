"use client";

import React, { useEffect, useState } from "react";
import { ConfirmExecute } from "@/components/actions/confirm-execute";
import { Zap, ChevronDown, ChevronUp } from "lucide-react";

interface Commitment {
  id: string;
  text: string;
  due?: string;
  artifactID?: string;
}

export interface CommitmentBriefingProps {
  horizon?: string;
}

export function CommitmentBriefing({ horizon = "24h" }: CommitmentBriefingProps) {
  const [items, setItems] = useState<Commitment[]>([]);
  const [loading, setLoading] = useState(true);
  const [activeActionId, setActiveActionId] = useState<string | null>(null);

  useEffect(() => {
    (async () => {
      try {
        const res = await fetch(`/api/commitments/due?horizon=${horizon}`);
        const data = await res.json();
        if (Array.isArray(data)) setItems(data);
        else if (Array.isArray(data.data)) setItems(data.data);
      } catch {
        /* empty */
      } finally {
        setLoading(false);
      }
    })();
  }, [horizon]);

  if (loading) return <p className="text-xs text-slate-500">Loading commitments…</p>;
  if (items.length === 0) return <p className="text-xs text-slate-500">No commitments due within {horizon}.</p>;

  return (
    <div className="rounded-xl border p-4 space-y-2">
      <p className="text-sm font-semibold">Commitments — Due within {horizon} (suggest, not auto-send)</p>
      <ul className="space-y-2">
        {items.map((c) => (
          <li key={c.id} className="rounded border p-2 text-xs space-y-2">
            <div className="flex items-start justify-between gap-2">
              <div>
                <p className="font-medium">{c.text}</p>
                {c.due && <p className="text-slate-500">Due: {new Date(c.due).toLocaleString()}</p>}
                {c.artifactID && <p className="text-emerald-600">Artifact: {c.artifactID}</p>}
              </div>
              <button
                type="button"
                onClick={() => setActiveActionId(activeActionId === c.id ? null : c.id)}
                className="flex items-center gap-1 text-[11px] font-medium text-indigo-600 dark:text-indigo-400 bg-indigo-50 dark:bg-indigo-950/40 px-2 py-1 rounded hover:bg-indigo-100 transition"
              >
                <Zap className="w-3 h-3" />
                Action
                {activeActionId === c.id ? <ChevronUp className="w-3 h-3" /> : <ChevronDown className="w-3 h-3" />}
              </button>
            </div>
            {activeActionId === c.id && (
              <div className="mt-2 pt-2 border-t">
                <ConfirmExecute
                  connectorKey="slack"
                  actionName="slack_post"
                  payload={{ text: c.text, channel: "#general", sensitivity: "internal" }}
                />
              </div>
            )}
          </li>
        ))}
      </ul>
    </div>
  );
}

export default CommitmentBriefing;
