package aptitude

import "testing"

func good() ContentQuestion {
	return ContentQuestion{Key: "mqa-0001", Topic: "percentages", Difficulty: "medium", Stem: "What is 20% of 150?",
		Options: []string{"20", "30", "40"}, CorrectIndex: 1, Source: "MathQA", License: "Apache-2.0"}
}

func TestValidateAcceptsGood(t *testing.T) {
	if err := good().Validate(map[string]bool{"percentages": true}); err != nil {
		t.Fatal(err)
	}
}

func TestValidateRejects(t *testing.T) {
	topics := map[string]bool{"percentages": true}
	cases := map[string]func(*ContentQuestion){
		"bad key":          func(q *ContentQuestion) { q.Key = "X" },
		"unknown topic":    func(q *ContentQuestion) { q.Topic = "nope" },
		"bad difficulty":   func(q *ContentQuestion) { q.Difficulty = "insane" },
		"short stem":       func(q *ContentQuestion) { q.Stem = "hi" },
		"two options":      func(q *ContentQuestion) { q.Options = []string{"1", "2"} },
		"index too big":    func(q *ContentQuestion) { q.CorrectIndex = 3 },
		"negative index":   func(q *ContentQuestion) { q.CorrectIndex = -1 },
		"no license":       func(q *ContentQuestion) { q.License = "" },
		"empty option":     func(q *ContentQuestion) { q.Options[0] = "  " },
		"duplicate option": func(q *ContentQuestion) { q.Options[2] = " 30 " },
	}
	for name, mutate := range cases {
		q := good()
		q.Options = append([]string(nil), q.Options...)
		mutate(&q)
		if err := q.Validate(topics); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
}
