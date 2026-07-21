package quiz

import (
	"math"
	"time"
)

// ReviewState is a question's SM-2 scheduling state — everything the
// algorithm needs to compute the next due date, nothing else.
type ReviewState struct {
	EaseFactor   float64
	IntervalDays float64
	Repetitions  int
}

// sm2 quality grades. Classic SM-2 grades recall 0–5; a multiple-choice
// answer only carries one bit, so it maps onto the two grades that bit can
// honestly support: a correct pick is "correct with hesitation" (4), never
// "perfect" (5) — recognition among four options is weaker evidence than
// free recall — and a wrong pick is a failing grade (2), which resets the
// repetition ladder.
const (
	gradeCorrect   = 4.0
	gradeIncorrect = 2.0
	minEaseFactor  = 1.3
)

// NextReview applies one SM-2 review to a question's state and returns the
// updated state plus when the question is next due, relative to now.
//
// The interval ladder is standard SM-2: first successful review → 1 day,
// second → 6 days, then previous × ease factor. A failed review resets the
// ladder to the start (due again in 1 day) but keeps the reduced ease
// factor, so a chronically-missed question climbs back more slowly.
func NextReview(s ReviewState, correct bool, now time.Time) (ReviewState, time.Time) {
	grade := gradeIncorrect
	if correct {
		grade = gradeCorrect
	}

	// Ease factor update — the same formula for pass and fail:
	// EF' = EF + (0.1 − (5−q)·(0.08 + (5−q)·0.02)), floored at 1.3.
	q := 5.0 - grade
	s.EaseFactor += 0.1 - q*(0.08+q*0.02)
	if s.EaseFactor < minEaseFactor {
		s.EaseFactor = minEaseFactor
	}

	if !correct {
		s.Repetitions = 0
		s.IntervalDays = 1
	} else {
		s.Repetitions++
		switch s.Repetitions {
		case 1:
			s.IntervalDays = 1
		case 2:
			s.IntervalDays = 6
		default:
			s.IntervalDays = math.Round(s.IntervalDays * s.EaseFactor)
		}
	}

	due := now.Add(time.Duration(s.IntervalDays * 24 * float64(time.Hour)))
	return s, due
}
