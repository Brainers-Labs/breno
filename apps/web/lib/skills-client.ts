import { AgentDefinition, presetOf } from '@/lib/agents';

export interface SkillVersion {
  version: number;
  state: string;
  purpose: string;
  body_md?: string;
  steps?: { text: string; tool?: string }[];
}

export interface WorkspaceSkill {
  id: string;
  name: string;
  category: string;
  description: string;
  library_key?: string;
  status: string;
  approved_version?: number;
  latest_version: number;
  approved?: SkillVersion;
  candidates: SkillVersion[];
}

/** Adds an approved skill to an agent (a new agent version). */
export async function enableSkillForAgent(skillId: string, agentId: string): Promise<void> {
  const res = await fetch(`/api/agents/definitions/${agentId}`);
  const d = await res.json();
  if (!res.ok) throw new Error(d.error?.message || 'Agent not found');
  const a = d.data as AgentDefinition;
  const v = a.version;
  const skillIDs = Array.from(new Set([...(v?.skill_ids ?? []), skillId]));
  const put = await fetch(`/api/agents/definitions/${agentId}`, {
    method: 'PUT',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({
      name: a.name, avatar: a.avatar, visibility: a.visibility, runtime: a.runtime,
      instructions: v?.instructions ?? '', preset: presetOf(v), tool_grants: v?.tool_grants ?? [],
      skill_ids: skillIDs, approver_roles: v?.approver_roles?.length ? v.approver_roles : ['owner', 'admin'],
      approval_ttl_minutes: v?.approval_ttl_minutes || 1440,
    }),
  });
  const pd = await put.json().catch(() => ({}));
  if (!put.ok) throw new Error(pd.error?.message || 'Could not add the skill to the agent');
}

/** Splits SKILL.md into front matter fields and body. */
export function parseSkillMD(src: string): { fields: Record<string, string>; body: string } {
  const text = src.replace(/\r\n/g, '\n');
  const fields: Record<string, string> = {};
  if (!text.startsWith('---\n')) return { fields, body: text.trim() };
  const end = text.indexOf('\n---', 4);
  if (end < 0) return { fields, body: text.trim() };
  for (const line of text.slice(4, end).split('\n')) {
    const i = line.indexOf(':');
    if (i > 0) fields[line.slice(0, i).trim().toLowerCase()] = line.slice(i + 1).trim().replace(/^["']|["']$/g, '');
  }
  const rest = text.slice(end + 4);
  return { fields, body: rest.slice(rest.indexOf('\n') + 1).trim() };
}
