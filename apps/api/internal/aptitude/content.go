package aptitude

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
)

// ContentQuestion is one line of content/aptitude/questions/<topic>.jsonl.
type ContentQuestion struct {
	Key          string   `json:"key"`
	Topic        string   `json:"topic"`
	Difficulty   string   `json:"difficulty"`
	Stem         string   `json:"stem"`
	Options      []string `json:"options"`
	CorrectIndex int      `json:"correct_index"`
	Explanation  string   `json:"explanation"`
	Source       string   `json:"source"`
	SourceID     string   `json:"source_id"`
	License      string   `json:"license"`
}

var keyRe = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{2,60}$`)

// Validate rejects a question that would confuse a student. The seeder refuses to
// write anything until every line passes.
func (q ContentQuestion) Validate(topics map[string]bool) error {
	switch {
	case !keyRe.MatchString(q.Key):
		return fmt.Errorf("bad key %q", q.Key)
	case !topics[q.Topic]:
		return fmt.Errorf("unknown topic %q", q.Topic)
	case q.Difficulty != "easy" && q.Difficulty != "medium" && q.Difficulty != "hard":
		return fmt.Errorf("bad difficulty %q", q.Difficulty)
	case len(strings.TrimSpace(q.Stem)) < 10:
		return errors.New("stem is too short")
	case len(q.Options) < 3 || len(q.Options) > 6:
		return fmt.Errorf("%d options, want 3 to 6", len(q.Options))
	case q.CorrectIndex < 0 || q.CorrectIndex >= len(q.Options):
		return fmt.Errorf("correct_index %d out of range", q.CorrectIndex)
	case q.Source == "" || q.License == "":
		return errors.New("source and license are required")
	}
	seen := map[string]bool{}
	for i, o := range q.Options {
		n := strings.ToLower(strings.TrimSpace(o))
		if n == "" {
			return fmt.Errorf("option %d is empty", i+1)
		}
		if seen[n] {
			return fmt.Errorf("duplicate option %q", o)
		}
		seen[n] = true
	}
	return nil
}
