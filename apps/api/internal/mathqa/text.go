package mathqa

import (
	"math"
	"regexp"
	"strconv"
	"strings"
)

var (
	numRe    = regexp.MustCompile(`-?\d+(?:\.\d+)?`)
	fracRe   = regexp.MustCompile(`(-?\d+(?:\.\d+)?)\s*/\s*(\d+(?:\.\d+)?)`)
	thousand = regexp.MustCompile(`(\d)\s*,\s*(\d{3})\b`)
	plainNum = regexp.MustCompile(`\d+(?:\.\d+)?`)
	nonAlnum = regexp.MustCompile(`[^a-z0-9]`)
	aquaOpt  = regexp.MustCompile(`(?s)^\s*([A-E])\s*\)\s*(.*)$`)
)

// MathQAOptions splits MathQA's "a ) 400 , b ) 300 , ..." into a map keyed by the letter.
func MathQAOptions(s string) map[string]string {
	out := map[string]string{}
	// the regexp is anchored on " , x ) " so find each start by scanning
	idx := regexp.MustCompile(`(?:^|, )([a-e]) \) `).FindAllStringSubmatchIndex(s, -1)
	for n, m := range idx {
		start := m[1]
		end := len(s)
		if n+1 < len(idx) {
			end = idx[n+1][0]
			s2 := strings.TrimRight(s[start:end], " ,")
			out[s[m[2]:m[3]]] = strings.TrimSpace(s2)
			continue
		}
		out[s[m[2]:m[3]]] = strings.TrimSpace(s[start:end])
	}
	return out
}

// AquaOptions turns ["A)21", "B)18"] into map["a"]="21".
func AquaOptions(list []string) map[string]string {
	out := map[string]string{}
	for _, o := range list {
		if m := aquaOpt.FindStringSubmatch(o); m != nil {
			out[strings.ToLower(m[1])] = strings.TrimSpace(m[2])
		}
	}
	return out
}

// OptionValue reads the single number an option stands for ("36 km/h" -> 36, "3/4" -> 0.75).
func OptionValue(text string) (float64, bool) {
	t := strings.ReplaceAll(text, ",", "")
	if m := fracRe.FindStringSubmatch(t); m != nil {
		a, _ := strconv.ParseFloat(m[1], 64)
		b, _ := strconv.ParseFloat(m[2], 64)
		if b != 0 {
			return a / b, true
		}
	}
	nums := numRe.FindAllString(t, -1)
	if len(nums) != 1 {
		return 0, false
	}
	f, err := strconv.ParseFloat(nums[0], 64)
	return f, err == nil
}

// Close says two answers match: within 0.011, or within 0.6%.
func Close(a, b float64) bool {
	return math.Abs(a-b) <= math.Max(0.011, 0.006*math.Abs(b))
}

// NumberList returns every number in a text in order, with thousands separators removed.
// Two texts of the same problem must produce the same list.
func NumberList(text string) []float64 {
	t := thousand.ReplaceAllString(text, "$1$2")
	var out []float64
	for _, s := range plainNum.FindAllString(t, -1) {
		f, _ := strconv.ParseFloat(s, 64)
		out = append(out, f)
	}
	return out
}

func SameNumbers(a, b string) bool {
	x, y := NumberList(a), NumberList(b)
	if len(x) != len(y) {
		return false
	}
	for i := range x {
		if x[i] != y[i] {
			return false
		}
	}
	return true
}

// Norm is a key for matching the same question across datasets: lowercase letters and digits only.
func Norm(s string) string {
	return nonAlnum.ReplaceAllString(strings.ToLower(s), "")
}
