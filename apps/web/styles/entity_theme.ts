export const ENTITY_THEME: Record<string, { color: string; border: string; bg: string }> = {
  PERSON: { color: '#6366f1', border: '#4f46e5', bg: 'rgba(99, 102, 241, 0.15)' },
  ORGANIZATION: { color: '#8b5cf6', border: '#7c3aed', bg: 'rgba(139, 92, 246, 0.15)' },
  PROJECT: { color: '#06b6d4', border: '#0891b2', bg: 'rgba(6, 182, 212, 0.15)' },
  TECHNOLOGY: { color: '#22c55e', border: '#16a34a', bg: 'rgba(34, 197, 94, 0.15)' },
  POLICY: { color: '#f59e0b', border: '#d97706', bg: 'rgba(245, 158, 11, 0.15)' },
  TEAM: { color: '#ec4899', border: '#db2777', bg: 'rgba(236, 72, 153, 0.15)' },
  MEETING: { color: '#f97316', border: '#ea580c', bg: 'rgba(249, 115, 22, 0.15)' },
  DATE: { color: '#64748b', border: '#475569', bg: 'rgba(100, 116, 139, 0.15)' },
  SKILL: { color: '#14b8a6', border: '#0d9488', bg: 'rgba(20, 184, 166, 0.15)' },
  LOCATION: { color: '#3b82f6', border: '#2563eb', bg: 'rgba(59, 130, 246, 0.15)' },
  DEPARTMENT: { color: '#a855f7', border: '#9333ea', bg: 'rgba(168, 85, 247, 0.15)' },
  PRODUCT: { color: '#ef4444', border: '#dc2626', bg: 'rgba(239, 68, 68, 0.15)' },
  DOCUMENT: { color: '#84cc16', border: '#65a30d', bg: 'rgba(132, 204, 22, 0.15)' },
  EVENT: { color: '#fb923c', border: '#f97316', bg: 'rgba(251, 146, 60, 0.15)' },
  CUSTOM: { color: '#94a3b8', border: '#64748b', bg: 'rgba(148, 163, 184, 0.15)' },
};

export const getEntityStyle = (type: string) => {
  return ENTITY_THEME[type.toUpperCase()] || ENTITY_THEME.CUSTOM;
};
