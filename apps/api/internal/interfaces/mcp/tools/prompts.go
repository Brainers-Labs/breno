package tools

import (
	"context"
	"fmt"
	"strings"

	"company-brain/api/internal/interfaces/mcp/registry"
)

// RegisterPrompts ships the MCP prompts library: real, reusable message
// templates a connected agent can pull from prompts/get instead of
// improvising its own culture. A prompt only emits instruction text — it
// never reads tenant data — so the tools named inside still enforce the
// session's scopes and the shared read/write rules.
func RegisterPrompts(r *registry.ToolRegistry) {
	r.RegisterPrompt(
		"propose-capture",
		"The two-phase capture cadence: propose with capture_note, show the user exactly what will be saved, confirm only after a clear yes.",
		nil,
		promptProposeCapture,
	)
	r.RegisterPrompt(
		"work-briefing",
		"A 'what changed since I last asked' briefing built from list_documents, search and fetch.",
		[]registry.PromptArgument{
			{Name: "since", Description: "The reference point, in the user's words (e.g. \"yesterday morning\"). Defaults to the last conversation on this topic.", Required: false},
			{Name: "focus", Description: "A topic to pay extra attention to. Optional.", Required: false},
		},
		promptWorkBriefing,
	)
	r.RegisterPrompt(
		"digest-review",
		"Turn a pending digest approval into a structured read for the human approver.",
		[]registry.PromptArgument{
			{Name: "digest", Description: "The pending digest text, quoted verbatim. If absent the reviewer reads it from the approvals inbox first.", Required: false},
			{Name: "findings", Description: "The digest's findings, quoted verbatim. Optional.", Required: false},
		},
		promptDigestReview,
	)
}

func promptProposeCapture(_ context.Context, _ map[string]string) (string, error) {
	return `Use this cadence whenever a conversation produces something worth keeping — a decision, an agreed plan, a durable reference, structured notes.

1. Draft the item: a short title, the content in Markdown (carry the exact substance, not a vague paraphrase), and a visibility choice: viewers (workspace-wide) or a private note limited to named viewers.
2. Call capture_note with title, content and visibility. This only proposes a draft — nothing is saved yet. The draft expires after 24 hours.
3. Show the user a labelled preview of exactly what will be saved (title, content, visibility) and ask for a clear yes.
4. Only after a clear yes, call capture_confirm with the draft_id. Without an explicit yes, do not confirm: the draft simply expires, or the user can reject it in the approvals inbox.

One capture per settled item — do not batch several into a single note. If capture_confirm returns capture_draft_expired, start over with a fresh capture_note rather than retrying the old id.`, nil
}

func promptWorkBriefing(_ context.Context, args map[string]string) (string, error) {
	anchor := "the last conversation on this topic"
	if v := strings.TrimSpace(args["since"]); v != "" {
		anchor = v
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Produce a work briefing from the workspace's knowledge, covering what changed since %s.\n\n", anchor)
	b.WriteString("1. Call list_documents, newest first, paging until you reach items you recognise from the reference point. Note what is new or updated.\n")
	if focus := strings.TrimSpace(args["focus"]); focus != "" {
		fmt.Fprintf(&b, "2. Also call search for the focus topic %q and read its best-matching passages.\n", focus)
	} else {
		b.WriteString("2. Call search for anything in the recent items that looks high-stakes, and read its best-matching passages.\n")
	}
	b.WriteString("3. For notable items, call fetch on their ids and read the full text and summary before claiming anything about their content.\n")
	b.WriteString(`4. Write the briefing as:
   - What's new — one line per new or updated item, with its title and link.
   - Durable decisions captured since then — only what the tool results actually show.
   - Open threads — apparent loose ends, only if the data actually shows them.

Report only what the tools returned. If the lists come back empty or nothing changed, say exactly that instead of inventing activity. If you cannot reach a reference point, state how far back you managed to look.`)
	return b.String(), nil
}

func promptDigestReview(_ context.Context, args map[string]string) (string, error) {
	var b strings.Builder
	b.WriteString("Write a structured review of a pending digest approval for the human who must decide it.\n\n")
	if d := strings.TrimSpace(args["digest"]); d != "" {
		fmt.Fprintf(&b, "DIGEST (quote verbatim from here on):\n%s\n\n", d)
	} else {
		b.WriteString("Read the pending digest from the approvals inbox first, quoted verbatim, and put it under a 'DIGEST' heading in your reply. Do not continue until you have the real text. If you cannot obtain it, say so and stop.\n\n")
	}
	if f := strings.TrimSpace(args["findings"]); f != "" {
		fmt.Fprintf(&b, "FINDINGS:\n%s\n\n", f)
	}
	b.WriteString(`Structure the review with exactly these sections:

1. Summary — the digest in one plain-language paragraph.
2. Findings — for each: what was captured, what it means in practice, and how confident the source material makes it. Separate claims the digest backs with quoted evidence from pure interpretation.
3. Risks and assumptions — what the digest glosses over or takes for granted. Flag any degraded step explicitly: a step that could not run and reported 'degraded' is a fact the approver needs, not noise to smooth over.
4. Recommendation — approve, request changes, or refuse, with the reason for it in one line.

Quote the digest wherever an assertion rests on it. If the digest or findings are missing or unreadable, say exactly which and stop; do not reconstruct missing parts.`)
	return b.String(), nil
}
