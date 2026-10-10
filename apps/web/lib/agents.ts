// Shared shapes for governed agents (Go: internal/agentdefs) and their runs.

export type Risk = 'low' | 'medium' | 'high' | 'critical';
export type Outcome = 'allow' | 'approve' | 'deny';

export interface AgentVersion {
  version: number;
  instructions: string;
  tool_grants: string[];
  max_risk: Risk;
  approval_policy: Record<Risk, Outcome>;
  approver_roles: string[];
  approval_ttl_minutes: number;
  skill_ids?: string[];
}

export interface AgentDefinition {
  id: string;
  name: string;
  description: string;
  runtime: string;
  owner_id?: string;
  status: 'active' | 'paused' | 'archived';
  current_version: number;
  avatar: string;
  visibility: 'workspace' | 'private';
  created_at: string;
  updated_at: string;
  version?: AgentVersion;
}

export interface ActionOutcome {
  tool: string;
  status: 'executed' | 'waiting_for_approval' | 'denied' | 'failed' | string;
  approval_id?: string;
  action_id?: string;
  reason?: string;
}

export interface AgentTask {
  id: string;
  agent_definition_id?: string;
  agent_name: string;
  goal: string;
  status: 'pending' | 'running' | 'succeeded' | 'failed' | 'cancelled' | string;
  outputs?: { result?: string; action_outcomes?: ActionOutcome[]; [k: string]: unknown };
  error_msg?: string;
  duration_ms: number;
  created_at: string;
}

export const PRESETS: { key: string; label: string; detail: string }[] = [
  { key: 'supervised', label: 'Always asks first', detail: 'Reads and drafts on its own; anything that sends, changes, deletes or pays waits for your approval.' },
  { key: 'trusted', label: 'Trusted for routine work', detail: 'Also posts and files issues on its own; anything that leaves the company still needs approval.' },
  { key: 'observe', label: 'Read-only', detail: 'Reads and reports. It can’t take any action.' },
];

export const DEFAULT_TOOLS = ['breno:artifact_publish'];

export function presetOf(v?: AgentVersion): string {
  if (!v) return 'supervised';
  if (v.max_risk === 'low') return 'observe';
  if (v.approval_policy?.medium === 'allow') return 'trusted';
  return 'supervised';
}

export function presetLabel(v?: AgentVersion): string {
  return PRESETS.find((p) => p.key === presetOf(v))?.label ?? 'Always asks first';
}

export const OUTCOME_COPY: Record<string, string> = {
  executed: 'Done',
  waiting_for_approval: 'Waiting for approval',
  denied: 'Not allowed',
  failed: 'Failed',
};

export function avatarFor(a: Pick<AgentDefinition, 'avatar' | 'name'>): string {
  return a.avatar || a.name.slice(0, 1).toUpperCase();
}
