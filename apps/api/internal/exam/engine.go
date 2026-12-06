// Package exam holds the Aptitude exam engine: shuffling, marking, percentiles,
// the HTTP handlers and the sweeper that closes exams whose time ran out.
//
// The pure functions in this file have no database access so they can be tested alone.
package exam

import (
	"math"
	"math/rand/v2"
	"regexp"
)

// MaxTimePerQuestionMS caps the time recorded for one question (10 minutes), so a
// tab left open overnight cannot distort per-question timings.
const MaxTimePerQuestionMS = 10 * 60 * 1000

// MinPercentileAttempts is how many finished attempts an exam template needs
// before a percentile is shown. With fewer, the number would mislead.
const MinPercentileAttempts = 20

type Rules struct {
	Correct float64 // marks added for a right answer
	Wrong   float64 // marks subtracted for a wrong answer (stored positive)
}

type Tally struct {
	Correct, Wrong, Skipped int
	Score                   float64
}

// Score marks an exam. chosen[i] is the canonical option index picked for
// question i, or -1 when skipped; keys[i] is that question's right index.
func Score(r Rules, chosen, keys []int) Tally {
	var t Tally
	for i, k := range keys {
		switch {
		case i >= len(chosen) || chosen[i] < 0:
			t.Skipped++
		case chosen[i] == k:
			t.Correct++
		default:
			t.Wrong++
		}
	}
	t.Score = float64(t.Correct)*r.Correct - float64(t.Wrong)*r.Wrong
	return t
}

// ClampTimeMS keeps a reported time inside 0..MaxTimePerQuestionMS.
func ClampTimeMS(ms int) int {
	if ms < 0 {
		return 0
	}
	if ms > MaxTimePerQuestionMS {
		return MaxTimePerQuestionMS
	}
	return ms
}

// Percentile is the share of finished attempts (including this one) that
// scored strictly lower. ok is false when there are too few attempts to show it.
func Percentile(total, below int) (pct int, ok bool) {
	if total < MinPercentileAttempts || below < 0 || below > total {
		return 0, false
	}
	return int(math.Floor(float64(below) * 100 / float64(total))), true
}

// pinned options keep their place at the end, because shuffling "None of these" into the
// middle of a list makes the question read wrong.
var pinned = regexp.MustCompile(`(?i)^\s*(none of (these|the above)|all of (these|the above)|both .* and .*|neither .*)\s*\.?$`)

// ShuffleOptions returns the order to show options in: order[j] is the canonical
// index shown at position j. Pinned options stay last, in their original order.
func ShuffleOptions(opts []string, rng *rand.Rand) []int {
	var free, fixed []int
	for i, o := range opts {
		if pinned.MatchString(o) {
			fixed = append(fixed, i)
		} else {
			free = append(free, i)
		}
	}
	rng.Shuffle(len(free), func(a, b int) { free[a], free[b] = free[b], free[a] })
	return append(free, fixed...)
}

// Permutation is a random order of 0..n-1, used to shuffle the question order.
func Permutation(n int, rng *rand.Rand) []int { return rng.Perm(n) }
