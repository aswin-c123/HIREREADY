package mathqa

import (
	"regexp"
	"strings"
)

var mojibake = strings.NewReplacer(
	"â€™", "’", "â€˜", "‘", "â€œ", "“", "â€\u009d", "”", "â€“", "–", "â€”", "—", "â€¦", "…",
	"Â ", " ", "Â°", "°", "Â£", "£", "Â", "",
)

// CleanText repairs common encoding damage and strips invisible characters.
// ok is false when damage remains, so the question should be skipped.
func CleanText(s string) (string, bool) {
	s = mojibake.Replace(s)
	s = strings.NewReplacer(string(rune(0x200b)), "", string(rune(0xa0)), " ", string(rune(0xfeff)), "").Replace(s)
	s = strings.Join(strings.Fields(s), " ")
	if strings.ContainsRune(s, rune(0xfffd)) || strings.Contains(s, "â€") || strings.Contains(s, "Ã") {
		return s, false
	}
	return s, true
}

var (
	answerLine  = regexp.MustCompile(`(?i)(?:^|\n)\s*(?:the\s+)?(?:correct\s+)?answer\s*(?:is|:|-)?\s*(?:option\s*)?\(?([A-E])\)?\b[^\n]*$`)
	leadingExpl = regexp.MustCompile(`(?i)^\s*(?:explanation|solution|sol|ans)\s*[:.\-]*\s*`)
	letterOnly  = regexp.MustCompile(`(?m)^\s*[A-E]\s*$`)
)

// Explanation turns an AQuA-RAT rationale into the text shown after answering.
// ok is false when the rationale is missing, too thin to teach anything, or names a
// different answer letter than the key.
func Explanation(rationale, keyLetter string) (string, bool) {
	r := strings.ReplaceAll(rationale, "\r", "")
	if m := answerLine.FindStringSubmatchIndex(r); m != nil {
		if !strings.EqualFold(r[m[2]:m[3]], keyLetter) {
			return "", false // the explanation was written for a different answer
		}
		r = r[:m[0]]
	}
	r = leadingExpl.ReplaceAllString(r, "")
	r = letterOnly.ReplaceAllString(r, "")
	lines := []string{}
	for _, l := range strings.Split(r, "\n") {
		if l = strings.TrimSpace(l); l != "" {
			lines = append(lines, l)
		}
	}
	r = strings.Join(lines, "\n")
	r, clean := CleanText2(r)
	if !clean || len([]rune(r)) < 20 {
		return "", false
	}
	return r, true
}

// CleanText2 is CleanText that keeps line breaks.
func CleanText2(s string) (string, bool) {
	parts := strings.Split(s, "\n")
	ok := true
	for i, p := range parts {
		var good bool
		parts[i], good = CleanText(p)
		ok = ok && good
	}
	return strings.Join(parts, "\n"), ok
}

var glued = regexp.MustCompile(`(\d)([A-Za-z]{2,})`)

// Spacing puts a space between a number and the unit word glued to it ("10days" -> "10 days"),
// leaving ordinals (2nd, 5th) alone.
func Spacing(s string) string {
	return glued.ReplaceAllStringFunc(s, func(m string) string {
		sub := glued.FindStringSubmatch(m)
		switch strings.ToLower(sub[2]) {
		case "st", "nd", "rd", "th":
			return m
		}
		return sub[1] + " " + sub[2]
	})
}

var optionRef = regexp.MustCompile(`(?i)\b(answer|option|ans)\b(\s*(?:is|:|-|=)?\s*)(\()?([A-E])(\)|=|\.\s*[\d$-]|\b)`)

// RewriteOptionRefs replaces "option B" and "the answer is B" in a written solution with the
// option's own text. Options are shuffled for students, so a letter from the dataset's order
// would point at the wrong choice. ok is false if a letter reference could not be resolved.
func RewriteOptionRefs(expl string, texts map[string]string) (string, bool) {
	ok := true
	out := optionRef.ReplaceAllStringFunc(expl, func(m string) string {
		sub := optionRef.FindStringSubmatch(m)
		t, found := texts[strings.ToUpper(sub[4])]
		// "answer is c) 48" or "answer is E=1600" restate the value after the letter; rewriting
		// would duplicate it, so the question is rejected instead.
		if !found || (sub[3] == "" && sub[5] != "") {
			ok = false
			return m
		}
		if strings.EqualFold(sub[1], "option") {
			return t
		}
		return "answer is " + t
	})
	return out, ok
}
