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
