// Package routines runs governed agents on a schedule (ADR-018): a routine
// is a trigger (schedule), a timezone, an agent, fixed instructions, a
// destination and a run history. Each run launches the agent as the
// routine's owner under the agent's own approval policy.
package routines

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Schedule kinds.
const (
	KindWeekly = "weekly"
	KindCron   = "cron"
)

// MinInterval is the shortest gap allowed between runs: a routine is a
// recurring instruction for an agent, not a polling loop.
const MinInterval = 15 * time.Minute

// Schedule is when a routine runs.
type Schedule struct {
	Kind     string   `json:"schedule_kind"`
	Days     []int    `json:"days"`  // weekly: 0 = Sunday … 6 = Saturday
	Times    []string `json:"times"` // weekly: "HH:MM"
	Cron     string   `json:"cron"`  // cron: "min hour day-of-month month day-of-week"
	Timezone string   `json:"timezone"`
}

// ErrInvalidSchedule describes a schedule that can't be used.
var ErrInvalidSchedule = errors.New("invalid schedule")

func bad(format string, a ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalidSchedule, fmt.Sprintf(format, a...))
}

// compiled is a validated schedule ready to compute occurrences.
type compiled struct {
	loc     *time.Location
	weekly  map[time.Weekday][]clock
	cron    *cronSpec
	display string
}

type clock struct{ h, m int }

// Compile validates the schedule (including the minimum interval).
func (s Schedule) Compile() (*compiled, error) {
	tz := s.Timezone
	if tz == "" {
		tz = "UTC"
	}
	loc, err := time.LoadLocation(tz)
	if err != nil {
		return nil, bad("unknown timezone %q", tz)
	}
	c := &compiled{loc: loc}
	switch s.Kind {
	case KindWeekly:
		if len(s.Days) == 0 || len(s.Times) == 0 {
			return nil, bad("choose at least one day and one time")
		}
		if len(s.Times) > 24 {
			return nil, bad("at most 24 times a day")
		}
		var times []clock
		for _, t := range s.Times {
			hh, mm, ok := strings.Cut(strings.TrimSpace(t), ":")
			h, err1 := strconv.Atoi(hh)
			m, err2 := strconv.Atoi(mm)
			if !ok || err1 != nil || err2 != nil || h < 0 || h > 23 || m < 0 || m > 59 || len(mm) != 2 {
				return nil, bad("times are HH:MM, got %q", t)
			}
			times = append(times, clock{h, m})
		}
		slices.SortFunc(times, func(a, b clock) int { return (a.h*60 + a.m) - (b.h*60 + b.m) })
		times = slices.Compact(times)
		c.weekly = map[time.Weekday][]clock{}
		for _, d := range s.Days {
			if d < 0 || d > 6 {
				return nil, bad("days are 0 (Sunday) to 6 (Saturday)")
			}
			c.weekly[time.Weekday(d)] = times
		}
	case KindCron:
		spec, err := parseCron(s.Cron)
		if err != nil {
			return nil, err
		}
		c.cron = spec
	default:
		return nil, bad("schedule_kind must be weekly or cron")
	}
	// Enforce the minimum gap over the next few occurrences.
	from := time.Date(2026, 1, 5, 0, 0, 0, 0, loc)
	prev := c.Next(from)
	if prev.IsZero() {
		return nil, bad("the schedule never runs")
	}
	for i := 0; i < 48; i++ {
		n := c.Next(prev)
		if n.IsZero() {
			break
		}
		if n.Sub(prev) < MinInterval {
			return nil, bad("runs must be at least %d minutes apart", int(MinInterval.Minutes()))
		}
		prev = n
	}
	return c, nil
}

// Next returns the first occurrence strictly after t (zero if none within
// five years).
func (c *compiled) Next(t time.Time) time.Time {
	if c.cron != nil {
		return c.cron.next(t.In(c.loc))
	}
	local := t.In(c.loc)
	for d := 0; d < 8; d++ {
		day := time.Date(local.Year(), local.Month(), local.Day()+d, 0, 0, 0, 0, c.loc)
		for _, ck := range c.weekly[day.Weekday()] {
			// time.Date resolves a wall time skipped by a DST change to
			// the equivalent instant after it.
			at := time.Date(day.Year(), day.Month(), day.Day(), ck.h, ck.m, 0, 0, c.loc)
			if at.After(t) {
				return at
			}
		}
	}
	return time.Time{}
}

// cronSpec is a parsed five-field cron expression.
type cronSpec struct {
	minute, hour, dom, month, dow [64]bool
	domAny, dowAny                bool
}

func parseCron(expr string) (*cronSpec, error) {
	f := strings.Fields(expr)
	if len(f) != 5 {
		return nil, bad("cron needs five fields: minute hour day-of-month month day-of-week")
	}
	s := &cronSpec{}
	fields := []struct {
		raw      string
		set      *[64]bool
		min, max int
		name     string
	}{
		{f[0], &s.minute, 0, 59, "minute"},
		{f[1], &s.hour, 0, 23, "hour"},
		{f[2], &s.dom, 1, 31, "day of month"},
		{f[3], &s.month, 1, 12, "month"},
		{f[4], &s.dow, 0, 7, "day of week"},
	}
	for _, fd := range fields {
		if err := parseField(fd.raw, fd.set, fd.min, fd.max); err != nil {
			return nil, bad("%s: %v", fd.name, err)
		}
	}
	if s.dow[7] { // 7 is Sunday too
		s.dow[0] = true
	}
	s.domAny, s.dowAny = f[2] == "*", f[4] == "*"
	return s, nil
}

func parseField(raw string, set *[64]bool, lo, hi int) error {
	for _, part := range strings.Split(raw, ",") {
		step := 1
		if base, st, ok := strings.Cut(part, "/"); ok {
			n, err := strconv.Atoi(st)
			if err != nil || n < 1 {
				return fmt.Errorf("bad step %q", st)
			}
			part, step = base, n
		}
		from, to := lo, hi
		switch {
		case part == "*":
		case strings.Contains(part, "-"):
			a, b, _ := strings.Cut(part, "-")
			x, err1 := strconv.Atoi(a)
			y, err2 := strconv.Atoi(b)
			if err1 != nil || err2 != nil || x > y {
				return fmt.Errorf("bad range %q", part)
			}
			from, to = x, y
		default:
			n, err := strconv.Atoi(part)
			if err != nil {
				return fmt.Errorf("bad value %q", part)
			}
			from = n
			if step == 1 {
				to = n
			}
		}
		if from < lo || to > hi {
			return fmt.Errorf("%d-%d is outside %d-%d", from, to, lo, hi)
		}
		for v := from; v <= to; v += step {
			set[v] = true
		}
	}
	return nil
}

func (s *cronSpec) dayMatches(t time.Time) bool {
	dom, dow := s.dom[t.Day()], s.dow[int(t.Weekday())]
	switch {
	case s.domAny && s.dowAny:
		return true
	case s.domAny:
		return dow
	case s.dowAny:
		return dom
	default: // both restricted: either matches (standard cron)
		return dom || dow
	}
}

func (s *cronSpec) next(t time.Time) time.Time {
	loc := t.Location()
	t = t.Truncate(time.Minute).Add(time.Minute)
	limit := t.AddDate(5, 0, 0)
	for t.Before(limit) {
		switch {
		case !s.month[int(t.Month())]:
			t = time.Date(t.Year(), t.Month()+1, 1, 0, 0, 0, 0, loc)
		case !s.dayMatches(t):
			t = time.Date(t.Year(), t.Month(), t.Day()+1, 0, 0, 0, 0, loc)
		case !s.hour[t.Hour()]:
			t = time.Date(t.Year(), t.Month(), t.Day(), t.Hour()+1, 0, 0, 0, loc)
		case !s.minute[t.Minute()]:
			t = t.Add(time.Minute)
		default:
			return t
		}
	}
	return time.Time{}
}
