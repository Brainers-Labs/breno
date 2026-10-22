"""Narration script — one cue list per act.

Every cue is spoken by the TTS voice and shown as a caption while its audio
plays. The scene animator calls `self.say(i)` in order; the framework keeps
the timeline in sync (sound offsets + caption windows + hold time).

Numbers always match the repo's real figures (feature inventory M9, landing
data) — no invented product claims. Hidden areas (agents, routines,
workflows, skills, teach, artifacts, brands) are never mentioned.
"""

NARRATION: dict[str, list[str]] = {
    "act1": [
        "This is Breno. Your team's knowledge — captured, organized, and kept yours.",
        "Anything you save lands here. Everything is readable, searchable, and yours to take away at any time.",
        "Knowledge keeps growing day by day, and almost everything is read and ready to use.",
        "You can see exactly where it all came from — every source, every item.",
        "And this dashboard stays in light or dark. However you work.",
    ],
    "act2": [
        "Capture happens from anywhere. Drag in a file, paste a link, or write it yourself.",
        "Breno reads it, cleans it up, and files it in the right place automatically.",
        "Nothing is lost to dead links after this.",
    ],
    "act3": [
        "Open any item and you get the full picture: what it is, where it came from, and what it connects to.",
        "Key terms are explained right on the page, so new teammates ramp up without asking around.",
        "And every related item is one click away.",
    ],
    "act4": [
        "Ask a question in plain language. Breno answers from your own knowledge.",
        "Every answer shows exactly where each claim came from — real citations, not guesses.",
        "One click jumps straight to the source item.",
    ],
    "act5": [
        "The longer Breno runs, the smarter your recall gets.",
        "This graph is your organizational memory: topics, people, decisions, all connected.",
        "Its retrieval keeps improving with every query.",
    ],
    "act6": [
        "Connect your sources once, and Breno keeps pulling knowledge in from all of them.",
        "Slack, Drive, Notion, calendar, email —indexed into one searchable place.",
        "You always know what is connected and when it last synced.",
    ],
    "act7": [
        "Then turn it outward. Connect AI tools straight to your knowledge with a single token.",
        "Your assistant answers from Breno instead of guessing — same sources, same citations.",
        "One connection serves one thousand integrations.",
    ],
    "act8": [
        "Nothing here is a lock-in. Export everything as clean markdown or JSON, any time.",
        "Take the whole package with you — your knowledge stays with you.",
    ],
    "act9": [
        "It stays accurate under pressure. In testing at scale, slow, irrelevant recall dropped from over five minutes to under five seconds.",
        "Verified end to end in continuous integration, with the whole test suite run twice on fresh databases.",
        "Built for one thousand connected sources from day one.",
    ],
    "act10": [
        "Capture once. Recall forever. Take it anywhere.",
        "Breno. Your knowledge stays with you.",
    ],
}
