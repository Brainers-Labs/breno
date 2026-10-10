"use client";

import React, { useState } from "react";
import { CheckCircle2, XCircle } from "lucide-react";

export interface ConfirmExecuteProps {
  workspaceId?: string;
  connectorKey?: string;
  actionName?: string;
  payload?: Record<string, unknown>;
}

export function ConfirmExecute({
  workspaceId,
  connectorKey = "slack",
  actionName = "slack_post",
  payload = { text: "Proposal ready", channel: "#general", sensitivity: "internal" },
}: ConfirmExecuteProps) {
  const [status, setStatus] = useState<"idle" | "requested" | "approved" | "executed" | "error">("idle");
  const [actionId, setActionId] = useState<string>("");

  const request = async () => {
    let wsId = workspaceId;
    if (!wsId) {
      try {
        const wsRes = await fetch("/api/workspaces");
        const wsData = await wsRes.json();
        const list = Array.isArray(wsData) ? wsData : wsData?.data || [];
        if (list.length > 0) {
          wsId = list[0].id || list[0].workspace_id || list[0].org_id;
        }
      } catch {
        /* empty */
      }
    }
    if (!wsId) {
      setStatus("error");
      return;
    }
    const res = await fetch("/api/actions/request", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ workspace_id: wsId, connector_key: connectorKey, action: actionName, payload }),
    });
    const data = await res.json();
    if (res.ok && data.id) {
      setActionId(data.id);
      setStatus("requested");
    } else {
      setStatus("error");
    }
  };

  const confirm = async () => {
    const res = await fetch(`/api/actions/${actionId}/confirm`, { method: "POST" });
    if (res.ok) setStatus("approved");
  };

  const execute = async () => {
    const res = await fetch(`/api/actions/${actionId}/execute`, { method: "POST" });
    if (res.ok) setStatus("executed");
  };

  return (
    <div className="rounded-xl border p-4 space-y-3">
      <p className="text-sm font-semibold">Actions — Gated write-back (org: slack, personal: denied)</p>
      <p className="text-xs text-secondary">
        Ladder 0-3 only, workspace allow-list, sensitivity grant, audit trail. Personal Slack → 403 TOOL_NOT_ALLOWED.
      </p>
      {status === "idle" && (
        <button onClick={request} className="rounded-md bg-action-primary text-action-primary-text px-3 py-1.5 text-xs">
          Request action
        </button>
      )}
      {status === "requested" && (
        <button onClick={confirm} className="rounded-md bg-action-primary text-action-primary-text px-3 py-1.5 text-xs">
          Confirm (same actor, still member)
        </button>
      )}
      {status === "approved" && (
        <button onClick={execute} className="rounded-md bg-action-primary text-action-primary-text px-3 py-1.5 text-xs">
          Execute
        </button>
      )}
      {status === "executed" && (
        <p className="flex items-center gap-1 text-xs text-secondary">
          <CheckCircle2 className="w-3.5 h-3.5" aria-hidden="true" />
          Executed — audit action.executed recorded.
        </p>
      )}
      {status === "error" && (
        <p className="flex items-center gap-1 text-xs text-secondary">
          <XCircle className="w-3.5 h-3.5" aria-hidden="true" />
          Denied — check workspace tool allow-list or sensitivity grant.
        </p>
      )}
    </div>
  );
}

export default ConfirmExecute;
