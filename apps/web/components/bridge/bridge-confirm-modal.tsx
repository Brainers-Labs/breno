"use client";

import React, { useState } from "react";
import { CheckCircle2 } from "lucide-react";

export interface BridgeConfirmModalProps {
  content?: string;
  sourceWorkspaceId?: string;
  targetWorkspaceId?: string;
  onClose?: () => void;
}

export function BridgeConfirmModal({
  content = "Discussing Acme deal and deliverables tomorrow",
  sourceWorkspaceId,
  targetWorkspaceId,
  onClose,
}: BridgeConfirmModalProps) {
  const [status, setStatus] = useState<"idle" | "detecting" | "propose" | "requesting" | "awaiting" | "done">("idle");
  const [message, setMessage] = useState<string>("");
  const [bridgeId, setBridgeId] = useState<string>("");

  const resolveWorkspaces = async () => {
    let src = sourceWorkspaceId;
    let tgt = targetWorkspaceId;
    if (!src || !tgt) {
      try {
        const res = await fetch("/api/workspaces");
        const data = await res.json();
        const list = Array.isArray(data) ? data : data?.data || [];
        if (list.length >= 2) {
          src = src || list[0].id || list[0].workspace_id || list[0].org_id;
          tgt = tgt || list[1].id || list[1].workspace_id || list[1].org_id;
        } else if (list.length === 1) {
          src = src || list[0].id || list[0].workspace_id || list[0].org_id;
          tgt = tgt || list[0].id || list[0].workspace_id || list[0].org_id;
        }
      } catch {
        /* empty */
      }
    }
    return { src, tgt };
  };

  const detect = async () => {
    setStatus("detecting");
    const { tgt } = await resolveWorkspaces();
    const res = await fetch("/api/context-bridge/detect", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ content, target_workspace_id: tgt }),
    });
    const data = await res.json();
    if (data.found) {
      setMessage(data.message);
      setStatus("propose");
    } else {
      setStatus("idle");
    }
  };

  const request = async () => {
    setStatus("requesting");
    const { src, tgt } = await resolveWorkspaces();
    const res = await fetch("/api/context-bridge/request", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        source_workspace_id: src,
        target_workspace_id: tgt,
        reason: content.slice(0, 200),
      }),
    });
    const data = await res.json();
    if (res.ok && data.id) {
      setBridgeId(data.id);
      setStatus("awaiting");
    }
  };

  const confirm = async () => {
    const res = await fetch(`/api/context-bridge/${bridgeId}/confirm`, { method: "POST" });
    if (res.ok) setStatus("done");
  };

  return (
    <div className="rounded-xl border p-4 space-y-3">
      <p className="text-sm font-semibold">Context Bridge — Personal → Work</p>
      <p className="text-xs text-secondary">
        Detects Acme-like entity in personal content and proposes using work context. Opt-in, audited, no standing merge.
      </p>
      {status === "idle" && (
        <button onClick={detect} className="rounded-md bg-action-primary text-action-primary-text px-3 py-1.5 text-xs">
          Check for bridgeable context
        </button>
      )}
      {status === "propose" && (
        <div className="space-y-2">
          <p className="text-xs bg-surface-subtle border border-hairline rounded p-2">{message}</p>
          <button onClick={request} className="rounded-md bg-action-primary text-action-primary-text px-3 py-1.5 text-xs">
            Request bridge
          </button>
        </div>
      )}
      {status === "awaiting" && (
        <div className="space-y-2">
          <p className="text-xs text-secondary">Bridge {bridgeId.slice(0, 8)} pending — explicit consent required.</p>
          <div className="flex gap-2">
            <button onClick={confirm} className="rounded-md bg-action-primary text-action-primary-text px-3 py-1.5 text-xs">
              Confirm and retrieve
            </button>
            <button onClick={onClose} className="rounded-md border border-hairline px-3 py-1.5 text-xs">
              Cancel
            </button>
          </div>
        </div>
      )}
      {status === "done" && (
        <p className="flex items-center gap-1 text-xs text-secondary">
          <CheckCircle2 className="w-3.5 h-3.5" aria-hidden="true" />
          Bridged — org context retrieved with audit trail.
        </p>
      )}
    </div>
  );
}

export default BridgeConfirmModal;
