"""Demo data — mirrors the landing mockup's data.ts in the repo exactly, plus
the scenario fixtures the walkthrough needs."""
from __future__ import annotations

# --- from apps/landing/components/landing/dashboard/data.ts ------------------

TOTAL_ITEMS = 1248
PROCESSING = 6
FAILED = 14
READABLE = TOTAL_ITEMS - PROCESSING - FAILED

ADDED_30 = [
    12, 9, 0, 0, 18, 22, 15, 11, 14, 0, 2, 19, 24, 17, 13, 16, 1, 0, 21, 26, 19, 14, 18, 3, 0, 22, 28, 20, 16, 23,
]
# ANCHOR = Date.UTC(2026, 9, 13) — the last day shown
ANCHOR = (2026, 10, 13)
ADDED_THIS_WEEK = sum(ADDED_30[-7:])

ORIGINS = [
    ("Slack", 412),
    ("Google Drive", 318),
    ("Notion", 227),
    ("Uploads", 164),
    ("Meetings", 79),
    ("Other", 48),
]

SOURCES_TOTAL = 12
SOURCES_LAST_SYNC = "8m ago"
LAST_EXPORT = ("3d ago", 1202)

ASK_EXAMPLES = [
    "What did we decide about pricing?",
    "Summarise what I saved this week",
    "Who owns the onboarding process?",
]

CREDITS = 12500
CREDITS_DOLLARS = "$125.00"

WORKSPACE = "Meridian Studio"
WORKSPACE_EMAIL = "ada@meridian.studio"
USER_NAME = "Ada"
USER_INITIAL = "A"

DOWNLOADS = [
    "Knowledge over time",
    "Read successfully",
    "Added per day",
    "Where it comes from",
]

# --- the fake filename→day labels --------------------------------------------


def _fmt_day(d):
    months = ["Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"]
    y, m, day = d
    return f"{months[m - 1]} {day}"


def daily_points():
    """[(date, added, running_total)] exactly as data.ts computes them."""
    total = sum(ADDED_30)
    running = TOTAL_ITEMS - total
    out = []
    for i, added in enumerate(ADDED_30):
        running += added
        # 30 days ending 2026-10-13
        import datetime as dt

        date = dt.date(2026, 10, 13) - dt.timedelta(days=len(ADDED_30) - 1 - i)
        out.append((date, added, running))
    return out


def daily30():
    return [_fmt_day((d.year, d.month, d.day)) for d, _, _ in daily_points()]


# --- the Knowledge list scenario (Act 2) --------------------------------------

ROWS = [
    # (title, kind-icon, sub, phase, sensitivity?, added_by, date)
    ("Q4 pricing decision", "sticky-note", "Move billing to Paystack · usage-based pricing from May", "ok", "Confidential", "Ada", "Oct 13"),
    ("pricing-decision.md", "sticky-note", "Ada · 1,214 words", "ok", None, "Ada", "Oct 13"),
    ("Onboarding playbook", "file-text", "Every step, owner and template we use to welcome a hire", "ok", None, "Femi", "Oct 12"),
    ("launch-plan-v2.pdf", "file-text", "Design, infra and comms · 42 passages", "reading", None, "Ada", "Oct 13"),
    ("Customer interview — Ada", "mic", "Transcribed by Breno · 1,842 words", "ok", "Private", "Ada", "Oct 11"),
    ("help.site.com/js-rendered-article", "link", "This page needs JavaScript. Breno can't read it yet.", "failed", None, "Sam", "Oct 10"),
    ("Refund policy", "sticky-note", "Refunds within 30 days; exceptions per region", "ok", None, "Femi", "Oct 9"),
    ("Security policy link", "link", "Wait 22 minutes, then Breno will try again", "retrying", None, "Sam", "Oct 8"),
    ("Meridian brand refresh", "file-text", "Logo, colour and tone guidance", "ok", None, "Ada", "Oct 7"),
    ("handoff-notes.txt", "sticky-note", "Searchable — enrichment didn't finish", "not-enriched", None, "Sam", "Oct 6"),
]

TRASH = [
    ("Old onboarding.docx", "file-text", "Deleted by Ada Oct 8 · Purges after Nov 7"),
]

DUP_DOC = "launch-plan-v2.pdf"
UPLOADED_DOC = "contract-redlines.pdf"

COUNTS = {"all": 1248, "files": 149, "links": 96, "notes": 312}

# --- chat (Act 4) -------------------------------------------------------------

QUESTION = "What did we decide about pricing?"
ANSWER = (
    "We decided to switch Meridian Studio to usage-based pricing in May, "
    "with billing moving to Paystack [1][2]. The decision came out of the "
    "March pricing review — volume discounts stay, and enterprise contracts "
    "grandfather the old flat rates until renewal [2]."
)
CITATIONS = ["Pricing decision", "Q3 pricing review"]
EVIDENCE = [
    ("Q3 pricing review — meeting", "Zoom · Marketing workspace · recorded Mar 14", "“Move billing to Paystack in May. Add usage-based pricing so heavier studios pay more…”", 0.97),
    ("Pricing decision", "Added by Ada · Oct 13 · note", "“Usage-based pricing from May; enterprise plans grandfather until renewal.”", 0.94),
    ("Slack — #billing", "Slack · #billing · Sam Okafor · updated Mar 12", "“Works for me — flag it in the May changelog.”", 0.86),
]
FOLLOWUPS = ["What are the grandfather terms?", "Who owns Paystack migration?", "Summarise Q3 pricing review"]
TRUST_STEPS = [
    ("Hybrid retrieval", "50 passages considered · vector + keyword arms fused"),
    ("Evidence floor", "4 passages above the refusal guard"),
    ("Entailment", "3 of 4 support the answer's claims"),
]
WEB_REFUSAL = "What is our contractor policy?"

# --- memory (Act 5) -----------------------------------------------------------

CATEGORIES = [
    ("Who I am", "user", 84, "Preferences, habits, relationships, profile"),
    ("What I'm doing", "target", 121, "Projects, active work, goals"),
    ("What happened", "calendar", 263, "Meetings, decisions, conversations, events"),
    ("What I know", "book-open", 512, "Documents, research, links, notes"),
    ("What Breno learned", "sparkles", 47, "Patterns Breno noticed across your knowledge"),
]
RECALL_RESULTS = [
    ("Pricing is owned by Tunde since April", ["pricing", "workspace", "94% confidence", "Onboarding playbook · source document"]),
    ("Usage-based pricing starts in May", ["who-i-am", "verified", "89% confidence", "Q4 pricing decision · source document"]),
]
VERSIONS = [
    ("Jan 12 – Mar 30", "Amina owns pricing", "earlier"),
    ("Since Apr 1", "Tunde owns pricing", "current"),
]
DECISIONS = [
    {"name": "Move billing to Paystack", "why": "Naira settlement and instant payouts.", "considered": "Flutterwave, Stripe", "outcome": "Completed May 2; refunds follow the same rails.", "status": "Active", "ref": "Q3 pricing review"},
    {"name": "Annual-only pricing", "why": "Predictable cash from retainers.", "considered": "", "outcome": "Churned too many studios during trials.", "status": "Reversed", "ref": "Retrospective, Dec 2025", "replaced_by": "Move billing to Paystack"},
]
TIMELINE = [
    ("Tuesday, October 13, 2026", [("launch-plan-v2.pdf added", "file-text", "9:42 AM"), ("Q4 pricing decision added", "sticky-note", "9:31 AM")]),
    ("Monday, October 12, 2026", [("Notion sync brought in 12 pages", "refresh-cw", "6:15 AM"), ("Customer interview — Ada added", "mic", "11:03 AM")]),
]
GRAPH_NODES = [
    ("Tunde", "PERSON", (-240, -150)),
    ("Amina", "PERSON", (-330, -80)),
    ("Pricing", "PROJECT", (-120, -240)),
    ("Paystack", "TECHNOLOGY", (0, -120)),
    ("Onboarding", "POLICY", (120, -60)),
    ("Launch plan v2", "DOCUMENT", (60, 80)),
    ("Q4 pricing decision", "DOCUMENT", (-260, 60)),
    ("Meridian Studio", "ORGANIZATION", (60, -260)),
]
GRAPH_EDGES = [
    ("Tunde", "Pricing", "owns"),
    ("Amina", "Pricing", "owned"),
    ("Pricing", "Paystack", "uses"),
    ("Q4 pricing decision", "Tunde", "about"),
    ("Launch plan v2", "Onboarding", "steps"),
    ("Meridian Studio", "Pricing", "context"),
]

# --- sources (Act 6) ----------------------------------------------------------

CATALOG_COUNT = 1035
POPULAR = [("slack", "Slack"), ("notion", "Notion"), ("github", "GitHub"), ("google-drive", "Google Drive"), ("jira", "Jira"), ("gmail", "Gmail"), ("linear", "Linear"), ("confluence", "Confluence")]
CONNECTIONS = [
    ("Slack", "Slack", "Synced 8m ago", "ok", "Connected since Aug 4"),
    ("Google Drive", "Google Drive", "Synced 12m ago", "ok", "Connected since Jun 11"),
    ("Notion", "Notion", "Partially failed", "warn", "Connected since Sep 2"),
    ("Linear", "Linear", "Reconnect", "expired", "Its sign-in expired 6d ago"),
]
SYNC_JOB_ROWS = [
    ("40", "8m ago", "Slack · incremental", "tracked as: 142 messages"),
    ("72", "1h 5m ago", "Google Drive · backfill", "3,412 items"),
    ("29", "2h 30m ago", "Notion · databases", "214 items · 3 pages blocked"),
]

# --- connect AI (Act 7) -------------------------------------------------------

SCOPES = [
    ("Read", "Search and list everything Breno can read for you"),
    ("Ask", "Receive answers with citations"),
    ("Export", "Download a copy of your knowledge"),
    ("Write", "Capture notes and links into your knowledge"),
]
MCP_SNIPPET = 'claude mcp add --transport http breno \\\n  https://api.breno.ng/mcp \\\n  --header "Authorization: Bearer bren_sk_live_…9f2a"'
MCP_TOOLS = ["search", "fetch", "list_documents", "list_sources", "ask_knowledge", "export_knowledge", "capture_note", "capture_url"]
AUTHORIZED = [("Claude.ai", "3 days ago", "read + ask"), ("Chrome extension", "2 weeks ago", "read")]
MCP_ENDPOINT = "https://api.breno.ng/mcp"
TOKEN_NAME = "Claude Desktop"
TOKEN_PREFIX = "bren_"

# --- export (Act 8) -----------------------------------------------------------

EXPORT_COLS = {
    "breno": "Markdown + frontmatter · original files · memory · decisions · graph · checksums",
    "zip": "Markdown archive — opens in Obsidian or any editor",
    "json": "Breno bundle — importable into any Breno workspace",
}
EXPORT_JOB = {
    "scope": "Whole workspace",
    "status_seq": ["Queued", "Exporting", "Ready"],
    "detail": "1,248 items · 38.2 MB · expires Nov 20",
}
IMPORT_NAMES = ("team-vault.zip", "breno-export-2026-10-22.zip")
EXPORT_ZIP_TREE = [
    "bundle.json",
    "markdown/  ·  482 files",
    "files/     ·  121 originals",
    "memory/",
    "decisions/",
    "graph/",
    "checksums.sha256",
]
IMPORT_REPORT = "214 created · 12 updated · 38 skipped · 2 skipped unround"
IMPORT_WARNINGS = ["ensitivity label downgraded: “Payroll” → “Confidential” for 3 items"]

# --- security & scale (Act 9) --------------------------------------------------

SPACES = [
    ("Legal", "3 members · 42 items", "Users: Ada (owner), CFO, Femi"),
    ("Marketing", "6 members · 188 items", "Users: Ada, Sam, 4 more"),
    ("Kaizen", "2 members · 61 items", "Users: Ada, Femi"),
]
GOVERNANCE = [
    ("Ada", "Owner", "read", "write", "manage"),
    ("Sam", "Member", "read", "write", "denied"),
    ("Femi", "Viewer", "read", "denied", "denied"),
    ("Cady", "Viewer + Legal space", "read-legal", "denied", "denied"),
]
MASKS = ["Public", "Internal", "Confidential", "Payroll"]
AUDIT_ROWS = [
    ("Mask item", "Confidential", "Contract.pdf", "Ada", "9:52 AM"),
    ("Space change", "Marketing → Legal", "Contract.pdf", "Ada", "9:52 AM"),
    ("Export job", "Whole workspace", "SAM", "•", "9:32 AM"),
    ("Token use", "MCP read", "Claude Desktop", "•", "8:59 AM"),
]
SCALE_CHIPS = [
    ("1,035", "sources in the catalog"),
    ("1,000", "connections on one queue"),
    ("4.8s", "p95 schedule lag (small workspaces)"),
    ("60×", "hourly frequency fade"),
]
SCALE_ROWS = [("per-workspace conversations", 50), ("cap 500 by one tenant", 500), ("others", 49 * 10)]
SCALE_TOKEN_BUDGETS = [("slack · org", "60/min"), ("nango global", "600/min"), ("t羌 per-minute budget in Redis", "")]

# --- landing hero (Act 1) ------------------------------------------------------

HEADLINE = "Organizational Intelligence,"
HEADLINE2 = "that stays with you."
HERO_SUB = "Breno connects across your tools to preserve institutional context, resolve decisions and power autonomous reasoning with zero data lock-in."
URLS = {"app": "app.breno.ng", "prod": "breno.ng"}
