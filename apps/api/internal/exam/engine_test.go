package exam

import (
	"math/rand/v2"
	"slices"
	"testing"
)

func TestScore(t *testing.T) {
	r := Rules{Correct: 1, Wrong: 0.25}
	got := Score(r, []int{2, 0, -1, 1}, []int{2, 1, 3, 1})
	if got.Correct != 2 || got.Wrong != 1 || got.Skipped != 1 || got.Score != 1.75 {
		t.Fatalf("got %+v", got)
	}
}

func TestScoreMissingAnswersCountAsSkipped(t *testing.T) {
	got := Score(Rules{1, 0}, nil, []int{0, 1, 2})
	if got.Skipped != 3 || got.Score != 0 {
		t.Fatalf("got %+v", got)
	}
}

func TestScoreCanBeNegative(t *testing.T) {
	got := Score(Rules{1, 0.5}, []int{1, 1}, []int{0, 0})
	if got.Score != -1 {
		t.Fatalf("got %+v", got)
	}
}

func TestClampTime(t *testing.T) {
	for in, want := range map[int]int{-5: 0, 0: 0, 1234: 1234, 9_999_999: MaxTimePerQuestionMS} {
		if got := ClampTimeMS(in); got != want {
			t.Errorf("ClampTimeMS(%d) = %d, want %d", in, got, want)
		}
	}
}

func TestPercentile(t *testing.T) {
	if _, ok := Percentile(19, 10); ok {
		t.Fatal("19 attempts must not show a percentile")
	}
	if p, ok := Percentile(20, 10); !ok || p != 50 {
		t.Fatalf("got %d %v", p, ok)
	}
	if p, ok := Percentile(143, 117); !ok || p != 81 {
		t.Fatalf("got %d %v", p, ok)
	}
	if _, ok := Percentile(30, 31); ok {
		t.Fatal("below > total is invalid")
	}
}

func TestShuffleOptionsKeepsPinnedLastAndIsAPermutation(t *testing.T) {
	opts := []string{"12", "15", "18", "20", "None of these"}
	for seed := uint64(0); seed < 50; seed++ {
		order := ShuffleOptions(opts, rand.New(rand.NewPCG(seed, 1)))
		if order[len(order)-1] != 4 {
			t.Fatalf("seed %d: pinned option moved: %v", seed, order)
		}
		sorted := slices.Clone(order)
		slices.Sort(sorted)
		if !slices.Equal(sorted, []int{0, 1, 2, 3, 4}) {
			t.Fatalf("seed %d: not a permutation: %v", seed, order)
		}
	}
}

func TestShuffleOptionsActuallyShuffles(t *testing.T) {
	opts := []string{"a1", "b2", "c3", "d4", "e5"}
	seen := map[string]bool{}
	for seed := uint64(0); seed < 40; seed++ {
		seen[ordKey(ShuffleOptions(opts, rand.New(rand.NewPCG(seed, 7))))] = true
	}
	if len(seen) < 10 {
		t.Fatalf("only %d distinct orders in 40 shuffles", len(seen))
	}
}

func ordKey(o []int) string {
	b := make([]byte, len(o))
	for i, v := range o {
		b[i] = byte('0' + v)
	}
	return string(b)
}
