/**
 * Cookie consent — the registry, the record, and the gate.
 *
 * Three things live here, and they are deliberately separate:
 *
 *   1. `COOKIE_CATEGORIES` — the registry. Every cookie this site sets is
 *      listed, with its category. It is the single place to add the next one.
 *   2. the record — what the visitor chose, in a cookie of its own.
 *   3. `hasConsent()` — the gate. Nothing non-essential may be set without
 *      calling it first.
 *
 * The honest state of the site today is that the gate has nothing to gate: the
 * registry holds four cookies and every one of them is `essential`. Three are
 * the session cookies `lib/server/backend.ts` writes for sign-in; the fourth is
 * the record of the choice itself. There is
 * no analytics package in `package.json`, no tag manager, no third-party script
 * of any kind, and no cookie here is anything but a session or the record of a
 * choice. So the notice says exactly that, and the
 * two choices it offers mean the same thing *today* — which is why the copy
 * says so rather than implying a difference. The mechanism is real and the
 * description of it is true; when an analytics cookie is added it must be
 * registered below, and it will then be gated for real.
 *
 * A consent banner that silently does nothing is the failure mode AGENTS.md §3
 * is written against. This one is built so that the only way to add a
 * non-essential cookie is to also make it respect the choice.
 *
 * The counts are never written by hand: the notice and `/cookies` both render
 * from `essential.cookies` below, because a hand-kept number beside a registry
 * that grows is wrong the first time somebody adds a cookie.
 */

export const CONSENT_COOKIE = "breno_consent";

/** Bumping this invalidates every recorded choice and re-asks. */
export const CONSENT_VERSION = 1;

/** 180 days, the short end of the usual range, because the record is cheap to re-take. */
export const CONSENT_MAX_AGE = 60 * 60 * 24 * 180;

export type ConsentCategory = "essential" | "analytics";

export type CookieEntry = {
  /** The cookie's name as it appears in the browser. */
  name: string;
  /** What it is for, in one sentence a non-engineer can act on. */
  purpose: string;
  /** How long it lasts, as displayed. */
  lifetime: string;
  /**
   * Whether JavaScript on the page can read it back.
   *
   * This is the one attribute of a cookie a reader can act on directly, so it
   * is a field rather than a table column written by hand: a cookie that
   * carries a credential must be `false`, and saying so is the useful half of
   * the answer. `true` is not a defect — a preference marker readable by the
   * page is the point of it — but the reader is entitled to know which is
   * which.
   */
  scriptReadable: boolean;
};

export type CategoryEntry = {
  id: ConsentCategory;
  label: string;
  /** Shown in the notice and on /cookies. */
  description: string;
  /** An essential category cannot be switched off and is not offered as a choice. */
  required: boolean;
  cookies: CookieEntry[];
};

/**
 * The registry. This is the source of truth for the table on `/cookies`, so the
 * page cannot drift from the code — it renders from this array.
 *
 * The first three entries mirror `lib/server/backend.ts` exactly: the same
 * names, the same lifetimes, the same scopes. If that file changes, this one
 * is wrong until it changes too.
 */
export const COOKIE_CATEGORIES: CategoryEntry[] = [
  {
    id: "essential",
    label: "Strictly necessary",
    description:
      "These are what keep you signed in. They are set when you sign in and cleared when you sign out, and the site cannot work without them. They are not used to build a profile and they are never shared for advertising.",
    required: true,
    cookies: [
      {
        name: "token",
        purpose: "Your sign-in session. Sent with each request so the server knows who you are.",
        lifetime: "24 hours",
        scriptReadable: false,
      },
      {
        name: "refresh_token",
        purpose:
          "Renews the session so you are not signed out mid-task. Sent only to the refresh endpoint.",
        lifetime: "14 days",
        scriptReadable: false,
      },
      {
        name: "sirmx_edition",
        purpose:
          "Records whether the session is a personal or an organisation account, so sign-in lands on the right surface. It carries no credential.",
        lifetime: "24 hours",
        scriptReadable: true,
      },
      {
        name: CONSENT_COOKIE,
        purpose: "Remembers the choice you make in the notice, so you are not asked again.",
        lifetime: "180 days",
        scriptReadable: true,
      },
    ],
  },
  {
    id: "analytics",
    label: "Analytics",
    description:
      "Nothing is in this category. Breno runs no analytics, no heat-mapping, no session recording and no advertising or tracking scripts of any kind, on this site or in the product.",
    required: false,
    cookies: [],
  },
];

/** Everything that is not `essential`, and so is subject to a choice. */
export const OPTIONAL_CATEGORIES = COOKIE_CATEGORIES.filter((c) => !c.required);

export type ConsentChoice = "all" | "essential";

export type ConsentRecord = {
  version: number;
  choice: ConsentChoice;
  /** ISO date the choice was recorded. */
  at: string;
};

export function readConsent(): ConsentRecord | null {
  if (typeof document === "undefined") return null;
  const raw = document.cookie
    .split("; ")
    .find((row) => row.startsWith(`${CONSENT_COOKIE}=`))
    ?.slice(CONSENT_COOKIE.length + 1);
  if (!raw) return null;
  try {
    const parsed = JSON.parse(decodeURIComponent(raw)) as ConsentRecord;
    // A record from an older version of the notice is not a record.
    if (parsed.version !== CONSENT_VERSION) return null;
    if (parsed.choice !== "all" && parsed.choice !== "essential") return null;
    return parsed;
  } catch {
    return null;
  }
}

export function writeConsent(choice: ConsentChoice): ConsentRecord {
  const record: ConsentRecord = {
    version: CONSENT_VERSION,
    choice,
    at: new Date().toISOString(),
  };
  document.cookie = [
    `${CONSENT_COOKIE}=${encodeURIComponent(JSON.stringify(record))}`,
    "path=/",
    `max-age=${CONSENT_MAX_AGE}`,
    "samesite=lax",
    ...(location.protocol === "https:" ? ["secure"] : []),
  ].join("; ");
  return record;
}

export function clearConsent(): void {
  document.cookie = `${CONSENT_COOKIE}=; path=/; max-age=0; samesite=lax`;
}

/**
 * The gate. Call this before setting anything that is not strictly necessary.
 *
 * It fails closed: an unreadable record, a stale version, or a category that is
 * not in the registry all return `false`. That is the only safe direction for a
 * default — the cost of a wrong `false` is that a feature does not start, and
 * the cost of a wrong `true` is a cookie nobody agreed to.
 */
export function hasConsent(category: ConsentCategory): boolean {
  const entry = COOKIE_CATEGORIES.find((c) => c.id === category);
  if (!entry) return false;
  if (entry.required) return true;
  const record = readConsent();
  if (!record) return false;
  return record.choice === "all";
}

/** Broadcast so a control on /cookies and the notice itself stay in step. */
export const CONSENT_EVENT = "breno:consent";
