// Command aptitude-ingest builds content/aptitude/questions/*.jsonl from two public datasets.
//
// It is an offline tool: run it by hand when you want to refresh the content, review the
// diff, and commit the result. The API never reads the raw datasets.
//
//	MathQA   https://math-qa.github.io/   (MathQA.zip: train.json, dev.json, test.json)
//	AQuA-RAT https://github.com/google-deepmind/AQuA   (train.json, one JSON object per line)
//
// A question is kept only when
//  1. its MathQA formula uses trusted operations and evaluates to the marked answer,
//     with exactly one option matching;
//  2. the same problem is found in AQuA-RAT with the same numbers, options and answer key;
//  3. both texts are free of encoding damage and do not refer to a figure;
//  4. AQuA-RAT has a usable written solution that agrees with the key; and
//  5. it fits one topic cleanly (wording and MathQA's category agree).
package main

import (
	"archive/zip"
	"bufio"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"unicode/utf16"

	"hireready/api/internal/aptitude"
	"hireready/api/internal/mathqa"
)

type mqaRow struct {
	Problem          string `json:"Problem"`
	Options          string `json:"options"`
	Correct          string `json:"correct"`
	AnnotatedFormula string `json:"annotated_formula"`
	Category         string `json:"category"`
}

type aquaRow struct {
	Question  string   `json:"question"`
	Options   []string `json:"options"`
	Rationale string   `json:"rationale"`
	Correct   string   `json:"correct"`
}

var figure = regexp.MustCompile(`(?i)\bfigure\b|diagram|\bshown\b|\bgraph\b|\btable\b|\bchart\b`)

func main() {
	zipPath := flag.String("mathqa", "", "path to MathQA.zip")
	aquaPath := flag.String("aqua", "", "path to AQuA-RAT train.json (one JSON object per line)")
	out := flag.String("out", "", "output directory (default: content/aptitude/questions)")
	flag.Parse()
	if *zipPath == "" || *aquaPath == "" {
		log.Fatal("usage: aptitude-ingest -mathqa MathQA.zip -aqua train.json [-out dir]")
	}
	if *out == "" {
		*out = "../../content/aptitude/questions"
		if st, err := os.Stat("content/aptitude"); err == nil && st.IsDir() {
			*out = "content/aptitude/questions"
		}
	}

	rows := readMathQA(*zipPath)
	aqua := readAqua(*aquaPath)
	log.Printf("MathQA rows: %d, distinct AQuA questions: %d", len(rows), len(aqua))

	stat := map[string]int{}
	byTopic := map[string][]aptitude.ContentQuestion{}
	seen := map[string]bool{}
	for _, r := range rows {
		stat["total"]++
		q, reason := build(r, aqua)
		if reason != "" {
			stat[reason]++
			continue
		}
		if seen[q.Key] {
			stat["duplicate"]++
			continue
		}
		seen[q.Key] = true
		byTopic[q.Topic] = append(byTopic[q.Topic], q)
		stat["kept"]++
	}

	if err := os.MkdirAll(*out, 0o755); err != nil {
		log.Fatal(err)
	}
	old, _ := filepath.Glob(filepath.Join(*out, "*.jsonl"))
	for _, f := range old {
		_ = os.Remove(f)
	}
	for topic, qs := range byTopic {
		sort.Slice(qs, func(i, j int) bool { return qs[i].Key < qs[j].Key })
		f, err := os.Create(filepath.Join(*out, topic+".jsonl"))
		if err != nil {
			log.Fatal(err)
		}
		w := bufio.NewWriter(f)
		for _, q := range qs {
			b, _ := json.Marshal(q)
			w.Write(b)
			w.WriteByte('\n')
		}
		w.Flush()
		f.Close()
	}

	keys := make([]string, 0, len(stat))
	for k := range stat {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		fmt.Printf("%-28s %6d\n", k, stat[k])
	}
	fmt.Println("by topic:")
	for topic, qs := range byTopic {
		fmt.Printf("  %-20s %6d\n", topic, len(qs))
	}
}

// build returns a question, or the reason the row was skipped.
func build(r mqaRow, aqua map[string]aquaRow) (aptitude.ContentQuestion, string) {
	none := aptitude.ContentQuestion{}
	opts := mathqa.MathQAOptions(r.Options)
	if len(opts) < 4 || opts[r.Correct] == "" {
		return none, "skip: options"
	}
	got, steps, err := mathqa.Eval(r.AnnotatedFormula)
	if err != nil {
		return none, "skip: formula not trusted"
	}
	vals := map[string]float64{}
	for k, v := range opts {
		if f, ok := mathqa.OptionValue(v); ok {
			vals[k] = f
		}
	}
	want, ok := vals[r.Correct]
	if !ok {
		return none, "skip: answer not a number"
	}
	if !mathqa.Close(got, want) {
		return none, "skip: formula disagrees with key"
	}
	for k, v := range vals {
		if k != r.Correct && mathqa.Close(got, v) {
			return none, "skip: two options match"
		}
	}

	a, ok := aqua[mathqa.Norm(r.Problem)]
	if !ok {
		return none, "skip: no AQuA match"
	}
	if !strings.EqualFold(a.Correct, r.Correct) {
		return none, "skip: keys differ"
	}
	if !mathqa.SameNumbers(a.Question, r.Problem) {
		return none, "skip: numbers differ"
	}
	if figure.MatchString(a.Question) {
		return none, "skip: refers to a figure"
	}
	ao := mathqa.AquaOptions(a.Options)
	for k, v := range vals {
		y, ok := mathqa.OptionValue(ao[k])
		if !ok || !mathqa.Close(v, y) {
			return none, "skip: options differ"
		}
	}

	stem, ok1 := mathqa.CleanText(a.Question)
	if !ok1 {
		return none, "skip: damaged text"
	}
	stem = mathqa.Spacing(stem)
	letters := []string{"a", "b", "c", "d", "e"}
	var options []string
	correctIdx := -1
	for _, l := range letters {
		t, present := ao[l]
		if !present {
			continue
		}
		ct, good := mathqa.CleanText(t)
		if !good || ct == "" {
			return none, "skip: damaged option"
		}
		if l == strings.ToLower(r.Correct) {
			correctIdx = len(options)
		}
		options = append(options, mathqa.Spacing(ct))
	}
	if correctIdx < 0 || len(options) < 4 {
		return none, "skip: options"
	}
	letterPrefix := regexp.MustCompile(`^[a-eA-E]\s*[).]`)
	for _, o := range options {
		if letterPrefix.MatchString(o) {
			return none, "skip: option keeps its letter"
		}
	}
	distinct := map[string]bool{}
	for _, o := range options {
		distinct[strings.ToLower(o)] = true
	}
	if len(distinct) != len(options) {
		return none, "skip: duplicate options"
	}
	expl, ok := mathqa.Explanation(a.Rationale, strings.ToUpper(r.Correct))
	if !ok {
		return none, "skip: no usable solution"
	}
	letterText := map[string]string{}
	for l, t := range ao {
		if ct, good := mathqa.CleanText(t); good {
			letterText[strings.ToUpper(l)] = mathqa.Spacing(ct)
		}
	}
	if expl, ok = mathqa.RewriteOptionRefs(expl, letterText); !ok {
		return none, "skip: solution cites an option letter"
	}
	topic := mathqa.Classify(stem, r.Category)
	if topic == "" {
		return none, "skip: no clean topic"
	}

	h := sha1.Sum([]byte(mathqa.Norm(r.Problem)))
	return aptitude.ContentQuestion{
		Key: "aqm-" + hex.EncodeToString(h[:])[:12], Topic: topic, Difficulty: mathqa.Difficulty(len(steps)),
		Stem: stem, Options: options, CorrectIndex: correctIdx, Explanation: expl,
		Source: "MathQA + AQuA-RAT", SourceID: hex.EncodeToString(h[:])[:12],
		License: "AQuA-RAT: Apache-2.0. MathQA: research dataset, see the Question sources page",
	}, ""
}

func readMathQA(path string) []mqaRow {
	zr, err := zip.OpenReader(path)
	if err != nil {
		log.Fatal(err)
	}
	defer zr.Close()
	var rows []mqaRow
	for _, name := range []string{"train.json", "dev.json", "test.json"} {
		var f *zip.File
		for _, zf := range zr.File {
			if !strings.HasPrefix(zf.Name, "__MACOSX") && filepath.Base(zf.Name) == name {
				f = zf
			}
		}
		if f == nil {
			log.Fatalf("%s is missing from the zip", name)
		}
		rc, err := f.Open()
		if err != nil {
			log.Fatal(err)
		}
		b, _ := io.ReadAll(rc)
		rc.Close()
		b = toUTF8(b)
		var part []mqaRow
		if err := json.Unmarshal(b, &part); err != nil {
			log.Fatalf("%s: %v", name, err)
		}
		rows = append(rows, part...)
	}
	return rows
}

func readAqua(path string) map[string]aquaRow {
	f, err := os.Open(path)
	if err != nil {
		log.Fatal(err)
	}
	defer f.Close()
	out := map[string]aquaRow{}
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 1<<24)
	for sc.Scan() {
		var r aquaRow
		if json.Unmarshal(sc.Bytes(), &r) != nil {
			continue
		}
		k := mathqa.Norm(r.Question)
		if _, dup := out[k]; !dup {
			out[k] = r
		}
	}
	return out
}

// toUTF8 accepts UTF-8 and UTF-16 (the MathQA files ship in UTF-16 with a byte order mark).
func toUTF8(b []byte) []byte {
	switch {
	case len(b) >= 2 && b[0] == 0xFF && b[1] == 0xFE:
		return decode16(b[2:], false)
	case len(b) >= 2 && b[0] == 0xFE && b[1] == 0xFF:
		return decode16(b[2:], true)
	case len(b) >= 3 && b[0] == 0xEF && b[1] == 0xBB && b[2] == 0xBF:
		return b[3:]
	}
	return b
}

func decode16(b []byte, bigEndian bool) []byte {
	u := make([]uint16, 0, len(b)/2)
	for i := 0; i+1 < len(b); i += 2 {
		if bigEndian {
			u = append(u, uint16(b[i])<<8|uint16(b[i+1]))
		} else {
			u = append(u, uint16(b[i+1])<<8|uint16(b[i]))
		}
	}
	return []byte(string(utf16.Decode(u)))
}
