// Command seed-aptitude imports Aptitude content into Postgres.
//
//	content/aptitude/taxonomy.yaml        subjects and topics
//	content/aptitude/exams.yaml           ready-made exam templates
//	content/aptitude/questions/*.jsonl    one question per line
//
// Nothing is written unless every line validates, and the write is one transaction.
// Questions missing from the files are retired, not deleted, so past exams keep working.
package main

import (
	"bufio"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sort"

	"github.com/google/uuid"
	"gopkg.in/yaml.v3"

	"hireready/api/internal/aptitude"
	"hireready/api/internal/config"
	"hireready/api/internal/db"
	"hireready/api/internal/db/gen"
)

type taxonomy struct {
	Subjects []struct {
		Slug   string `yaml:"slug"`
		Name   string `yaml:"name"`
		Live   bool   `yaml:"live"`
		Topics []struct {
			Slug string `yaml:"slug"`
			Name string `yaml:"name"`
		} `yaml:"topics"`
	} `yaml:"subjects"`
}

type examsFile struct {
	Templates []struct {
		Slug    string   `yaml:"slug"`
		Name    string   `yaml:"name"`
		Desc    string   `yaml:"description"`
		Topics  []string `yaml:"topics"`
		Count   int32    `yaml:"count"`
		Minutes int32    `yaml:"minutes"`
	} `yaml:"templates"`
	Marks struct {
		Correct float64 `yaml:"correct"`
		Wrong   float64 `yaml:"wrong"`
	} `yaml:"marks"`
}

func main() {
	dir := flag.String("dir", "", "content directory (default: content/aptitude at the repo root)")
	dry := flag.Bool("dry", false, "validate only, write nothing")
	flag.Parse()
	if *dir == "" {
		*dir = findContent()
	}

	var tax taxonomy
	mustYAML(filepath.Join(*dir, "taxonomy.yaml"), &tax)
	var ex examsFile
	mustYAML(filepath.Join(*dir, "exams.yaml"), &ex)
	topics := map[string]bool{}
	for _, s := range tax.Subjects {
		for _, t := range s.Topics {
			topics[t.Slug] = true
		}
	}
	for _, t := range ex.Templates {
		for _, s := range t.Topics {
			if !topics[s] {
				log.Fatalf("exam %s: unknown topic %q", t.Slug, s)
			}
		}
	}

	files, _ := filepath.Glob(filepath.Join(*dir, "questions", "*.jsonl"))
	sort.Strings(files)
	var qs []aptitude.ContentQuestion
	keys := map[string]string{}
	bad := 0
	for _, f := range files {
		fh, err := os.Open(f)
		if err != nil {
			log.Fatal(err)
		}
		sc := bufio.NewScanner(fh)
		sc.Buffer(make([]byte, 1<<20), 1<<20)
		for n := 1; sc.Scan(); n++ {
			if len(sc.Bytes()) == 0 {
				continue
			}
			var q aptitude.ContentQuestion
			if err := json.Unmarshal(sc.Bytes(), &q); err != nil {
				log.Printf("%s:%d: %v", filepath.Base(f), n, err)
				bad++
				continue
			}
			if err := q.Validate(topics); err != nil {
				log.Printf("%s:%d (%s): %v", filepath.Base(f), n, q.Key, err)
				bad++
				continue
			}
			if prev, dup := keys[q.Key]; dup {
				log.Printf("%s:%d: key %s already used in %s", filepath.Base(f), n, q.Key, prev)
				bad++
				continue
			}
			keys[q.Key] = filepath.Base(f)
			qs = append(qs, q)
		}
		fh.Close()
	}
	if bad > 0 {
		log.Fatalf("%d invalid lines, nothing written", bad)
	}
	log.Printf("%d questions valid in %d files", len(qs), len(files))
	if *dry {
		return
	}

	cfg, err := config.Load()
	if err != nil {
		log.Fatal(err)
	}
	ctx := context.Background()
	pool, err := db.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Fatal(err)
	}
	defer pool.Close()
	if err := db.Migrate(ctx, pool); err != nil {
		log.Fatal(err)
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		log.Fatal(err)
	}
	defer tx.Rollback(ctx)
	q := gen.New(tx)

	ids := map[string]string{}
	for si, s := range tax.Subjects {
		sid, err := q.AptUpsertSubject(ctx, gen.AptUpsertSubjectParams{Slug: s.Slug, Name: s.Name, OrderIndex: int32(si + 1), IsLive: s.Live})
		if err != nil {
			log.Fatal(err)
		}
		for ti, t := range s.Topics {
			tid, err := q.AptUpsertTopic(ctx, gen.AptUpsertTopicParams{SubjectID: sid, Slug: t.Slug, Name: t.Name, OrderIndex: int32(ti + 1)})
			if err != nil {
				log.Fatal(err)
			}
			ids[t.Slug] = tid.String()
		}
	}
	for _, cq := range qs {
		raw, _ := json.Marshal(cq.Options)
		if err := q.AptUpsertQuestion(ctx, upsertParams(cq, ids[cq.Topic], raw)); err != nil {
			log.Fatalf("%s: %v", cq.Key, err)
		}
	}
	allKeys := make([]string, 0, len(keys))
	for k := range keys {
		allKeys = append(allKeys, k)
	}
	retired, err := q.AptRetireMissingQuestions(ctx, allKeys)
	if err != nil {
		log.Fatal(err)
	}
	slugs := []string{}
	for i, t := range ex.Templates {
		slugs = append(slugs, t.Slug)
		if err := q.AptUpsertExamTemplate(ctx, gen.AptUpsertExamTemplateParams{
			Slug: t.Slug, Name: t.Name, Description: t.Desc, TopicSlugs: nonNil(t.Topics), QuestionCount: t.Count,
			DurationSeconds: t.Minutes * 60, MarksCorrect: ex.Marks.Correct, MarksWrong: ex.Marks.Wrong, OrderIndex: int32(i + 1),
		}); err != nil {
			log.Fatal(err)
		}
	}
	if err := q.AptDeactivateOtherTemplates(ctx, slugs); err != nil {
		log.Fatal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		log.Fatal(err)
	}
	fmt.Printf("imported %d questions, retired %d, %d exam templates\n", len(qs), retired, len(ex.Templates))
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

func mustYAML(path string, out any) {
	b, err := os.ReadFile(path)
	if err != nil {
		log.Fatal(err)
	}
	if err := yaml.Unmarshal(b, out); err != nil {
		log.Fatalf("%s: %v", path, err)
	}
}

func findContent() string {
	for _, c := range []string{"content/aptitude", "../content/aptitude", "../../content/aptitude", "../../../content/aptitude"} {
		if st, err := os.Stat(c); err == nil && st.IsDir() {
			return c
		}
	}
	log.Fatal("content/aptitude not found: pass -dir")
	return ""
}

func upsertParams(cq aptitude.ContentQuestion, topicID string, options json.RawMessage) gen.AptUpsertQuestionParams {
	return gen.AptUpsertQuestionParams{
		Key: cq.Key, TopicID: uuid.MustParse(topicID), Difficulty: cq.Difficulty, Stem: cq.Stem, Options: options,
		CorrectIndex: int32(cq.CorrectIndex), Explanation: cq.Explanation, Source: cq.Source, SourceID: cq.SourceID, License: cq.License,
	}
}
