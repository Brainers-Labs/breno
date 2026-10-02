package billing

import (
	"archive/zip"
	"bytes"
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
)

// Invoices are the workspace's credit purchases (coin_ledger kind
// purchase), each rendered as a PDF receipt on demand.

// Invoice is one purchase.
type Invoice struct {
	ID          uuid.UUID `json:"id"`
	Number      string    `json:"number"`
	Date        time.Time `json:"date"`
	Credits     int64     `json:"credits"`
	Currency    string    `json:"currency"`
	AmountMinor int64     `json:"amount_minor"`
	Provider    string    `json:"provider"`
}

func invoiceNumber(id uuid.UUID, t time.Time) string {
	return fmt.Sprintf("BRN-%s-%s", t.UTC().Format("200601"), strings.ToUpper(id.String()[:8]))
}

// Invoices lists purchases between from and to (inclusive), newest first.
func (s *Service) Invoices(ctx context.Context, orgID uuid.UUID, from, to time.Time) ([]Invoice, error) {
	rows, err := s.pool.Query(ctx, `SELECT id, created_at, amount, COALESCE(currency, ''), COALESCE(charged_minor, 0), COALESCE(provider, '')
		FROM coin_ledger WHERE org_id = $1 AND kind = 'purchase' AND created_at >= $2 AND created_at < $3
		ORDER BY created_at DESC LIMIT 500`, orgID, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Invoice{}
	for rows.Next() {
		var x Invoice
		if err := rows.Scan(&x.ID, &x.Date, &x.Credits, &x.Currency, &x.AmountMinor, &x.Provider); err != nil {
			return nil, err
		}
		x.Number = invoiceNumber(x.ID, x.Date)
		out = append(out, x)
	}
	return out, rows.Err()
}

// Invoice returns one purchase.
func (s *Service) Invoice(ctx context.Context, orgID, id uuid.UUID) (*Invoice, string, error) {
	var x Invoice
	var org string
	err := s.pool.QueryRow(ctx, `SELECT l.id, l.created_at, l.amount, COALESCE(l.currency, ''), COALESCE(l.charged_minor, 0),
		COALESCE(l.provider, ''), o.name
		FROM coin_ledger l JOIN organizations o ON o.id = l.org_id
		WHERE l.org_id = $1 AND l.id = $2 AND l.kind = 'purchase'`, orgID, id).
		Scan(&x.ID, &x.Date, &x.Credits, &x.Currency, &x.AmountMinor, &x.Provider, &org)
	if err != nil {
		return nil, "", err
	}
	x.Number = invoiceNumber(x.ID, x.Date)
	return &x, org, nil
}

func money(minor int64, currency string) string {
	sym := strings.ToUpper(currency) + " "
	switch strings.ToLower(currency) {
	case "usd":
		sym = "$"
	case "ngn":
		sym = "NGN "
	}
	return fmt.Sprintf("%s%d.%02d", sym, minor/100, minor%100)
}

// InvoicePDF renders a purchase as a one-page PDF receipt.
func InvoicePDF(x *Invoice, workspace string) []byte {
	lines := []pdfLine{
		{"Breno", 22, 760},
		{"Receipt " + x.Number, 13, 730},
		{"Date: " + x.Date.UTC().Format("2 January 2006"), 11, 700},
		{"Billed to: " + workspace, 11, 684},
		{"Paid via: " + strings.Title(x.Provider), 11, 668}, //nolint:staticcheck // plain ASCII names
		{"Description", 11, 630},
		{"Amount", 11, 630},
		{fmt.Sprintf("%d Breno credits", x.Credits), 11, 610},
		{money(x.AmountMinor, x.Currency), 11, 610},
		{"Total paid", 12, 570},
		{money(x.AmountMinor, x.Currency), 12, 570},
		{"Credits never expire. 1 credit = US$0.01 of usage.", 9, 520},
		{"Questions about this receipt? Reply to your purchase email or contact billing support.", 9, 506},
	}
	return simplePDF(lines)
}

type pdfLine struct {
	text string
	size int
	y    int
}

func pdfEscape(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `(`, `\(`, `)`, `\)`)
	// Helvetica in a minimal PDF is WinAnsi: keep to printable ASCII.
	b := make([]rune, 0, len(s))
	for _, c := range s {
		if c >= 32 && c < 127 {
			b = append(b, c)
		} else {
			b = append(b, '?')
		}
	}
	return r.Replace(string(b))
}

// simplePDF writes a single-page A4 PDF with Helvetica text. Pairs of lines
// sharing a y are laid out as left / right columns.
func simplePDF(lines []pdfLine) []byte {
	var content bytes.Buffer
	seen := map[int]bool{}
	for _, l := range lines {
		x := 56
		if seen[l.y] {
			x = 440
		}
		seen[l.y] = true
		fmt.Fprintf(&content, "BT /F1 %d Tf %d %d Td (%s) Tj ET\n", l.size, x, l.y, pdfEscape(l.text))
	}
	objs := []string{
		"<< /Type /Catalog /Pages 2 0 R >>",
		"<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 595 842] /Resources << /Font << /F1 4 0 R >> >> /Contents 5 0 R >>",
		"<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica /Encoding /WinAnsiEncoding >>",
		fmt.Sprintf("<< /Length %d >>\nstream\n%sendstream", content.Len(), content.String()),
	}
	var b bytes.Buffer
	b.WriteString("%PDF-1.4\n")
	offsets := make([]int, len(objs))
	for i, o := range objs {
		offsets[i] = b.Len()
		fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", i+1, o)
	}
	xref := b.Len()
	fmt.Fprintf(&b, "xref\n0 %d\n0000000000 65535 f \n", len(objs)+1)
	for _, off := range offsets {
		fmt.Fprintf(&b, "%010d 00000 n \n", off)
	}
	fmt.Fprintf(&b, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(objs)+1, xref)
	return b.Bytes()
}

// InvoicesZip bundles the PDFs for every purchase in [from, to).
func (s *Service) InvoicesZip(ctx context.Context, orgID uuid.UUID, from, to time.Time) ([]byte, int, error) {
	list, err := s.Invoices(ctx, orgID, from, to)
	if err != nil {
		return nil, 0, err
	}
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, x := range list {
		full, org, err := s.Invoice(ctx, orgID, x.ID)
		if err != nil {
			return nil, 0, err
		}
		w, err := zw.Create(x.Number + ".pdf")
		if err != nil {
			return nil, 0, err
		}
		if _, err := w.Write(InvoicePDF(full, org)); err != nil {
			return nil, 0, err
		}
	}
	if err := zw.Close(); err != nil {
		return nil, 0, err
	}
	return buf.Bytes(), len(list), nil
}

/* ------------------------------------------------------------------- usage */

// UsagePoint is credits spent on one day.
type UsagePoint struct {
	Day     string `json:"day"`
	Credits int64  `json:"credits"`
	Calls   int64  `json:"calls"`
}

// UsageGroup is credits per member, agent or category.
type UsageGroup struct {
	Key     string `json:"key"`
	Label   string `json:"label"`
	Detail  string `json:"detail,omitempty"`
	Credits int64  `json:"credits"`
	Calls   int64  `json:"calls"`
}

// Usage is the analytics view of the wallet for a date range.
type Usage struct {
	From       time.Time    `json:"from"`
	To         time.Time    `json:"to"`
	Total      int64        `json:"total_credits"`
	Calls      int64        `json:"total_calls"`
	Daily      []UsagePoint `json:"daily"`
	ByMember   []UsageGroup `json:"by_member"`
	ByAgent    []UsageGroup `json:"by_agent"`
	ByCategory []UsageGroup `json:"by_category"`
}

// usageAttribution joins each usage entry to who and which agent caused it,
// from the idempotency key's prefix: agent runs (agent_reserve_/agent_settle_
// + task id), answers (answer_ + search history id) and connector actions
// (action_ + action id). Other usage is workspace-level.
const usageAttribution = `
WITH u AS (
  SELECT l.id, l.created_at, -l.amount AS credits, l.reason, l.idempotency_key,
    CASE WHEN l.idempotency_key ~ '^agent_(reserve|settle)_[0-9a-f-]{36}$' THEN substring(l.idempotency_key from '([0-9a-f-]{36})$')::uuid END AS task_id,
    CASE WHEN l.idempotency_key ~ '^answer_[0-9a-f-]{36}$' THEN substring(l.idempotency_key from '([0-9a-f-]{36})$')::uuid END AS answer_id,
    CASE WHEN l.idempotency_key ~ '^action_[0-9a-f-]{36}$' THEN substring(l.idempotency_key from '([0-9a-f-]{36})$')::uuid END AS action_id
  FROM coin_ledger l
  WHERE l.org_id = $1 AND l.kind IN ('usage', 'reversal', 'refund') AND l.created_at >= $2 AND l.created_at < $3
    AND (l.kind <> 'refund' OR l.idempotency_key LIKE 'agent_settle_%' OR l.idempotency_key LIKE 'agent_reserve_refund_%')
)
SELECT u.created_at, u.credits, u.reason,
  COALESCE(t.user_id, sh.user_id, ac.actor_id) AS user_id,
  COALESCE(t.agent_definition_id, ac.agent_definition_id) AS agent_id
FROM u
LEFT JOIN agent_tasks t ON t.id = u.task_id
LEFT JOIN search_history sh ON sh.id = u.answer_id
LEFT JOIN actions ac ON ac.id = u.action_id`

func category(reason string) string {
	r := strings.ToLower(reason)
	switch {
	case strings.Contains(r, "agent run"):
		return "Agent runs"
	case strings.Contains(r, "answer"):
		return "Chat answers"
	case strings.Contains(r, "connector action"):
		return "App actions"
	case strings.Contains(r, "ingestion"):
		return "Knowledge processing"
	case strings.Contains(r, "voice"):
		return "Voice transcription"
	case strings.Contains(r, "brand"):
		return "Brand extraction"
	}
	if reason == "" {
		return "Other"
	}
	return strings.ToUpper(reason[:1]) + reason[1:]
}

// Usage aggregates credit spend for the range.
func (s *Service) Usage(ctx context.Context, orgID uuid.UUID, from, to time.Time) (*Usage, error) {
	rows, err := s.pool.Query(ctx, usageAttribution, orgID, from, to)
	if err != nil {
		return nil, err
	}
	type entry struct {
		at      time.Time
		credits int64
		reason  string
		user    *uuid.UUID
		agent   *uuid.UUID
	}
	var entries []entry
	for rows.Next() {
		var e entry
		if err := rows.Scan(&e.at, &e.credits, &e.reason, &e.user, &e.agent); err != nil {
			rows.Close()
			return nil, err
		}
		entries = append(entries, e)
	}
	rows.Close()

	out := &Usage{From: from, To: to, Daily: []UsagePoint{}, ByMember: []UsageGroup{}, ByAgent: []UsageGroup{}, ByCategory: []UsageGroup{}}
	daily := map[string]*UsagePoint{}
	members := map[uuid.UUID]*UsageGroup{}
	agents := map[uuid.UUID]*UsageGroup{}
	cats := map[string]*UsageGroup{}
	for d := from; d.Before(to); d = d.AddDate(0, 0, 1) {
		k := d.UTC().Format("2006-01-02")
		daily[k] = &UsagePoint{Day: k}
		out.Daily = append(out.Daily, UsagePoint{Day: k})
	}
	for _, e := range entries {
		calls := int64(0)
		if e.credits > 0 {
			calls = 1
		}
		out.Total += e.credits
		out.Calls += calls
		k := e.at.UTC().Format("2006-01-02")
		if p, ok := daily[k]; ok {
			p.Credits += e.credits
			p.Calls += calls
		}
		c := category(e.reason)
		if cats[c] == nil {
			cats[c] = &UsageGroup{Key: c, Label: c}
		}
		cats[c].Credits += e.credits
		cats[c].Calls += calls
		if e.user != nil {
			if members[*e.user] == nil {
				members[*e.user] = &UsageGroup{Key: e.user.String()}
			}
			members[*e.user].Credits += e.credits
			members[*e.user].Calls += calls
		}
		if e.agent != nil {
			if agents[*e.agent] == nil {
				agents[*e.agent] = &UsageGroup{Key: e.agent.String()}
			}
			agents[*e.agent].Credits += e.credits
			agents[*e.agent].Calls += calls
		}
	}
	for i := range out.Daily {
		out.Daily[i] = *daily[out.Daily[i].Day]
	}
	// Every member appears (Team usage), with their role.
	mrows, err := s.pool.Query(ctx, `SELECT u.id, COALESCE(NULLIF(u.name, ''), u.email), m.role FROM organization_members m
		JOIN users u ON u.id = m.user_id WHERE m.org_id = $1 AND m.deleted_at IS NULL ORDER BY u.name`, orgID)
	if err == nil {
		for mrows.Next() {
			var id uuid.UUID
			var name, role string
			if mrows.Scan(&id, &name, &role) == nil {
				g := members[id]
				if g == nil {
					g = &UsageGroup{Key: id.String()}
				}
				g.Label, g.Detail = name, role
				out.ByMember = append(out.ByMember, *g)
			}
		}
		mrows.Close()
	}
	for id, g := range agents {
		var name string
		_ = s.pool.QueryRow(ctx, `SELECT name FROM agent_definitions WHERE id = $1`, id).Scan(&name)
		if name == "" {
			name = "Deleted agent"
		}
		g.Label = name
		out.ByAgent = append(out.ByAgent, *g)
	}
	for _, g := range cats {
		out.ByCategory = append(out.ByCategory, *g)
	}
	sortGroups(out.ByMember)
	sortGroups(out.ByAgent)
	sortGroups(out.ByCategory)
	return out, nil
}

func sortGroups(g []UsageGroup) {
	for i := 1; i < len(g); i++ {
		for j := i; j > 0 && g[j].Credits > g[j-1].Credits; j-- {
			g[j], g[j-1] = g[j-1], g[j]
		}
	}
}
