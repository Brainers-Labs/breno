package meetings

import (
	"regexp"
	"sort"
	"strings"
	"unicode"
)

// The pure half of the meeting analysis: cutting a transcript into numbered
// lines, checking what the model returned against those lines, and merging the
// results of several windows. Nothing here talks to the model or the database.

// Finding kinds the analysis can return, in the order they are listed to people.
var findingKinds = []string{
	"issue", "decision", "commitment", "proposal", "suggestion", "feedback",
	"question", "answer", "announcement", "correction", "risk",
}

// kindAliases maps wording models sometimes use to the kinds above.
var kindAliases = map[string]string{
	"action": "commitment", "action_item": "commitment", "action item": "commitment", "task": "commitment",
	"recommendation": "suggestion", "idea": "suggestion",
	"intention": "proposal", "plan": "proposal",
	"concern": "risk", "problem": "issue", "topic": "issue", "discussion": "issue",
	"info": "announcement", "update": "announcement",
	"opinion": "feedback", "comment": "feedback",
}

func normalizeKind(k string) (string, bool) {
	k = strings.ToLower(strings.TrimSpace(k))
	if a, ok := kindAliases[k]; ok {
		k = a
	}
	for _, v := range findingKinds {
		if v == k {
			return k, true
		}
	}
	return "", false
}

// Citation is the evidence for a finding: the words, where they sit and, when
// the transcript carries timestamps, the minute they were said.
type Citation struct {
	Quote     string `json:"quote"`
	LineStart int    `json:"line_start"`
	LineEnd   int    `json:"line_end"`
	Minute    *int   `json:"minute,omitempty"`
}

// Finding is one point the meeting made.
type Finding struct {
	ID         string     `json:"id,omitempty"`
	Kind       string     `json:"kind"`
	Topic      string     `json:"topic"`
	Text       string     `json:"text"`
	Analysis   string     `json:"analysis,omitempty"`
	Speaker    string     `json:"speaker,omitempty"`
	Owner      string     `json:"owner,omitempty"`
	Confidence string     `json:"confidence"`
	Citations  []Citation `json:"citations"`
}

// rawFinding is what the model returns, before any of it is trusted.
type rawFinding struct {
	Kind         string `json:"kind"`
	Topic        string `json:"topic"`
	Text         string `json:"text"`
	Analysis     string `json:"analysis"`
	Speaker      string `json:"speaker"`
	Owner        string `json:"owner"`
	OwnerCertain bool   `json:"owner_certain"`
	Confidence   string `json:"confidence"`
	Quote        string `json:"quote"`
	LineStart    int    `json:"line_start"`
	LineEnd      int    `json:"line_end"`
}

// Line sizes. A recording transcribed by a model often comes back as one long
// paragraph, which would leave nothing precise to cite, so long text is cut into
// sentence-sized pieces: a piece ends at the first sentence end once it is at
// least minSegmentRunes long, and is never longer than maxSegmentRunes.
const (
	minSegmentRunes = 60
	maxSegmentRunes = 240
)

// SegmentTranscript cuts a transcript into the numbered lines every citation
// refers to (line 1 is the first element). Blank lines are dropped; a line
// longer than maxSegmentRunes is split at sentence ends. It is deterministic,
// so the page and the analysis always agree on what "line 14" is.
func SegmentTranscript(transcript string) []string {
	var out []string
	for _, raw := range strings.Split(strings.ReplaceAll(transcript, "\r\n", "\n"), "\n") {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			continue
		}
		if len([]rune(raw)) <= maxSegmentRunes {
			out = append(out, raw)
			continue
		}
		out = append(out, splitLong(raw)...)
	}
	return out
}

func isSentenceEnd(r rune) bool {
	switch r {
	case '.', '!', '?', '؟', '।', '。', '！', '？', '…':
		return true
	}
	return false
}

// splitLong cuts text into sentence-sized pieces (see minSegmentRunes), falling
// back to a space and then a hard cut for text with no sentence ends.
func splitLong(s string) []string {
	runes := []rune(s)
	var out []string
	start := 0
	for start < len(runes) {
		end := start + maxSegmentRunes
		if end > len(runes) {
			end = len(runes)
		}
		cut := -1
		for i := start + minSegmentRunes; i < end; i++ {
			if isSentenceEnd(runes[i]) && (i+1 >= len(runes) || unicode.IsSpace(runes[i+1]) || !unicode.IsLetter(runes[i+1])) {
				cut = i + 1
				break
			}
		}
		if cut < 0 && end == len(runes) {
			cut = end // the rest fits in one piece
		}
		if cut < 0 {
			for i := end - 1; i > start+maxSegmentRunes/3; i-- {
				if unicode.IsSpace(runes[i]) {
					cut = i + 1
					break
				}
			}
		}
		if cut < 0 {
			cut = end
		}
		if piece := strings.TrimSpace(string(runes[start:cut])); piece != "" {
			out = append(out, piece)
		}
		start = cut
	}
	return out
}

var timestampRe = regexp.MustCompile(`^[\[(]?(\d{1,2}):(\d{2})(?::(\d{2}))?[\])]?\s`)

// LineMinutes returns, for each line, the minute of the most recent timestamp at
// or before it, or nil when the transcript has no timestamp by that point. A
// timestamp is "H:MM:SS", "MM:SS" or either in brackets at the start of a line.
func LineMinutes(lines []string) []*int {
	out := make([]*int, len(lines))
	var current *int
	for i, l := range lines {
		if m := timestampRe.FindStringSubmatch(l + " "); m != nil {
			h, mm := atoi(m[1]), atoi(m[2])
			var minute int
			if m[3] != "" { // H:MM:SS
				minute = h*60 + mm
			} else { // MM:SS
				minute = h
			}
			current = &minute
		}
		out[i] = current
	}
	return out
}

func atoi(s string) int {
	n := 0
	for _, c := range s {
		n = n*10 + int(c-'0')
	}
	return n
}

// normalizeForMatch lowercases text and reduces it to letters, digits and
// single spaces, so a quote matches the transcript despite punctuation, case
// and line breaks.
func normalizeForMatch(s string) string {
	var b strings.Builder
	space := true
	for _, r := range strings.ToLower(s) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsMark(r) {
			b.WriteRune(r)
			space = false
			continue
		}
		if !space {
			b.WriteByte(' ')
			space = true
		}
	}
	return strings.TrimSpace(b.String())
}

// matcher finds quotes in the numbered lines.
type matcher struct {
	joined string
	starts []int // byte offset of each line in joined
	norm   []string
}

func newMatcher(lines []string) *matcher {
	m := &matcher{norm: make([]string, len(lines)), starts: make([]int, len(lines))}
	var b strings.Builder
	for i, l := range lines {
		m.norm[i] = normalizeForMatch(l)
		m.starts[i] = b.Len()
		b.WriteString(m.norm[i])
		b.WriteByte(' ')
	}
	m.joined = b.String()
	return m
}

// find returns the 1-based first and last line holding quote, and whether the
// whole quote matched (false: only its first words did).
func (m *matcher) find(quote string) (first, last int, whole, ok bool) {
	q := normalizeForMatch(quote)
	if len([]rune(q)) < 8 {
		return 0, 0, false, false
	}
	if i := strings.Index(m.joined, q); i >= 0 {
		return m.lineAt(i), m.lineAt(i + len(q) - 1), true, true
	}
	// Models sometimes drift at the end of a long quote. Accept the quote's
	// opening words when they are specific enough, and say it was partial.
	words := strings.Fields(q)
	if len(words) >= 5 {
		n := len(words)
		if n > 10 {
			n = 10
		}
		head := strings.Join(words[:n], " ")
		if i := strings.Index(m.joined, head); i >= 0 {
			return m.lineAt(i), m.lineAt(i + len(head) - 1), false, true
		}
	}
	return 0, 0, false, false
}

func (m *matcher) lineAt(offset int) int {
	i := sort.Search(len(m.starts), func(i int) bool { return m.starts[i] > offset })
	if i == 0 {
		return 1
	}
	return i // starts[i-1] <= offset: 0-based index i-1, 1-based line i
}

// wholeWord reports whether word appears in text as a whole word (both already
// normalised).
func wholeWord(text, word string) bool {
	if word == "" {
		return false
	}
	return strings.Contains(" "+text+" ", " "+word+" ")
}

// ownerSupported is the rule for naming an owner: the model must be certain AND
// the owner's first name must appear in the lines the finding cites (as the
// speaker label or in the words said). An owner the cited lines never mention
// is a guess, and the finding is kept without one.
func ownerSupported(owner string, certain bool, citedLines []string) bool {
	owner = strings.TrimSpace(owner)
	if owner == "" || !certain {
		return false
	}
	first := strings.Fields(normalizeForMatch(owner))
	if len(first) == 0 || len([]rune(first[0])) < 2 {
		return false
	}
	return wholeWord(normalizeForMatch(strings.Join(citedLines, " ")), first[0])
}

func normalizeConfidence(c string) string {
	switch strings.ToLower(strings.TrimSpace(c)) {
	case "high":
		return "high"
	case "low":
		return "low"
	default:
		return "medium"
	}
}

// verify turns one model finding into a Finding only if it can be backed by the
// transcript. A finding without a quote that is really in the transcript is
// dropped: a citation that cannot be checked is not shown. Returns false for a
// finding that fails.
func verify(raw rawFinding, lines []string, mt *matcher, minutes []*int) (Finding, bool) {
	kind, ok := normalizeKind(raw.Kind)
	text := strings.TrimSpace(raw.Text)
	if !ok || text == "" {
		return Finding{}, false
	}
	first, last, whole, found := mt.find(raw.Quote)
	if !found {
		return Finding{}, false
	}
	conf := normalizeConfidence(raw.Confidence)
	if !whole && conf == "high" {
		conf = "medium"
	}
	// The quote as it really is in the transcript, never the model's copy.
	quote := strings.Join(lines[first-1:last], " ")
	if r := []rune(quote); len(r) > 600 {
		quote = string(r[:600]) + "…"
	}
	owner := ""
	if ownerSupported(raw.Owner, raw.OwnerCertain, lines[first-1:last]) {
		owner = strings.TrimSpace(raw.Owner)
	}
	return Finding{
		Kind:       kind,
		Topic:      strings.TrimSpace(raw.Topic),
		Text:       text,
		Analysis:   strings.TrimSpace(raw.Analysis),
		Speaker:    strings.TrimSpace(raw.Speaker),
		Owner:      owner,
		Confidence: conf,
		Citations:  []Citation{{Quote: quote, LineStart: first, LineEnd: last, Minute: minutes[first-1]}},
	}, true
}

var confidenceRank = map[string]int{"low": 0, "medium": 1, "high": 2}

// mergeFindings removes the duplicates windows produce where they overlap (the
// same point found twice) and returns the rest in transcript order.
func mergeFindings(all []Finding) []Finding {
	byKey := map[string]int{}
	var out []Finding
	for _, f := range all {
		key := f.Kind + "|" + normalizeForMatch(f.Text)
		qkey := ""
		if len(f.Citations) > 0 {
			qkey = f.Kind + "|q|" + normalizeForMatch(f.Citations[0].Quote)
		}
		i, dup := byKey[key]
		if !dup && qkey != "" {
			i, dup = byKey[qkey]
		}
		if dup {
			if confidenceRank[f.Confidence] > confidenceRank[out[i].Confidence] {
				out[i].Confidence = f.Confidence
			}
			if out[i].Owner == "" && f.Owner != "" {
				out[i].Owner = f.Owner
			}
			continue
		}
		byKey[key] = len(out)
		if qkey != "" {
			byKey[qkey] = len(out)
		}
		out = append(out, f)
	}
	sort.SliceStable(out, func(a, b int) bool {
		return firstLine(out[a]) < firstLine(out[b])
	})
	return out
}

func firstLine(f Finding) int {
	if len(f.Citations) == 0 {
		return 1 << 30
	}
	return f.Citations[0].LineStart
}

// window is a run of lines analysed in one model call.
type window struct {
	first, last int // 1-based, inclusive
}

const (
	maxWindowRunes = 14000
	windowOverlap  = 6
	// maxWindows bounds one analysis: about 3 hours of speech.
	maxWindows = 40
)

// splitWindows groups lines into runs that fit one model call, overlapping a few
// lines so a point on a boundary is seen whole. Reports whether the transcript
// was longer than maxWindows allows (the rest is not analysed).
func splitWindows(lines []string) (ws []window, truncated bool) {
	i := 0
	for i < len(lines) {
		size, j := 0, i
		for j < len(lines) && (size+len(lines[j])+8 <= maxWindowRunes || j == i) {
			size += len([]rune(lines[j])) + 8
			j++
		}
		ws = append(ws, window{first: i + 1, last: j})
		if j >= len(lines) {
			break
		}
		if len(ws) == maxWindows {
			return ws, true
		}
		next := j - windowOverlap
		if next <= i {
			next = j
		}
		i = next
	}
	return ws, false
}

func numberedLines(lines []string, w window) string {
	var b strings.Builder
	for n := w.first; n <= w.last; n++ {
		b.WriteString("[L")
		b.WriteString(itoa(n))
		b.WriteString("] ")
		b.WriteString(lines[n-1])
		b.WriteByte('\n')
	}
	return b.String()
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var d []byte
	for n > 0 {
		d = append([]byte{byte('0' + n%10)}, d...)
		n /= 10
	}
	return string(d)
}
