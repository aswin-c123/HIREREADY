package interview

import (
	"encoding/json"
	"strings"
	"unicode"

	"hireready/api/internal/db/gen"
)

// Topic is one planned question. Its question, key points and reference stay on the server until the report.
type Topic struct {
	ID          int             `json:"id"`
	Kind        string          `json:"kind"` // intro, resume, jd, dsa, corecs, hr, closing
	Title       string          `json:"title"`
	Source      string          `json:"source"`
	Grading     string          `json:"grading"` // reference, ai, none
	Question    string          `json:"question"`
	KeyPoints   []string        `json:"key_points"`
	Why         string          `json:"why"`
	Quote       *string         `json:"quote"`
	Requirement *string         `json:"requirement"`
	Reference   json.RawMessage `json:"reference"`
	Enabled     bool            `json:"enabled"`
}

// secondsPerQuestion sizes the clock: the interviewer wraps up when it is far over.
const secondsPerQuestion = 140

func parseTopics(raw json.RawMessage) []Topic {
	var t []Topic
	_ = json.Unmarshal(raw, &t)
	return t
}

func enabledIdx(topics []Topic) []int {
	var out []int
	for i, t := range topics {
		if t.Enabled {
			out = append(out, i)
		}
	}
	return out
}

// locked topics cannot be switched off: the opening and the closing frame the interview.
func locked(t Topic) bool { return t.Kind == "intro" || t.Kind == "closing" }

func positionOf(enabled []int, idx int) int {
	for p, i := range enabled {
		if i == idx {
			return p
		}
	}
	return 0
}

type Progress struct {
	Index int `json:"index"` // 1 based, among the topics that are switched on
	Total int `json:"total"`
}

func progress(topics []Topic, cur int) Progress {
	en := enabledIdx(topics)
	return Progress{Index: positionOf(en, cur) + 1, Total: len(en)}
}

// cleanText removes control characters and trims. Resume and job text is data, never markup.
func cleanText(s string) string {
	s = strings.Map(func(r rune) rune {
		if r == '\n' || r == '\t' {
			return r
		}
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, s)
	return strings.TrimSpace(s)
}

func claimsOf(analysis json.RawMessage) []string {
	var a struct {
		Claims []string `json:"claims"`
	}
	_ = json.Unmarshal(analysis, &a)
	return a.Claims
}

func requirementsOf(analysis json.RawMessage) []json.RawMessage {
	var a struct {
		Requirements []json.RawMessage `json:"requirements"`
	}
	_ = json.Unmarshal(analysis, &a)
	if a.Requirements == nil {
		return []json.RawMessage{}
	}
	return a.Requirements
}

func roleOf(analysis json.RawMessage) string {
	var a struct {
		Role string `json:"role"`
	}
	_ = json.Unmarshal(analysis, &a)
	return a.Role
}

func bankFrom(rows []gen.InterviewBankRow) []BankQ {
	out := make([]BankQ, 0, len(rows))
	for _, r := range rows {
		var opts []string
		if json.Unmarshal(r.Options, &opts) != nil || int(r.CorrectIndex) >= len(opts) {
			continue
		}
		out = append(out, BankQ{ID: r.ID.String(), Topic: r.Topic, Stem: r.Stem, Answer: opts[r.CorrectIndex], Explanation: r.Explanation})
	}
	return out
}

func mustJSON(v any) json.RawMessage {
	b, err := json.Marshal(v)
	if err != nil {
		return json.RawMessage("{}")
	}
	return b
}
