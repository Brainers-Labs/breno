// Skills (ADR-019): versioned organizational procedures.

export interface Step {
  text: string;
  tool?: string;
}

export interface Content {
  purpose: string;
  trigger: string;
  required_context: string[];
  required_tools: string[];
  steps: Step[];
  decision_rules: string[];
  exceptions: string[];
  approval_points: string[];
  expected_output: string;
  evidence_requirements: string[];
  success_metrics: string[];
}

export interface SkillVersion extends Content {
  id: string;
  skill_id: string;
  version: number;
  state: 'candidate' | 'approved' | 'rejected' | 'superseded';
  source: 'manual' | 'teach' | 'revert';
  source_ref: {
    notes?: string;
    transcript?: string;
    frames?: { at: string; description: string }[];
    restored_version?: number;
  };
  based_on_version?: number;
  created_by?: string;
  created_at: string;
  reviewed_by?: string;
  reviewed_at?: string;
  review_note?: string;
  last_validated_at?: string;
}

export interface Skill {
  id: string;
  name: string;
  owner_id?: string;
  status: 'active' | 'archived';
  approved_version?: number;
  latest_version: number;
  created_at: string;
  updated_at: string;
  approved?: SkillVersion;
  candidates: SkillVersion[];
}

export interface Envelope<T> {
  success: boolean;
  data?: T;
  error?: { code?: string; message?: string };
}

export const emptyContent = (): Content => ({
  purpose: '',
  trigger: '',
  required_context: [],
  required_tools: [],
  steps: [{ text: '' }],
  decision_rules: [],
  exceptions: [],
  approval_points: [],
  expected_output: '',
  evidence_requirements: [],
  success_metrics: [],
});

export const listFields: { key: keyof Content; label: string }[] = [
  { key: 'required_context', label: 'Required context' },
  { key: 'decision_rules', label: 'Decision rules' },
  { key: 'exceptions', label: 'Exceptions' },
  { key: 'approval_points', label: 'Approval points' },
  { key: 'evidence_requirements', label: 'Evidence required' },
  { key: 'success_metrics', label: 'Success metrics' },
];

export function ago(iso?: string): string {
  if (!iso) return '';
  const mins = Math.round((Date.now() - new Date(iso).getTime()) / 60000);
  if (mins < 1) return 'just now';
  if (mins < 60) return `${mins}m ago`;
  if (mins < 48 * 60) return `${Math.round(mins / 60)}h ago`;
  return `${Math.round(mins / 1440)}d ago`;
}
