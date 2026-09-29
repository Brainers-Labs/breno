package routines

import (
	"errors"
	"testing"
	"time"
)

func mustLoc(t *testing.T, name string) *time.Location {
	loc, err := time.LoadLocation(name)
	if err != nil {
		t.Fatal(err)
	}
	return loc
}

func TestWeeklyNext(t *testing.T) {
	lagos := mustLoc(t, "Africa/Lagos") // UTC+1
	c, err := Schedule{Kind: KindWeekly, Days: []int{1, 3, 5}, Times: []string{"17:30", "09:00"}, Timezone: "Africa/Lagos"}.Compile()
	if err != nil {
		t.Fatal(err)
	}
	// Monday 2026-09-28 10:00 Lagos → same day 17:30, then Wed 09:00.
	from := time.Date(2026, 9, 28, 10, 0, 0, 0, lagos)
	n := c.Next(from)
	if want := time.Date(2026, 9, 28, 17, 30, 0, 0, lagos); !n.Equal(want) {
		t.Fatalf("next = %v, want %v", n, want)
	}
	if want := time.Date(2026, 9, 30, 9, 0, 0, 0, lagos); !c.Next(n).Equal(want) {
		t.Fatalf("after = %v, want %v", c.Next(n), want)
	}
	// Friday evening → Monday 09:00.
	if want := time.Date(2026, 10, 5, 9, 0, 0, 0, lagos); !c.Next(time.Date(2026, 10, 2, 18, 0, 0, 0, lagos)).Equal(want) {
		t.Fatal("weekend should roll to Monday")
	}
	// Exactly at a slot → the next one, never the same slot twice.
	if c.Next(n).Equal(n) {
		t.Fatal("Next must be strictly after")
	}
}

// 08:00 New York stays 08:00 local across the DST change.
func TestWeeklyAcrossDST(t *testing.T) {
	ny := mustLoc(t, "America/New_York")
	c, err := Schedule{Kind: KindWeekly, Days: []int{0, 1, 2, 3, 4, 5, 6}, Times: []string{"08:00"}, Timezone: "America/New_York"}.Compile()
	if err != nil {
		t.Fatal(err)
	}
	before := c.Next(time.Date(2026, 10, 30, 12, 0, 0, 0, ny)) // Oct 31, EDT; DST ends Nov 1 at 02:00
	after := c.Next(before)
	if before.In(ny).Hour() != 8 || after.In(ny).Hour() != 8 || after.Sub(before) != 25*time.Hour {
		t.Fatalf("DST: %v → %v", before, after)
	}
}

func TestCron(t *testing.T) {
	utc := time.UTC
	for _, c := range []struct {
		expr string
		from time.Time
		want time.Time
	}{
		{"0 9 * * 1-5", time.Date(2026, 10, 2, 9, 0, 0, 0, utc), time.Date(2026, 10, 5, 9, 0, 0, 0, utc)},     // Fri 9:00 → Mon
		{"30 */6 * * *", time.Date(2026, 10, 2, 6, 31, 0, 0, utc), time.Date(2026, 10, 2, 12, 30, 0, 0, utc)}, // every 6h
		{"0 8 1 * *", time.Date(2026, 10, 2, 0, 0, 0, 0, utc), time.Date(2026, 11, 1, 8, 0, 0, 0, utc)},       // monthly
		{"0 8 13 * 5", time.Date(2026, 10, 2, 9, 0, 0, 0, utc), time.Date(2026, 10, 9, 8, 0, 0, 0, utc)},      // dom OR dow
		{"0 0 29 2 *", time.Date(2026, 3, 1, 0, 0, 0, 0, utc), time.Date(2028, 2, 29, 0, 0, 0, 0, utc)},       // leap day
		{"15 10 * * 7", time.Date(2026, 10, 2, 0, 0, 0, 0, utc), time.Date(2026, 10, 4, 10, 15, 0, 0, utc)},   // 7 = Sunday
	} {
		cs, err := Schedule{Kind: KindCron, Cron: c.expr}.Compile()
		if err != nil {
			t.Fatalf("%s: %v", c.expr, err)
		}
		if got := cs.Next(c.from); !got.Equal(c.want) {
			t.Fatalf("%s from %v = %v, want %v", c.expr, c.from, got, c.want)
		}
	}
}

func TestInvalidSchedules(t *testing.T) {
	for _, s := range []Schedule{
		{Kind: KindWeekly, Days: []int{1}, Times: []string{"9:0"}},
		{Kind: KindWeekly, Days: []int{7}, Times: []string{"09:00"}},
		{Kind: KindWeekly, Days: []int{1}},
		{Kind: KindWeekly, Days: []int{1}, Times: []string{"09:00"}, Timezone: "Mars/Olympus"},
		{Kind: KindWeekly, Days: []int{1}, Times: []string{"09:00", "09:10"}}, // 10 minutes apart
		{Kind: KindCron, Cron: "* * * * *"},                                   // every minute
		{Kind: KindCron, Cron: "*/5 * * * *"},
		{Kind: KindCron, Cron: "0 9 * *"},
		{Kind: KindCron, Cron: "61 9 * * *"},
		{Kind: KindCron, Cron: "0 9 30 2 *"}, // never
		{Kind: "hourly"},
	} {
		if _, err := s.Compile(); !errors.Is(err, ErrInvalidSchedule) {
			t.Errorf("%+v should be invalid, got %v", s, err)
		}
	}
	if _, err := (Schedule{Kind: KindCron, Cron: "*/15 * * * *"}).Compile(); err != nil {
		t.Fatalf("every 15 minutes is the minimum and allowed: %v", err)
	}
}
