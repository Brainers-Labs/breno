import { apiFetch } from './api';

export interface BriefingEvent {
  id: string;
  title: string;
  start_time: string;
  end_time: string;
  location?: string;
  meeting_url?: string;
  attendees?: string[];
}

export interface BriefingObligation {
  id: string;
  text: string;
  due?: string;
  artifact_id?: string;
  overdue: boolean;
}

export interface DailyBriefingData {
  date: string;
  greeting?: string;
  executive_summary?: string;
  schedule: BriefingEvent[];
  obligations: BriefingObligation[];
  recent_decisions?: string[];
  active_focus?: string[];
}

export interface PendingReminder {
  id: string;
  title: string;
  message?: string;
  due_at: string;
  status: string;
}

export interface UserProfile {
  id?: string;
  name: string;
  email?: string;
}

// Fallback data if backend is offline or user has no data yet
const DEFAULT_USER: UserProfile = {
  name: 'Ismail',
};

const DEFAULT_BRIEFING: DailyBriefingData = {
  date: new Date().toISOString().split('T')[0],
  greeting: "Here's what matters today.",
  executive_summary: 'You have 2 meetings and 3 critical obligations scheduled.',
  schedule: [
    {
      id: 'event-1',
      title: 'Product Sync',
      start_time: new Date(new Date().setHours(10, 0, 0, 0)).toISOString(),
      end_time: new Date(new Date().setHours(11, 0, 0, 0)).toISOString(),
      attendees: ['Sarah Chen', 'Alex Rivera'],
    },
    {
      id: 'event-2',
      title: 'Founders Lab',
      start_time: new Date(new Date().setHours(14, 0, 0, 0)).toISOString(),
      end_time: new Date(new Date().setHours(15, 0, 0, 0)).toISOString(),
      attendees: ['Elena Rostova'],
    },
  ],
  obligations: [
    { id: 'ob-1', text: 'Follow up on the proposal', overdue: false },
    { id: 'ob-2', text: 'Review the product feedback', overdue: false },
    { id: 'ob-3', text: 'Prepare for tomorrow’s meeting', overdue: false },
  ],
};

const DEFAULT_NOTICE = {
  id: 'notice-1',
  title: 'You mentioned following up with Ahmed tomorrow.',
  actionLabel: 'Remind me tomorrow',
  type: 'calendar',
};

export async function fetchUserProfile(): Promise<UserProfile> {
  try {
    const res = await apiFetch('/me');
    if (res.ok) {
      const json = await res.json();
      if (json?.data) {
        return {
          id: json.data.id,
          name: json.data.name || json.data.given_name || 'Ismail',
          email: json.data.email,
        };
      }
    }
  } catch {
    // Graceful offline/unauthenticated fallback
  }
  return DEFAULT_USER;
}

export async function fetchDailyBriefing(): Promise<DailyBriefingData> {
  try {
    const res = await apiFetch('/assistant/briefing/today');
    if (res.ok) {
      const json = await res.json();
      if (json?.data) {
        return {
          date: json.data.date || DEFAULT_BRIEFING.date,
          greeting: json.data.greeting || DEFAULT_BRIEFING.greeting,
          executive_summary: json.data.executive_summary || DEFAULT_BRIEFING.executive_summary,
          schedule: Array.isArray(json.data.schedule) && json.data.schedule.length > 0
            ? json.data.schedule
            : DEFAULT_BRIEFING.schedule,
          obligations: Array.isArray(json.data.obligations) && json.data.obligations.length > 0
            ? json.data.obligations
            : DEFAULT_BRIEFING.obligations,
        };
      }
    }
  } catch {
    // Fallback if not logged in
  }
  return DEFAULT_BRIEFING;
}

export async function fetchPendingReminders(): Promise<PendingReminder[]> {
  try {
    const res = await apiFetch('/reminders/pending');
    if (res.ok) {
      const json = await res.json();
      if (Array.isArray(json?.data)) {
        return json.data;
      }
    }
  } catch {
    // Fallback
  }
  return [];
}

export async function scheduleReminder(title: string, message: string, dueAt?: Date): Promise<boolean> {
  try {
    const res = await apiFetch('/reminders/', {
      method: 'POST',
      body: JSON.stringify({
        title,
        message,
        due_at: (dueAt || new Date(Date.now() + 24 * 60 * 60 * 1000)).toISOString(),
      }),
    });
    return res.ok;
  } catch {
    return false;
  }
}
