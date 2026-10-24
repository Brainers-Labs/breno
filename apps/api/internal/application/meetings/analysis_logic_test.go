package meetings

import (
	"bytes"
	"strings"
	"testing"
)

var sampleLines = []string{
	"[00:00] Sarah: Welcome everyone, let's start with the budget.",
	"[00:02] Tom: The Q3 budget is over by twelve percent because of the new hires.",
	"[04:30] Sarah: I'll send the revised forecast to finance by Friday.",
	"Priya: Maybe we should freeze hiring until the forecast is approved.",
	"Tom: Can someone confirm the launch date?",
	"Sarah: The launch is set for November 14th.",
}

func verifyOne(t *testing.T, raw rawFinding) (Finding, bool) {
	t.Helper()
	return verify(raw, sampleLines, newMatcher(sampleLines), LineMinutes(sampleLines))
}

func TestSegmentTranscriptNumbersLinesAndSplitsLongParagraphs(t *testing.T) {
	got := SegmentTranscript("First line.\r\n\r\n  Second line.  \n")
	if len(got) != 2 || got[0] != "First line." || got[1] != "Second line." {
		t.Fatalf("got %q", got)
	}
	// A transcript returned as one paragraph still gets citable lines.
	para := strings.Repeat("This is a sentence that goes on for a little while. ", 40)
	lines := SegmentTranscript(para)
	if len(lines) < 4 {
		t.Fatalf("a %d-rune paragraph became %d line(s)", len([]rune(para)), len(lines))
	}
	for i, l := range lines {
		if n := len([]rune(l)); n > maxSegmentRunes {
			t.Errorf("line %d has %d runes, max %d", i+1, n, maxSegmentRunes)
		}
		if !strings.HasSuffix(l, ".") {
			t.Errorf("line %d does not end at a sentence: %q", i+1, l)
		}
	}
	// Same input, same lines: the page and the analysis must agree.
	again := SegmentTranscript(para)
	if strings.Join(again, "|") != strings.Join(lines, "|") {
		t.Error("SegmentTranscript is not deterministic")
	}
}

func TestSegmentTranscriptHandlesTextWithoutSpacesOrSentenceEnds(t *testing.T) {
	// Languages written without spaces, and text with no punctuation at all.
	long := strings.Repeat("会议讨论了预算问题", 120)
	for _, l := range SegmentTranscript(long) {
		if len([]rune(l)) > maxSegmentRunes {
			t.Fatalf("segment too long: %d", len([]rune(l)))
		}
	}
	if got := strings.Join(SegmentTranscript(long), ""); got != long {
		t.Error("splitting lost or changed text")
	}
}

func TestLineMinutes(t *testing.T) {
	m := LineMinutes(sampleLines)
	want := []int{0, 0, 4, 4, 4, 4} // later lines inherit the last timestamp
	for i, w := range want {
		if m[i] == nil || *m[i] != w {
			t.Errorf("line %d minute = %v, want %d", i+1, m[i], w)
		}
	}
	// No timestamps anywhere: nothing is invented.
	for i, v := range LineMinutes([]string{"Anna: hello", "Ben: hi"}) {
		if v != nil {
			t.Errorf("line %d got a minute without a timestamp", i+1)
		}
	}
	// H:MM:SS counts hours.
	h := LineMinutes([]string{"[01:15:30] Late remark"})
	if h[0] == nil || *h[0] != 75 {
		t.Errorf("1:15:30 = %v, want minute 75", h[0])
	}
	// Text that merely contains a time is not a timestamp.
	if v := LineMinutes([]string{"We meet at 10:30 tomorrow"})[0]; v != nil {
		t.Error("a time inside a sentence was read as a timestamp")
	}
}

func TestVerifyKeepsAFindingWhoseQuoteIsInTheTranscript(t *testing.T) {
	f, ok := verifyOne(t, rawFinding{
		Kind: "commitment", Topic: "Budget", Text: "Sarah will send the revised forecast to finance.",
		Speaker: "Sarah", Owner: "Sarah", OwnerCertain: true, Confidence: "high",
		Quote: "I'll send the revised forecast to finance by Friday", LineStart: 3, LineEnd: 3,
	})
	if !ok {
		t.Fatal("a supported finding was dropped")
	}
	c := f.Citations[0]
	if c.LineStart != 3 || c.LineEnd != 3 {
		t.Errorf("lines = %d-%d, want 3-3", c.LineStart, c.LineEnd)
	}
	if c.Minute == nil || *c.Minute != 4 {
		t.Errorf("minute = %v, want 4", c.Minute)
	}
	if f.Owner != "Sarah" || f.Confidence != "high" {
		t.Errorf("owner=%q confidence=%q", f.Owner, f.Confidence)
	}
	// The quote shown is the transcript's own words, not the model's copy.
	if !strings.Contains(c.Quote, "[04:30] Sarah:") {
		t.Errorf("quote = %q, want the transcript line", c.Quote)
	}
}

// The model's line numbers are not trusted: the lines come from where the quote is.
func TestVerifyFindsTheRealLinesNotTheModelsGuess(t *testing.T) {
	f, ok := verifyOne(t, rawFinding{Kind: "question", Text: "Tom asked for the launch date.", Confidence: "high",
		Quote: "Can someone confirm the launch date?", LineStart: 1, LineEnd: 1})
	if !ok || f.Citations[0].LineStart != 5 {
		t.Fatalf("ok=%v finding=%+v, want line 5", ok, f)
	}
}

func TestVerifyDropsAFindingWhoseQuoteIsNotInTheTranscript(t *testing.T) {
	for _, q := range []string{
		"We agreed to cancel the launch entirely", // invented
		"",   // no evidence at all
		"ok", // too short to prove anything
	} {
		if f, ok := verifyOne(t, rawFinding{Kind: "decision", Text: "Cancel the launch.", Confidence: "high", Quote: q}); ok {
			t.Errorf("quote %q kept: %+v", q, f)
		}
	}
}

func TestVerifyDropsUnknownKindsAndEmptyText(t *testing.T) {
	if _, ok := verifyOne(t, rawFinding{Kind: "gossip", Text: "x", Quote: "Welcome everyone, let's start"}); ok {
		t.Error("unknown kind kept")
	}
	if _, ok := verifyOne(t, rawFinding{Kind: "issue", Text: "  ", Quote: "Welcome everyone, let's start"}); ok {
		t.Error("empty text kept")
	}
	if f, ok := verifyOne(t, rawFinding{Kind: "Recommendation", Text: "Freeze hiring.", Confidence: "medium",
		Quote: "Maybe we should freeze hiring until the forecast is approved"}); !ok || f.Kind != "suggestion" {
		t.Errorf("alias not mapped: %+v ok=%v", f, ok)
	}
}

func TestVerifyMatchesDespitePunctuationAndCase(t *testing.T) {
	_, ok := verifyOne(t, rawFinding{Kind: "announcement", Text: "Launch is Nov 14.", Confidence: "high",
		Quote: "the launch is set for NOVEMBER 14th"})
	if !ok {
		t.Fatal("a quote differing only in case and punctuation was rejected")
	}
}

func TestVerifyAcceptsAQuoteSpanningLines(t *testing.T) {
	f, ok := verifyOne(t, rawFinding{Kind: "issue", Text: "Hiring and forecast.", Confidence: "high",
		Quote: "freeze hiring until the forecast is approved. Tom: Can someone confirm"})
	if !ok || f.Citations[0].LineStart != 4 || f.Citations[0].LineEnd != 5 {
		t.Fatalf("ok=%v %+v, want lines 4-5", ok, f.Citations)
	}
}

func TestVerifyDowngradesAPartialMatch(t *testing.T) {
	f, ok := verifyOne(t, rawFinding{Kind: "issue", Text: "Budget overrun.", Confidence: "high",
		Quote: "The Q3 budget is over by twelve percent because of something the model made up"})
	if !ok {
		t.Fatal("a quote whose opening is in the transcript should still be placed")
	}
	if f.Confidence != "medium" {
		t.Errorf("confidence = %q, want medium for a partial match", f.Confidence)
	}
}

// The owner rule: certain AND named in the cited lines.
func TestOwnerIsOnlyAssignedWhenTheTranscriptNamesThem(t *testing.T) {
	cases := []struct {
		name      string
		owner     string
		certain   bool
		quote     string
		wantOwner string
	}{
		{"speaker commits for themselves", "Sarah", true, "I'll send the revised forecast to finance by Friday", "Sarah"},
		{"first name is enough for a full name", "Sarah Johnson", true, "I'll send the revised forecast to finance by Friday", "Sarah Johnson"},
		{"model unsure", "Sarah", false, "I'll send the revised forecast to finance by Friday", ""},
		{"owner never appears in the cited lines", "Mike", true, "I'll send the revised forecast to finance by Friday", ""},
		{"no owner given", "", true, "I'll send the revised forecast to finance by Friday", ""},
		{"a name that is only part of another word", "Tom", true, "I'll send the revised forecast to finance by Friday", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f, ok := verifyOne(t, rawFinding{Kind: "commitment", Text: "Send the forecast.", Confidence: "high",
				Owner: c.owner, OwnerCertain: c.certain, Quote: c.quote})
			if !ok {
				t.Fatal("finding dropped")
			}
			if f.Owner != c.wantOwner {
				t.Errorf("owner = %q, want %q", f.Owner, c.wantOwner)
			}
		})
	}
}

// A finding about people is assessed on the transcript's own language.
func TestVerifyWorksOnNonEnglishTranscripts(t *testing.T) {
	lines := []string{
		"Marie : Nous devons livrer le rapport avant la fin du mois.",
		"عمر: سأرسل الميزانية المعدلة يوم الخميس.",
		"Carlos: Propongo que contratemos a dos personas más en el equipo.",
		"李明：我们下周三之前完成评审。",
	}
	mt := newMatcher(lines)
	min := LineMinutes(lines)
	for _, c := range []struct {
		quote, owner string
		line         int
	}{
		{"Nous devons livrer le rapport avant la fin du mois", "Marie", 1},
		{"سأرسل الميزانية المعدلة يوم الخميس", "عمر", 2},
		{"Propongo que contratemos a dos personas más", "Carlos", 3},
		{"我们下周三之前完成评审", "李明", 4},
	} {
		f, ok := verify(rawFinding{Kind: "commitment", Text: "x", Confidence: "high", Owner: c.owner, OwnerCertain: true, Quote: c.quote}, lines, mt, min)
		if !ok || f.Citations[0].LineStart != c.line {
			t.Errorf("%q: ok=%v %+v, want line %d", c.quote, ok, f.Citations, c.line)
			continue
		}
		if f.Owner != c.owner {
			t.Errorf("%q: owner = %q, want %q", c.quote, f.Owner, c.owner)
		}
	}
}

func TestMergeFindingsRemovesOverlapDuplicatesAndOrdersByLine(t *testing.T) {
	mk := func(kind, text, quote string, line int, conf, owner string) Finding {
		return Finding{Kind: kind, Text: text, Confidence: conf, Owner: owner, Citations: []Citation{{Quote: quote, LineStart: line, LineEnd: line}}}
	}
	got := mergeFindings([]Finding{
		mk("commitment", "Send the forecast.", "I will send it", 30, "medium", ""),
		mk("issue", "Budget overrun.", "over by twelve percent", 2, "high", ""),
		mk("commitment", "Send the forecast!", "I will send it", 30, "high", "Sarah"), // same point seen by the next window
	})
	if len(got) != 2 {
		t.Fatalf("got %d findings, want 2: %+v", len(got), got)
	}
	if got[0].Kind != "issue" || got[1].Kind != "commitment" {
		t.Errorf("not in transcript order: %v, %v", got[0].Kind, got[1].Kind)
	}
	if got[1].Confidence != "high" || got[1].Owner != "Sarah" {
		t.Errorf("the duplicate's stronger details were lost: %+v", got[1])
	}
}

func TestSplitWindowsOverlapsAndStops(t *testing.T) {
	lines := make([]string, 2000)
	for i := range lines {
		lines[i] = strings.Repeat("word ", 20)
	}
	ws, truncated := splitWindows(lines)
	if len(ws) < 2 {
		t.Fatalf("a long transcript made %d window(s)", len(ws))
	}
	for i := 1; i < len(ws); i++ {
		if ws[i].first > ws[i-1].last+1 {
			t.Errorf("gap between windows %d and %d", i, i+1)
		}
		if ws[i].first > ws[i-1].last-windowOverlap+1 && ws[i].first != ws[i-1].last+1 {
			t.Errorf("windows %d and %d do not overlap", i, i+1)
		}
	}
	if ws[len(ws)-1].last != len(lines) && !truncated {
		t.Errorf("last window ends at %d of %d without truncation", ws[len(ws)-1].last, len(lines))
	}
	// A transcript past the cap is cut and says so.
	huge := make([]string, 60000)
	for i := range huge {
		huge[i] = strings.Repeat("word ", 40)
	}
	ws, truncated = splitWindows(huge)
	if !truncated || len(ws) != maxWindows {
		t.Errorf("windows=%d truncated=%v, want %d and true", len(ws), truncated, maxWindows)
	}
	// One enormous line still makes progress.
	if ws, _ := splitWindows([]string{strings.Repeat("x", 50000)}); len(ws) != 1 {
		t.Errorf("one huge line made %d windows", len(ws))
	}
}

func TestWriteAnalysisCSVEscapesFormulas(t *testing.T) {
	min := 4
	a := &Analysis{MeetingTitle: "=HYPERLINK(\"http://evil\")", MeetingDate: "2026-10-14", Findings: []Finding{{
		Kind: "commitment", Topic: "+topic", Text: "@cmd, with \"quotes\"", Speaker: "Sarah", Owner: "-owner", Confidence: "high",
		Citations: []Citation{{Quote: "quote", LineStart: 3, LineEnd: 5, Minute: &min}},
	}}}
	var buf bytes.Buffer
	if err := WriteAnalysisCSV(&buf, a); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	for _, bad := range []string{",=HYPERLINK", ",+topic", ",@cmd", ",-owner"} {
		if strings.Contains(out, bad) || strings.HasPrefix(out, bad[1:]) {
			t.Errorf("an unescaped formula cell %q in the CSV", bad)
		}
	}
	if !strings.Contains(out, "3-5") || !strings.Contains(out, ",4,") {
		t.Errorf("lines and minute missing: %s", out)
	}
	if !strings.HasPrefix(out, "Meeting,Date,Type,") {
		t.Errorf("header row missing: %s", out)
	}
}

// A transcript returned as one paragraph is cut into sentences, so a citation
// points at the sentence that was meant and not at a wall of text.
func TestSegmentTranscriptCutsAParagraphIntoSentenceSizedLines(t *testing.T) {
	para := "Good morning Tunde, welcome to your first operations meeting and to the team. " +
		"Please read the Apapa container release procedure by Wednesday afternoon, it is short. " +
		"Anything above one hundred dollars needs my approval, below that the account manager decides. " +
		"Maybe we should add the free time end date to every booking confirmation for customers."
	lines := SegmentTranscript(para)
	if len(lines) != 4 {
		t.Fatalf("got %d lines, want one per sentence (4): %q", len(lines), lines)
	}
	if !strings.HasPrefix(lines[1], "Please read the Apapa") || !strings.HasSuffix(lines[1], "it is short.") {
		t.Errorf("line 2 = %q", lines[1])
	}
	for i, l := range lines {
		if n := len([]rune(l)); n > maxSegmentRunes || n < 40 {
			t.Errorf("line %d has %d runes", i+1, n)
		}
	}
}
