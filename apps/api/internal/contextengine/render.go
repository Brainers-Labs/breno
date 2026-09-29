package contextengine

import (
	"fmt"
	"strings"
	"time"
)

const dateFmt = "Jan 2, 2006"

func day(t time.Time) string { return t.Format(dateFmt) }

func validity(f Fact) string {
	if f.ValidUntil != nil {
		return fmt.Sprintf("true from %s until %s", day(f.ValidFrom), day(*f.ValidUntil))
	}
	return "true since " + day(f.ValidFrom)
}

// Render writes the packet as a bounded context section for the reasoning
// model. Returns "" for an empty packet. Memory lines carry no brackets so
// the model doesn't mistake them for citable sources.
func Render(p *Packet, maxChars int) string {
	if p == nil {
		return ""
	}
	if p.Empty() {
		if p.Intent.Kind == IntentWhy {
			// Guard against an invented rationale.
			return "## What the workspace remembers\n" + noRationale
		}
		return ""
	}
	var b strings.Builder
	b.WriteString("## What the workspace remembers\n")
	b.WriteString("(Remembered facts and decisions are not citable document sources: never add a bracketed citation for them. ")
	b.WriteString("Each fact states when it was true. Answer questions about the past only from facts that were true at that time; ")
	b.WriteString("if a fact changed later, say so. If facts conflict, say they conflict — never merge them. Corrections override earlier answers.)\n")

	switch p.Intent.Kind {
	case IntentAsOf:
		fmt.Fprintf(&b, "\nThe question is about %s. Facts true at that time:\n", day(*p.Intent.AsOf))
	case IntentChanges:
		fmt.Fprintf(&b, "\nThe question asks what changed since %s.\n", day(*p.Intent.Since))
	default:
		if len(p.Facts) > 0 {
			b.WriteString("\nCurrent facts:\n")
		}
	}
	for _, f := range p.Facts {
		switch f.Kind {
		case "correction":
			fmt.Fprintf(&b, "- USER CORRECTION (authoritative): %s\n", f.Text)
		case "previous_answer":
			fmt.Fprintf(&b, "- %s\n", f.Text)
		default:
			fmt.Fprintf(&b, "- %s (%s%s)\n", f.Text, validity(f), verifiedNote(f))
		}
	}
	if len(p.LaterVersions) > 0 {
		b.WriteString("\nLater versions (NOT true at the time asked about):\n")
		for _, f := range p.LaterVersions {
			fmt.Fprintf(&b, "- %s (%s)\n", f.Text, validity(f))
		}
	}
	if len(p.Changes) > 0 {
		b.WriteString("\nChanges:\n")
		for _, c := range p.Changes {
			switch c.Kind {
			case "replaced":
				if c.Previous != nil {
					fmt.Fprintf(&b, "- On %s, “%s” replaced “%s”\n", day(c.Fact.ValidFrom), c.Fact.Text, c.Previous.Text)
				} else {
					fmt.Fprintf(&b, "- On %s, updated to “%s”\n", day(c.Fact.ValidFrom), c.Fact.Text)
				}
			case "added":
				fmt.Fprintf(&b, "- On %s, learned “%s”\n", day(c.Fact.ValidFrom), c.Fact.Text)
			case "ended":
				fmt.Fprintf(&b, "- On %s, “%s” stopped being true\n", day(*c.Fact.ValidUntil), c.Fact.Text)
			}
		}
		if p.MoreChanges > 0 {
			fmt.Fprintf(&b, "- …and %d smaller additions not listed; summarize rather than enumerate.\n", p.MoreChanges)
		}
	} else if p.Intent.Kind == IntentChanges {
		b.WriteString("- No remembered facts changed in that period.\n")
	}
	if len(p.Conflicts) > 0 {
		b.WriteString("\nDisputed facts (sources disagree; present both sides):\n")
		for _, f := range p.Conflicts {
			fmt.Fprintf(&b, "- %s\n", f.Text)
		}
	}
	if len(p.Decisions) > 0 {
		b.WriteString("\nDecisions:\n")
		for _, d := range p.Decisions {
			fmt.Fprintf(&b, "- %s — decided %s", d.Name, day(d.DecidedAt))
			if d.SourceType == "meeting" {
				b.WriteString(" in a meeting")
			}
			if d.Status != "" && d.Status != "active" {
				fmt.Fprintf(&b, " (%s)", d.Status)
			}
			if d.Rationale != "" {
				fmt.Fprintf(&b, ". Why: %s", d.Rationale)
			} else if p.Intent.Kind == IntentWhy {
				b.WriteString(". No rationale was recorded — say so rather than guessing")
			}
			if len(d.Rejected) > 0 {
				fmt.Fprintf(&b, ". Rejected: %s", strings.Join(d.Rejected, ", "))
			}
			b.WriteString("\n")
		}
	} else if p.Intent.Kind == IntentWhy {
		b.WriteString("\n" + noRationale)
	}

	out := b.String()
	if maxChars > 0 && len(out) > maxChars {
		out = out[:maxChars]
		if i := strings.LastIndexByte(out, '\n'); i > 0 {
			out = out[:i+1]
		}
	}
	return out
}

const noRationale = "No recorded decision matches this question. If the documents don't explain it either, say that no rationale was recorded rather than guessing.\n"

func verifiedNote(f Fact) string {
	switch f.Verification {
	case "verified":
		return ", verified"
	case "disputed":
		return ", DISPUTED"
	}
	return ""
}
