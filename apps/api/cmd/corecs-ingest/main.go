// Command corecs-ingest builds content/corecs/questions/*.jsonl from the CS-Bench dataset
// (https://huggingface.co/datasets/CS-Bench/CS-Bench, CC BY-NC 4.0, non-commercial use only).
//
//	go run ./cmd/corecs-ingest -in <dir with en_test.jsonl and en_valid.jsonl> -out ../../content/corecs/questions
//
// Only English multiple-choice questions from Operating System, Computer Network and Computer
// Organization are kept. Unlike Aptitude, an answer cannot be checked by a formula, so the gates here
// are about what would confuse a student once options are shuffled: letter references, damaged text,
// repeated questions. Anything dropped is counted by reason.
package main

import (
	"bufio"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"unicode"

	"hireready/api/internal/aptitude"
)

type row struct {
	ID          int    `json:"ID"`
	Domain      string `json:"Domain"`
	SubDomain   string `json:"SubDomain"`
	Format      string `json:"Format"`
	Question    string `json:"Question"`
	A           string `json:"A"`
	B           string `json:"B"`
	C           string `json:"C"`
	D           string `json:"D"`
	Answer      any    `json:"Answer"` // a letter for multiple choice, a bool for true/false rows
	Explanation any    `json:"Explanation"`
}

// topics maps "Domain | SubDomain" to a globally unique topic slug.
var topics = map[string]string{
	"Operating System | Overview":                               "os-overview",
	"Operating System | Processes and Threads":                  "os-processes-threads",
	"Operating System | Memory Management":                      "os-memory",
	"Operating System | File Management":                        "os-files",
	"Operating System | Input/Output Management":                "os-io",
	"Computer Network | Overview and Architecture":              "cn-overview",
	"Computer Network | Physical Layer":                         "cn-physical",
	"Computer Network | Data Link Layer":                        "cn-data-link",
	"Computer Network | Network Layer":                          "cn-network",
	"Computer Network | Transport Layer":                        "cn-transport",
	"Computer Network | Application Layer":                      "cn-application",
	"Computer Organization | Overview":                          "co-overview",
	"Computer Organization | Data Representation and Operation": "co-data-representation",
	"Computer Organization | Storage System":                    "co-storage",
	"Computer Organization | Instruction System":                "co-instruction",
	"Computer Organization | Central Processing Unit":           "co-cpu",
	"Computer Organization | Bus":                               "co-bus",
	"Computer Organization | Input/Output System":               "co-io",
}

var (
	// options like "A and B", "(C)", "B, D" only make sense in the dataset's letter order
	letterOnly = regexp.MustCompile(`(?i)^\(?[A-E]\)?(\s*(,|and|&|or|/)\s*\(?[A-E]\)?)*\.?$`)
	// "option B", "choices A", "(A)" inside a stem or option
	letterRef = regexp.MustCompile(`(?i)\b(options?|choices?)\s*\(?[A-E]\b`)
	stemRef   = regexp.MustCompile(`\(\s*[A-E]\s*\)`)
	// "A. text" or "B) text": the option still carries its letter
	letterPrefix = regexp.MustCompile(`^\(?[A-E]\s*[).:]\s`)
	// explanations that talk about the dataset's option letters would point at the wrong option after shuffling
	explLetter = regexp.MustCompile(`(?i)\b(options?|choices?)\s*\(?[A-E]\b|\b(answer|ans)\b[^.\n]{0,12}\b[A-E]\b|\b[A-E]\s*(,|and)\s*[A-E]\b[^.\n]{0,20}\b(correct|incorrect|wrong|right)\b`)
	spaces     = regexp.MustCompile(`[ \t]{2,}`)
)

func clean(s string) (string, bool) {
	s = strings.ReplaceAll(s, "\r", "")
	s = strings.NewReplacer("、", ", ", "，", ", ", "。", ". ", "：", ": ", "（", "(", "）", ")", string(rune(0xa0)), " ", string(rune(0x200b)), "", string(rune(0xfeff)), "").Replace(s)
	for _, r := range s {
		if r == unicode.ReplacementChar || unicode.Is(unicode.Han, r) {
			return "", false
		}
	}
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		lines[i] = strings.TrimSpace(spaces.ReplaceAllString(l, " "))
	}
	return strings.TrimSpace(strings.Join(lines, "\n")), true
}

func main() {
	in := flag.String("in", "", "directory holding en_test.jsonl and en_valid.jsonl")
	out := flag.String("out", "", "output directory for <topic>.jsonl files")
	flag.Parse()
	if *in == "" || *out == "" {
		log.Fatal("usage: corecs-ingest -in <dir> -out <dir>")
	}
	skips := map[string]int{}
	seen := map[string]bool{}
	byTopic := map[string][]aptitude.ContentQuestion{}
	total := 0
	for _, name := range []string{"en_test.jsonl", "en_valid.jsonl"} {
		fh, err := os.Open(filepath.Join(*in, name))
		if err != nil {
			log.Fatal(err)
		}
		sc := bufio.NewScanner(fh)
		sc.Buffer(make([]byte, 1<<20), 1<<20)
		for sc.Scan() {
			if len(strings.TrimSpace(sc.Text())) == 0 {
				continue
			}
			var r row
			if err := json.Unmarshal(sc.Bytes(), &r); err != nil {
				log.Fatalf("%s: %v", name, err)
			}
			total++
			slug, ok := topics[r.Domain+" | "+r.SubDomain]
			if r.Format != "Multiple-choice" || !ok {
				skips["not a multiple-choice question in a covered topic"]++
				continue
			}
			q, reason := build(r, slug)
			if reason != "" {
				skips[reason]++
				continue
			}
			// the same question with the same options, under another ID
			fp := strings.ToLower(q.Stem) + "|" + sortedJoin(q.Options)
			if seen[fp] {
				skips["duplicate question"]++
				continue
			}
			seen[fp] = true
			byTopic[slug] = append(byTopic[slug], q)
		}
		fh.Close()
	}
	if err := os.MkdirAll(*out, 0o755); err != nil {
		log.Fatal(err)
	}
	slugs := make([]string, 0, len(byTopic))
	for s := range byTopic {
		slugs = append(slugs, s)
	}
	sort.Strings(slugs)
	kept, withExpl := 0, 0
	for _, s := range slugs {
		qs := byTopic[s]
		sort.Slice(qs, func(i, j int) bool { return qs[i].Key < qs[j].Key })
		f, err := os.Create(filepath.Join(*out, s+".jsonl"))
		if err != nil {
			log.Fatal(err)
		}
		w := bufio.NewWriter(f)
		for _, q := range qs {
			b, _ := json.Marshal(q)
			w.Write(b)
			w.WriteByte('\n')
			kept++
			if q.Explanation != "" {
				withExpl++
			}
		}
		w.Flush()
		f.Close()
		fmt.Printf("%-24s %d\n", s, len(qs))
	}
	fmt.Printf("read %d, kept %d (%d with an explanation)\n", total, kept, withExpl)
	reasons := make([]string, 0, len(skips))
	for k := range skips {
		reasons = append(reasons, k)
	}
	sort.Strings(reasons)
	for _, k := range reasons {
		fmt.Printf("skip: %-55s %d\n", k, skips[k])
	}
}

func sortedJoin(opts []string) string {
	c := append([]string(nil), opts...)
	for i := range c {
		c[i] = strings.ToLower(c[i])
	}
	sort.Strings(c)
	return strings.Join(c, "\x1f")
}

// build turns one dataset row into a content question, or returns why it was dropped.
func build(r row, slug string) (aptitude.ContentQuestion, string) {
	stem, ok := clean(r.Question)
	if !ok {
		return aptitude.ContentQuestion{}, "damaged or non-English text"
	}
	if stemRef.MatchString(stem) || letterRef.MatchString(stem) {
		return aptitude.ContentQuestion{}, "stem refers to option letters"
	}
	var options []string
	for _, o := range []string{r.A, r.B, r.C, r.D} {
		c, ok := clean(o)
		if !ok || c == "" {
			return aptitude.ContentQuestion{}, "damaged or empty option"
		}
		if letterOnly.MatchString(c) || letterRef.MatchString(c) || letterPrefix.MatchString(c) {
			return aptitude.ContentQuestion{}, "option refers to option letters"
		}
		options = append(options, c)
	}
	letter, _ := r.Answer.(string)
	letter = strings.TrimSpace(letter)
	idx := strings.Index("ABCD", letter)
	if len(letter) != 1 || idx < 0 {
		return aptitude.ContentQuestion{}, "answer is not A to D"
	}
	seen := map[string]bool{}
	for _, o := range options {
		k := strings.ToLower(o)
		if seen[k] {
			return aptitude.ContentQuestion{}, "duplicate options"
		}
		seen[k] = true
	}
	expl := ""
	explText, _ := r.Explanation.(string)
	if e, ok := clean(explText); ok && e != "" && !explLetter.MatchString(e) && len([]rune(e)) >= 20 {
		expl = e
	}
	return aptitude.ContentQuestion{
		Key:          fmt.Sprintf("csb-%04d", r.ID),
		Topic:        slug,
		Difficulty:   "medium", // CS-Bench has no difficulty; the Core CS screens do not show one
		Stem:         stem,
		Options:      options,
		CorrectIndex: idx,
		Explanation:  expl,
		Source:       "CS-Bench",
		SourceID:     fmt.Sprint(r.ID),
		License:      "CC-BY-NC-4.0",
	}, ""
}
