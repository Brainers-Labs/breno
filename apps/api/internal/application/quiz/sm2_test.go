package quiz

import (
	"testing"
	"time"
)

func newState() ReviewState {
	return ReviewState{EaseFactor: 2.5, IntervalDays: 0, Repetitions: 0}
}

func TestNextReview_FirstCorrectAnswerSchedulesOneDayOut(t *testing.T) {
	now := time.Now()
	s, due := NextReview(newState(), true, now)

	if s.Repetitions != 1 || s.IntervalDays != 1 {
		t.Errorf("state = %+v, want repetitions=1 interval=1", s)
	}
	if got := due.Sub(now); got != 24*time.Hour {
		t.Errorf("due in %v, want 24h", got)
	}
}

func TestNextReview_SecondCorrectAnswerSchedulesSixDaysOut(t *testing.T) {
	now := time.Now()
	s, _ := NextReview(newState(), true, now)
	s, due := NextReview(s, true, now)

	if s.Repetitions != 2 || s.IntervalDays != 6 {
		t.Errorf("state = %+v, want repetitions=2 interval=6", s)
	}
	if got := due.Sub(now); got != 6*24*time.Hour {
		t.Errorf("due in %v, want 6 days", got)
	}
}

func TestNextReview_LaterIntervalsGrowByTheEaseFactor(t *testing.T) {
	now := time.Now()
	s := newState()
	for i := 0; i < 3; i++ {
		s, _ = NextReview(s, true, now)
	}
	// Third review: interval = round(6 × EF). At grade 4 the ease adjustment
	// is exactly zero (0.1 − 1·(0.08 + 0.02)), so EF holds at 2.5 and the
	// third interval lands at 15 days.
	if s.IntervalDays != 15 {
		t.Errorf("third interval = %v, want round(6 × 2.5) = 15", s.IntervalDays)
	}
	if s.Repetitions != 3 {
		t.Fatalf("repetitions = %d, want 3", s.Repetitions)
	}
	if s.IntervalDays < 6 {
		t.Errorf("interval = %v, want growth beyond the 6-day step", s.IntervalDays)
	}
}

func TestNextReview_WrongAnswerResetsTheLadderButNotTheDamageToEase(t *testing.T) {
	now := time.Now()
	s := newState()
	for i := 0; i < 3; i++ {
		s, _ = NextReview(s, true, now)
	}
	easeBefore := s.EaseFactor

	s, due := NextReview(s, false, now)

	if s.Repetitions != 0 || s.IntervalDays != 1 {
		t.Errorf("state = %+v, want the ladder reset to repetitions=0 interval=1", s)
	}
	if s.EaseFactor >= easeBefore {
		t.Errorf("ease factor %v should drop after a failure (was %v)", s.EaseFactor, easeBefore)
	}
	if got := due.Sub(now); got != 24*time.Hour {
		t.Errorf("a failed question should come back in 1 day, got %v", got)
	}
}

func TestNextReview_EaseFactorNeverDropsBelowTheFloor(t *testing.T) {
	now := time.Now()
	s := newState()
	for i := 0; i < 50; i++ {
		s, _ = NextReview(s, false, now)
	}
	if s.EaseFactor != minEaseFactor {
		t.Errorf("ease factor = %v after persistent failure, want the %v floor", s.EaseFactor, minEaseFactor)
	}
}

// The scheduling must diverge: a question answered right repeatedly gets
// pushed far into the future; one answered wrong stays close. This is the
// entire point of the feature.
func TestNextReview_CorrectAndIncorrectHistoriesDiverge(t *testing.T) {
	now := time.Now()
	good, bad := newState(), newState()
	var goodDue, badDue time.Time
	for i := 0; i < 5; i++ {
		good, goodDue = NextReview(good, true, now)
		bad, badDue = NextReview(bad, false, now)
	}
	if !goodDue.After(badDue.Add(7 * 24 * time.Hour)) {
		t.Errorf("after 5 reviews, a known question (due %v) should be scheduled well past a struggling one (due %v)", goodDue, badDue)
	}
}
