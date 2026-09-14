"use client";

import React, { useCallback, useEffect, useState } from "react";
import {
  AlertCircle,
  Calendar,
  Check,
  CheckCircle2,
  Clock,
  ExternalLink,
  GitBranch,
  Mail,
  MessageSquare,
  Play,
  Plus,
  RefreshCw,
  Send,
  Shield,
  ShieldAlert,
  Sparkles,
  X,
  XCircle,
  Zap,
} from "lucide-react";
import { useAuth } from "@/contexts/auth-context";

interface ActionItem {
  id: string;
  workspace_id: string;
  actor_id: string;
  connector_key: string;
  action_name: string;
  payload: Record<string, any>;
  status: "pending" | "requires_approval" | "approved" | "executed" | "denied";
  ladder_level: number;
  result?: Record<string, any>;
  created_at: string;
  approved_at?: string;
  executed_at?: string;
  updated_at: string;
}

export default function ActionsPage() {
  const { user } = useAuth();
  const [actions, setActions] = useState<ActionItem[]>([]);
  const [loading, setLoading] = useState(true);
  const [activeTab, setActiveTab] = useState<"pending" | "approved" | "executed" | "denied" | "all">("pending");
  const [processingId, setProcessingId] = useState<string | null>(null);
  const [feedback, setFeedback] = useState<{ msg: string; type: "success" | "error" } | null>(null);
  const [showPrepareModal, setShowPrepareModal] = useState(false);
  const [workspaceId, setWorkspaceId] = useState<string>("");

  // Prepare modal form state
  const [prepareConnector, setPrepareConnector] = useState("slack");
  const [prepareAction, setPrepareAction] = useState("slack_post");
  const [preparePrompt, setPreparePrompt] = useState("");
  const [prepareContext, setPrepareContext] = useState("");
  const [preparing, setPreparing] = useState(false);

  // Deny confirmation dialog state
  const [denyActionItem, setDenyActionItem] = useState<ActionItem | null>(null);
  const [denying, setDenying] = useState(false);

  const fetchWorkspace = useCallback(async () => {
    try {
      const res = await fetch("/api/workspaces");
      if (!res.ok) return;
      const data = await res.json();
      const list = Array.isArray(data) ? data : data?.data || [];
      if (list.length > 0) {
        const id = list[0].id || list[0].workspace_id || list[0].org_id;
        setWorkspaceId(id);
      }
    } catch {
      /* ignore */
    }
  }, []);

  const loadActions = useCallback(async () => {
    setLoading(true);
    try {
      const url = workspaceId ? `/api/actions?workspace_id=${workspaceId}` : "/api/actions";
      const res = await fetch(url);
      if (res.ok) {
        const json = await res.json();
        const list = Array.isArray(json) ? json : json?.data || [];
        setActions(list);
      }
    } catch {
      setFeedback({ msg: "Could not load actions", type: "error" });
    } finally {
      setLoading(false);
    }
  }, [workspaceId]);

  useEffect(() => {
    fetchWorkspace();
  }, [fetchWorkspace]);

  useEffect(() => {
    loadActions();
  }, [loadActions]);

  const handleConnectorChange = (conn: string) => {
    setPrepareConnector(conn);
    switch (conn) {
      case "slack":
        setPrepareAction("slack_post");
        break;
      case "gmail":
      case "email":
        setPrepareAction("email_send");
        break;
      case "calendar":
        setPrepareAction("calendar_create");
        break;
      case "github":
        setPrepareAction("github_issue_create");
        break;
      case "jira":
        setPrepareAction("jira_issue_create");
        break;
      default:
        setPrepareAction("slack_post");
    }
  };

  const handleApprove = async (actionId: string, executeImmediately = false) => {
    setProcessingId(actionId);
    setFeedback(null);
    try {
      const confRes = await fetch(`/api/actions/${actionId}/confirm`, { method: "POST" });
      if (!confRes.ok) {
        const err = await confRes.json().catch(() => ({}));
        throw new Error(err.message || "Failed to approve action");
      }

      if (executeImmediately) {
        const execRes = await fetch(`/api/actions/${actionId}/execute`, { method: "POST" });
        if (!execRes.ok) {
          const err = await execRes.json().catch(() => ({}));
          throw new Error(err.message || "Approved, but execution failed");
        }
        setFeedback({ msg: "Action successfully approved & executed!", type: "success" });
      } else {
        setFeedback({ msg: "Action approved and queued for execution", type: "success" });
      }
      await loadActions();
    } catch (err: any) {
      setFeedback({ msg: err.message || "Failed to process action", type: "error" });
    } finally {
      setProcessingId(null);
    }
  };

  const handleExecute = async (actionId: string) => {
    setProcessingId(actionId);
    setFeedback(null);
    try {
      const res = await fetch(`/api/actions/${actionId}/execute`, { method: "POST" });
      if (!res.ok) {
        const err = await res.json().catch(() => ({}));
        throw new Error(err.message || "Execution failed");
      }
      setFeedback({ msg: "Action executed successfully!", type: "success" });
      await loadActions();
    } catch (err: any) {
      setFeedback({ msg: err.message || "Execution failed", type: "error" });
    } finally {
      setProcessingId(null);
    }
  };

  const handleDeny = async () => {
    if (!denyActionItem) return;
    setDenying(true);
    try {
      const res = await fetch(`/api/actions/${denyActionItem.id}/deny`, { method: "POST" });
      if (!res.ok) {
        const err = await res.json().catch(() => ({}));
        throw new Error(err.message || "Failed to deny action");
      }
      setFeedback({ msg: "Action denied and cancelled", type: "success" });
      setDenyActionItem(null);
      await loadActions();
    } catch (err: any) {
      setFeedback({ msg: err.message || "Denial failed", type: "error" });
    } finally {
      setDenying(false);
    }
  };

  const handlePrepare = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!preparePrompt) return;
    setPreparing(true);
    setFeedback(null);
    try {
      const targetWs = workspaceId;
      const res = await fetch("/api/actions/prepare", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          workspace_id: targetWs,
          connector_key: prepareConnector,
          action: prepareAction,
          prompt: preparePrompt,
          context: prepareContext,
        }),
      });
      if (!res.ok) {
        const err = await res.json().catch(() => ({}));
        throw new Error(err.message || "Failed to prepare action draft");
      }
      setFeedback({ msg: "Level 2 draft prepared! Awaiting human review below.", type: "success" });
      setShowPrepareModal(false);
      setPreparePrompt("");
      setPrepareContext("");
      await loadActions();
    } catch (err: any) {
      setFeedback({ msg: err.message || "Preparation failed", type: "error" });
    } finally {
      setPreparing(false);
    }
  };

  const filteredActions = actions.filter((a) => {
    if (activeTab === "pending") return a.status === "requires_approval" || a.status === "pending";
    if (activeTab === "approved") return a.status === "approved";
    if (activeTab === "executed") return a.status === "executed";
    if (activeTab === "denied") return a.status === "denied";
    return true;
  });

  const pendingCount = actions.filter((a) => a.status === "requires_approval" || a.status === "pending").length;

  return (
    <div className="max-w-6xl mx-auto px-4 py-8 space-y-6">
      {/* Header Banner */}
      <div className="flex flex-col sm:flex-row sm:items-center sm:justify-between gap-4 pb-6 border-b border-ink-150 dark:border-ink-800">
        <div>
          <div className="flex items-center gap-3">
            <h1 className="text-2xl font-bold tracking-tight text-ink-900 dark:text-paper-50 flex items-center gap-2">
              <Zap className="h-6 w-6 text-amber-500 fill-amber-500/20" />
              Actions & Approvals
            </h1>
            <span className="inline-flex items-center px-2.5 py-0.5 rounded-full text-xs font-semibold bg-emerald-50 dark:bg-emerald-950/50 text-emerald-700 dark:text-emerald-300 border border-emerald-200 dark:border-emerald-800">
              Ladder Gate: Levels 0–3 Active
            </span>
          </div>
          <p className="mt-1 text-sm text-ink-500 dark:text-ink-400">
            Controlled write-back execution for external tools. Prepared drafts require human confirmation before execution.
          </p>
        </div>

        <div className="flex items-center gap-3">
          <button
            onClick={() => loadActions()}
            disabled={loading}
            className="p-2 rounded-lg border border-ink-200 dark:border-ink-700 text-ink-600 dark:text-ink-300 hover:bg-ink-50 dark:hover:bg-ink-800 transition disabled:opacity-50"
            title="Refresh actions"
          >
            <RefreshCw className={`h-4 w-4 ${loading ? "animate-spin" : ""}`} />
          </button>
          <button
            onClick={() => setShowPrepareModal(true)}
            className="flex items-center gap-2 px-4 py-2 rounded-lg bg-indigo-600 hover:bg-indigo-700 text-white font-medium text-sm transition shadow-sm"
          >
            <Plus className="h-4 w-4" />
            Prepare Action (Draft)
          </button>
        </div>
      </div>

      {/* Autonomy Ladder Reference Cards */}
      <div className="grid grid-cols-2 md:grid-cols-4 gap-3">
        <div className="rounded-lg border border-ink-150 dark:border-ink-800 bg-white/50 dark:bg-ink-900/50 p-3">
          <div className="text-[11px] font-bold text-ink-400 uppercase">Level 0</div>
          <div className="text-sm font-semibold text-ink-800 dark:text-ink-200 mt-0.5">Observe</div>
          <p className="text-xs text-ink-500 mt-1">Passive indexing and comprehension without action.</p>
        </div>
        <div className="rounded-lg border border-ink-150 dark:border-ink-800 bg-white/50 dark:bg-ink-900/50 p-3">
          <div className="text-[11px] font-bold text-sky-500 uppercase">Level 1</div>
          <div className="text-sm font-semibold text-ink-800 dark:text-ink-200 mt-0.5">Suggest</div>
          <p className="text-xs text-ink-500 mt-1">Proactive notification suggestions in your inbox.</p>
        </div>
        <div className="rounded-lg border border-amber-200 dark:border-amber-900/60 bg-amber-50/40 dark:bg-amber-950/20 p-3">
          <div className="text-[11px] font-bold text-amber-600 dark:text-amber-400 uppercase">Level 2</div>
          <div className="text-sm font-semibold text-amber-900 dark:text-amber-200 mt-0.5">Prepare</div>
          <p className="text-xs text-amber-700/80 dark:text-amber-400/80 mt-1">Generates complete drafts awaiting approval.</p>
        </div>
        <div className="rounded-lg border border-indigo-200 dark:border-indigo-900/60 bg-indigo-50/40 dark:bg-indigo-950/20 p-3">
          <div className="text-[11px] font-bold text-indigo-600 dark:text-indigo-400 uppercase">Level 3</div>
          <div className="text-sm font-semibold text-indigo-900 dark:text-indigo-200 mt-0.5">Ask Approval</div>
          <p className="text-xs text-indigo-700/80 dark:text-indigo-400/80 mt-1">Strict human gate: executes only after confirmation.</p>
        </div>
      </div>

      {/* Feedback Alert */}
      {feedback && (
        <div
          className={`flex items-center justify-between p-3 rounded-lg text-sm ${
            feedback.type === "success"
              ? "bg-emerald-50 dark:bg-emerald-950/40 text-emerald-800 dark:text-emerald-200 border border-emerald-200 dark:border-emerald-800"
              : "bg-rose-50 dark:bg-rose-950/40 text-rose-800 dark:text-rose-200 border border-rose-200 dark:border-rose-800"
          }`}
        >
          <div className="flex items-center gap-2">
            {feedback.type === "success" ? <CheckCircle2 className="h-4 w-4 text-emerald-600" /> : <AlertCircle className="h-4 w-4 text-rose-600" />}
            <span>{feedback.msg}</span>
          </div>
          <button onClick={() => setFeedback(null)} className="p-1 hover:opacity-75">
            <X className="h-4 w-4" />
          </button>
        </div>
      )}

      {/* Tabs */}
      <div className="flex items-center gap-2 border-b border-ink-150 dark:border-ink-800">
        {[
          { id: "pending", label: "Pending Approval", count: pendingCount },
          { id: "approved", label: "Approved" },
          { id: "executed", label: "Executed" },
          { id: "denied", label: "Denied" },
          { id: "all", label: "All History" },
        ].map((tab) => (
          <button
            key={tab.id}
            onClick={() => setActiveTab(tab.id as any)}
            className={`flex items-center gap-2 px-4 py-2.5 text-sm font-medium border-b-2 transition ${
              activeTab === tab.id
                ? "border-indigo-600 text-indigo-600 dark:text-indigo-400"
                : "border-transparent text-ink-500 hover:text-ink-900 dark:hover:text-paper-100"
            }`}
          >
            {tab.label}
            {tab.count !== undefined && tab.count > 0 && (
              <span className="px-2 py-0.5 text-xs rounded-full bg-amber-100 dark:bg-amber-900/60 text-amber-800 dark:text-amber-200 font-bold">
                {tab.count}
              </span>
            )}
          </button>
        ))}
      </div>

      {/* Action List */}
      {loading ? (
        <div className="py-16 text-center text-ink-500">
          <RefreshCw className="h-6 w-6 animate-spin mx-auto mb-2 text-indigo-600" />
          <p className="text-sm">Loading actions...</p>
        </div>
      ) : filteredActions.length === 0 ? (
        <div className="py-16 text-center rounded-xl border border-dashed border-ink-200 dark:border-ink-800 p-8">
          <ShieldAlert className="h-10 w-10 text-ink-300 dark:text-ink-600 mx-auto mb-3" />
          <h3 className="text-base font-semibold text-ink-800 dark:text-ink-200">No actions found</h3>
          <p className="text-sm text-ink-500 mt-1 max-w-sm mx-auto">
            {activeTab === "pending"
              ? "All actions have been reviewed. When autonomous agents prepare tasks or request write-backs, they will appear here."
              : `No actions currently match the '${activeTab}' filter.`}
          </p>
        </div>
      ) : (
        <div className="grid gap-4">
          {filteredActions.map((action) => (
            <ActionCard
              key={action.id}
              action={action}
              isProcessing={processingId === action.id}
              onApprove={(id) => handleApprove(id, true)}
              onApproveOnly={(id) => handleApprove(id, false)}
              onExecute={handleExecute}
              onDenyOpen={(act) => setDenyActionItem(act)}
            />
          ))}
        </div>
      )}

      {/* Prepare Draft Modal */}
      {showPrepareModal && (
        <div className="fixed inset-0 z-50 bg-black/50 backdrop-blur-sm flex items-center justify-center p-4">
          <div className="bg-white dark:bg-ink-900 rounded-xl max-w-lg w-full border border-ink-200 dark:border-ink-800 shadow-xl overflow-hidden animate-in fade-in zoom-in-95">
            <div className="flex items-center justify-between px-6 py-4 border-b border-ink-150 dark:border-ink-800">
              <div className="flex items-center gap-2">
                <Sparkles className="h-5 w-5 text-indigo-600" />
                <h3 className="font-semibold text-ink-900 dark:text-paper-50">Prepare Level 2 Action Draft</h3>
              </div>
              <button onClick={() => setShowPrepareModal(false)} className="p-1 hover:opacity-75">
                <X className="h-4 w-4" />
              </button>
            </div>

            <form onSubmit={handlePrepare} className="p-6 space-y-4">
              <div>
                <label className="text-xs font-bold uppercase text-ink-500">Connector Tool</label>
                <div className="grid grid-cols-3 gap-2 mt-1.5">
                  {[
                    { id: "slack", label: "Slack", icon: MessageSquare },
                    { id: "gmail", label: "Gmail", icon: Mail },
                    { id: "calendar", label: "Calendar", icon: Calendar },
                    { id: "github", label: "GitHub", icon: GitBranch },
                    { id: "jira", label: "Jira", icon: Zap },
                  ].map((c) => (
                    <button
                      key={c.id}
                      type="button"
                      onClick={() => handleConnectorChange(c.id)}
                      className={`flex items-center gap-2 p-2.5 rounded-lg border text-xs font-semibold transition ${
                        prepareConnector === c.id
                          ? "border-indigo-600 bg-indigo-50 dark:bg-indigo-950/40 text-indigo-700 dark:text-indigo-300"
                          : "border-ink-200 dark:border-ink-700 text-ink-600 dark:text-ink-400 hover:border-ink-400"
                      }`}
                    >
                      <c.icon className="h-4 w-4" />
                      {c.label}
                    </button>
                  ))}
                </div>
              </div>

              <div>
                <label className="text-xs font-bold uppercase text-ink-500">Action Type</label>
                <input
                  type="text"
                  readOnly
                  value={prepareAction}
                  className="mt-1.5 w-full px-3 py-2 text-xs rounded-lg border border-ink-150 dark:border-ink-800 bg-ink-50 dark:bg-ink-800/50 text-ink-500"
                />
              </div>

              <div>
                <label className="text-xs font-bold uppercase text-ink-500">Prompt / Goal</label>
                <textarea
                  required
                  rows={3}
                  value={preparePrompt}
                  onChange={(e) => setPreparePrompt(e.target.value)}
                  placeholder="e.g. Schedule meeting with customer team tomorrow at 2 PM to discuss contract renewal"
                  className="mt-1.5 w-full px-3 py-2 text-sm rounded-lg border border-ink-200 dark:border-ink-700 bg-transparent text-ink-900 dark:text-paper-50 focus:border-indigo-500 outline-none"
                />
              </div>

              <div>
                <label className="text-xs font-bold uppercase text-ink-500">Context / Notes (Optional)</label>
                <textarea
                  rows={2}
                  value={prepareContext}
                  onChange={(e) => setPrepareContext(e.target.value)}
                  placeholder="Any background context or constraints"
                  className="mt-1.5 w-full px-3 py-2 text-sm rounded-lg border border-ink-200 dark:border-ink-700 bg-transparent text-ink-900 dark:text-paper-50 focus:border-indigo-500 outline-none"
                />
              </div>

              <div className="flex items-center justify-end gap-3 pt-3 border-t border-ink-150 dark:border-ink-800">
                <button
                  type="button"
                  onClick={() => setShowPrepareModal(false)}
                  className="px-4 py-2 text-xs font-medium text-ink-600 hover:text-ink-900"
                >
                  Cancel
                </button>
                <button
                  type="submit"
                  disabled={preparing}
                  className="flex items-center gap-2 px-4 py-2 rounded-lg bg-indigo-600 text-white font-medium text-xs hover:bg-indigo-700 transition disabled:opacity-50"
                >
                  {preparing ? <RefreshCw className="h-3.5 w-3.5 animate-spin" /> : <Sparkles className="h-3.5 w-3.5" />}
                  {preparing ? "Synthesizing Draft..." : "Synthesize Draft (L2)"}
                </button>
              </div>
            </form>
          </div>
        </div>
      )}

      {/* Deny Confirmation Modal */}
      {denyActionItem && (
        <div className="fixed inset-0 z-50 bg-black/50 backdrop-blur-sm flex items-center justify-center p-4">
          <div className="bg-white dark:bg-ink-900 rounded-xl max-w-md w-full border border-ink-200 dark:border-ink-800 shadow-xl p-6 space-y-4">
            <div className="flex items-center gap-3 text-rose-600">
              <XCircle className="h-6 w-6" />
              <h3 className="font-semibold text-base text-ink-900 dark:text-paper-50">Reject Proposed Action?</h3>
            </div>
            <p className="text-sm text-ink-600 dark:text-ink-400">
              This will transition action <strong>{denyActionItem.action_name}</strong> to <code>denied</code> status. It will not be executed.
            </p>
            <div className="flex items-center justify-end gap-3 pt-2">
              <button
                type="button"
                onClick={() => setDenyActionItem(null)}
                className="px-4 py-2 text-xs font-medium text-ink-600 hover:text-ink-900"
              >
                Cancel
              </button>
              <button
                type="button"
                disabled={denying}
                onClick={handleDeny}
                className="px-4 py-2 rounded-lg bg-rose-600 hover:bg-rose-700 text-white text-xs font-semibold transition disabled:opacity-50"
              >
                {denying ? "Denying..." : "Deny Action"}
              </button>
            </div>
          </div>
        </div>
      )}
    </div>
  );
}

function ActionCard({
  action,
  isProcessing,
  onApprove,
  onApproveOnly,
  onExecute,
  onDenyOpen,
}: {
  action: ActionItem;
  isProcessing: boolean;
  onApprove: (id: string) => void;
  onApproveOnly: (id: string) => void;
  onExecute: (id: string) => void;
  onDenyOpen: (act: ActionItem) => void;
}) {
  const [expanded, setExpanded] = useState(false);

  const getConnectorBadge = (key: string) => {
    switch (key) {
      case "slack":
        return { label: "Slack", icon: MessageSquare, color: "text-purple-600 bg-purple-50 dark:bg-purple-950/40 border-purple-200 dark:border-purple-800" };
      case "gmail":
      case "email":
        return { label: "Gmail", icon: Mail, color: "text-rose-600 bg-rose-50 dark:bg-rose-950/40 border-rose-200 dark:border-rose-800" };
      case "calendar":
        return { label: "Google Calendar", icon: Calendar, color: "text-blue-600 bg-blue-50 dark:bg-blue-950/40 border-blue-200 dark:border-blue-800" };
      case "github":
        return { label: "GitHub", icon: GitBranch, color: "text-slate-700 bg-slate-100 dark:bg-slate-800 border-slate-300 dark:border-slate-700" };
      case "jira":
        return { label: "Jira", icon: Zap, color: "text-blue-700 bg-blue-50 dark:bg-blue-950/40 border-blue-300 dark:border-blue-800" };
      default:
        return { label: key, icon: Shield, color: "text-ink-600 bg-ink-100 border-ink-200" };
    }
  };

  const getLevelBadge = (level: number) => {
    switch (level) {
      case 0:
        return <span className="px-2 py-0.5 text-[11px] rounded font-medium bg-slate-100 text-slate-700 dark:bg-slate-800 dark:text-slate-300">L0: Observe</span>;
      case 1:
        return <span className="px-2 py-0.5 text-[11px] rounded font-medium bg-sky-100 text-sky-700 dark:bg-sky-900/60 dark:text-sky-300">L1: Suggest</span>;
      case 2:
        return <span className="px-2 py-0.5 text-[11px] rounded font-medium bg-amber-100 text-amber-800 dark:bg-amber-900/60 dark:text-amber-200">L2: Prepared Draft</span>;
      case 3:
      default:
        return <span className="px-2 py-0.5 text-[11px] rounded font-medium bg-rose-100 text-rose-800 dark:bg-rose-900/60 dark:text-rose-200">L3: Approval Required</span>;
    }
  };

  const getStatusPill = (status: string) => {
    switch (status) {
      case "requires_approval":
      case "pending":
        return <span className="px-2.5 py-1 text-xs font-semibold rounded-full bg-amber-100 dark:bg-amber-950/60 text-amber-800 dark:text-amber-300">Awaiting Approval</span>;
      case "approved":
        return <span className="px-2.5 py-1 text-xs font-semibold rounded-full bg-blue-100 dark:bg-blue-950/60 text-blue-800 dark:text-blue-300">Approved</span>;
      case "executed":
        return <span className="px-2.5 py-1 text-xs font-semibold rounded-full bg-emerald-100 dark:bg-emerald-950/60 text-emerald-800 dark:text-emerald-300">Executed</span>;
      case "denied":
        return <span className="px-2.5 py-1 text-xs font-semibold rounded-full bg-rose-100 dark:bg-rose-950/60 text-rose-800 dark:text-rose-300">Denied</span>;
      default:
        return <span className="px-2.5 py-1 text-xs font-semibold rounded-full bg-ink-100 text-ink-700">{status}</span>;
    }
  };

  const badge = getConnectorBadge(action.connector_key);
  const isPending = action.status === "requires_approval" || action.status === "pending";
  const isApproved = action.status === "approved";

  return (
    <div className="rounded-xl border border-ink-150 dark:border-ink-800 bg-white dark:bg-ink-900/90 shadow-sm p-5 space-y-4 hover:border-ink-300 dark:hover:border-ink-700 transition">
      {/* Top row */}
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="flex items-center gap-3">
          <span className={`inline-flex items-center gap-1.5 px-3 py-1 rounded-lg border text-xs font-bold ${badge.color}`}>
            <badge.icon className="h-3.5 w-3.5" />
            {badge.label}
          </span>
          <span className="font-mono text-xs text-ink-500 font-semibold">{action.action_name}</span>
          {getLevelBadge(action.ladder_level)}
        </div>

        <div className="flex items-center gap-3">
          {getStatusPill(action.status)}
          <span className="text-xs text-ink-400 flex items-center gap-1">
            <Clock className="h-3.5 w-3.5" />
            {new Date(action.created_at).toLocaleString([], { dateStyle: "short", timeStyle: "short" })}
          </span>
        </div>
      </div>

      {/* Payload summary view */}
      <div className="bg-ink-050 dark:bg-ink-800/40 rounded-lg p-3.5 text-xs text-ink-700 dark:text-ink-300 space-y-1.5 border border-ink-100 dark:border-ink-800">
        {action.payload?.summary && (
          <div>
            <span className="font-bold text-ink-500">Summary: </span>
            <span className="font-semibold text-ink-900 dark:text-paper-100">{action.payload.summary}</span>
          </div>
        )}
        {action.payload?.subject && (
          <div>
            <span className="font-bold text-ink-500">Subject: </span>
            <span className="font-semibold text-ink-900 dark:text-paper-100">{action.payload.subject}</span>
          </div>
        )}
        {action.payload?.to && (
          <div>
            <span className="font-bold text-ink-500">To: </span>
            <span>{action.payload.to}</span>
          </div>
        )}
        {action.payload?.channel && (
          <div>
            <span className="font-bold text-ink-500">Channel: </span>
            <span>{action.payload.channel}</span>
          </div>
        )}
        {action.payload?.title && (
          <div>
            <span className="font-bold text-ink-500">Title: </span>
            <span className="font-semibold text-ink-900 dark:text-paper-100">{action.payload.title}</span>
          </div>
        )}
        {action.payload?.text && (
          <div className="pt-1 whitespace-pre-wrap font-sans text-ink-800 dark:text-ink-200">
            {action.payload.text}
          </div>
        )}
        {action.payload?.body && (
          <div className="pt-1 whitespace-pre-wrap font-sans text-ink-800 dark:text-ink-200 border-t border-ink-150 dark:border-ink-700/50 mt-1">
            {action.payload.body}
          </div>
        )}
        {action.payload?.description && (
          <div className="pt-1 whitespace-pre-wrap font-sans text-ink-800 dark:text-ink-200 border-t border-ink-150 dark:border-ink-700/50 mt-1">
            {action.payload.description}
          </div>
        )}
      </div>

      {/* Expand payload inspector */}
      {expanded && (
        <div className="space-y-3 pt-2">
          <div>
            <span className="text-[11px] font-bold text-ink-400 uppercase">Raw Payload JSON</span>
            <pre className="mt-1 p-3 rounded-lg bg-ink-950 text-paper-200 font-mono text-[11px] overflow-x-auto">
              {JSON.stringify(action.payload, null, 2)}
            </pre>
          </div>
          {action.result && (
            <div>
              <span className="text-[11px] font-bold text-emerald-500 uppercase">Execution Result</span>
              <pre className="mt-1 p-3 rounded-lg bg-ink-950 text-emerald-300 font-mono text-[11px] overflow-x-auto">
                {JSON.stringify(action.result, null, 2)}
              </pre>
            </div>
          )}
        </div>
      )}

      {/* Footer controls */}
      <div className="flex flex-wrap items-center justify-between gap-3 pt-2 border-t border-ink-100 dark:border-ink-800/80">
        <button
          type="button"
          onClick={() => setExpanded(!expanded)}
          className="text-xs text-ink-500 hover:text-ink-800 dark:hover:text-paper-100 font-medium transition"
        >
          {expanded ? "Hide raw JSON" : "Inspect payload JSON"}
        </button>

        <div className="flex items-center gap-2">
          {isPending && (
            <>
              <button
                type="button"
                disabled={isProcessing}
                onClick={() => onDenyOpen(action)}
                className="px-3 py-1.5 text-xs font-semibold rounded-lg border border-rose-200 dark:border-rose-900 text-rose-600 hover:bg-rose-50 dark:hover:bg-rose-950/40 transition disabled:opacity-50"
              >
                Deny
              </button>
              <button
                type="button"
                disabled={isProcessing}
                onClick={() => onApproveOnly(action.id)}
                className="px-3 py-1.5 text-xs font-semibold rounded-lg border border-ink-200 dark:border-ink-700 text-ink-700 dark:text-ink-200 hover:bg-ink-100 dark:hover:bg-ink-800 transition disabled:opacity-50"
              >
                Approve Only
              </button>
              <button
                type="button"
                disabled={isProcessing}
                onClick={() => onApprove(action.id)}
                className="flex items-center gap-1.5 px-4 py-1.5 text-xs font-bold rounded-lg bg-emerald-600 text-white hover:bg-emerald-700 shadow-sm transition disabled:opacity-50"
              >
                {isProcessing ? <RefreshCw className="h-3.5 w-3.5 animate-spin" /> : <Check className="h-3.5 w-3.5" />}
                Approve & Execute
              </button>
            </>
          )}

          {isApproved && (
            <button
              type="button"
              disabled={isProcessing}
              onClick={() => onExecute(action.id)}
              className="flex items-center gap-1.5 px-4 py-1.5 text-xs font-bold rounded-lg bg-blue-600 text-white hover:bg-blue-700 shadow-sm transition disabled:opacity-50"
            >
              {isProcessing ? <RefreshCw className="h-3.5 w-3.5 animate-spin" /> : <Play className="h-3.5 w-3.5" />}
              Execute Now
            </button>
          )}
        </div>
      </div>
    </div>
  );
}
