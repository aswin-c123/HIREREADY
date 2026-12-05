// Command seed imports DSA content from YAML into Postgres.
//
// Layout:
//
//	content/dsa/topics.yaml           topics, graph positions and prerequisite edges
//	content/dsa/problems/**/*.yaml    one problem per file
//
// Every expected output is computed by running the problem's reference
// solution in the sandbox, never written by hand. Examples may carry an
// "expected" value; when they do, the reference must agree with it, which
// catches a wrong reference before any student sees it. Nothing is written
// unless every problem validates, and the write is one transaction.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"gopkg.in/yaml.v3"

	"hireready/api/internal/config"
	"hireready/api/internal/db"
	"hireready/api/internal/db/gen"
	"hireready/api/internal/dsa"
	"hireready/api/internal/runnerclient"
)

type topicsFile struct {
	Topics []struct {
		Slug string `yaml:"slug"`
		Name string `yaml:"name"`
		X    int32  `yaml:"x"`
		Y    int32  `yaml:"y"`
	} `yaml:"topics"`
	Edges [][2]string `yaml:"edges"`
}

type param struct {
	Name string `yaml:"name" json:"name"`
	Type string `yaml:"type" json:"type"`
}

type fnSpec struct {
	Name    string  `yaml:"name" json:"name"`
	Params  []param `yaml:"params" json:"params"`
	Returns string  `yaml:"returns" json:"returns"`
}

type method struct {
	Name    string  `yaml:"name"`
	Params  []param `yaml:"params"`
	Returns string  `yaml:"returns"`
}

type example struct {
	Input       map[string]any `yaml:"input"`
	Expected    any            `yaml:"expected"`
	Explanation string         `yaml:"explanation"`
	Group       string         `yaml:"group"`
}

type generator struct {
	Code   string  `yaml:"code"`
	Seeds  []int64 `yaml:"seeds"`
	Group  string  `yaml:"group"`
	Stress bool    `yaml:"stress"`
}

type problem struct {
	Slug        string   `yaml:"slug"`
	Title       string   `yaml:"title"`
	Topic       string   `yaml:"topic"`
	Difficulty  string   `yaml:"difficulty"`
	Order       int32    `yaml:"order"`
	TimeLimitMs int32    `yaml:"time_limit_ms"`
	Comparator  string   `yaml:"comparator"`
	Arena       bool     `yaml:"arena"`
	Tags        []string `yaml:"tags"`
	Kind        string   `yaml:"kind"` // "" or "function", or "design"
	Function    fnSpec   `yaml:"function"`
	Class       string   `yaml:"class"`
	Methods     []method `yaml:"methods"`
	Description string   `yaml:"description"`
	Constraints string   `yaml:"constraints"`
	Hints       []string `yaml:"hints"`
	Starter     string   `yaml:"starter"`
	Reference   string   `yaml:"reference"`
	// Alternatives are other correct solutions (a different approach, or one
	// that picks a different valid answer). Each must pass every test.
	Alternatives []string    `yaml:"alternatives"`
	Examples     []example   `yaml:"examples"`
	Tests        []example   `yaml:"tests"`
	Generators   []generator `yaml:"generators"`

	file string
}

type builtCase struct {
	input, expected json.RawMessage
	hidden, stress  bool
	group, explain  string
}

var (
	slugRe  = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
	identRe = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
	typeRe  = regexp.MustCompile(`^(int|float|str|bool|ListNode|TreeNode|list\[(int|float|str|bool|ListNode|TreeNode|list\[(int|float|str|bool)\])\])$`)
)

func main() {
	dir := flag.String("dir", "", "content directory (default: content/dsa at the repo root)")
	dry := flag.Bool("dry", false, "validate and compute expected outputs, write nothing")
	only := flag.String("only", "", "import only this problem slug (topics are always imported)")
	topic := flag.String("topic", "", "import only the problems of this topic slug")
	flag.Parse()

	cfg, err := config.Load()
	if err != nil {
		log.Fatal(err)
	}
	if *dir == "" {
		*dir = findContent()
	}
	ctx := context.Background()

	var tf topicsFile
	if err := readYAML(filepath.Join(*dir, "topics.yaml"), &tf); err != nil {
		log.Fatal(err)
	}
	topicSet := map[string]bool{}
	for _, t := range tf.Topics {
		if !slugRe.MatchString(t.Slug) || t.Name == "" {
			log.Fatalf("topics.yaml: bad topic %q", t.Slug)
		}
		topicSet[t.Slug] = true
	}
	for _, e := range tf.Edges {
		if !topicSet[e[0]] || !topicSet[e[1]] {
			log.Fatalf("topics.yaml: edge %v names an unknown topic", e)
		}
	}

	probs, err := loadProblems(filepath.Join(*dir, "problems"))
	if err != nil {
		log.Fatal(err)
	}
	if *only != "" || *topic != "" {
		var keep []*problem
		for _, p := range probs {
			if (*only == "" || p.Slug == *only) && (*topic == "" || p.Topic == *topic) {
				keep = append(keep, p)
			}
		}
		if len(keep) == 0 {
			log.Fatalf("no problem matches -only %q -topic %q", *only, *topic)
		}
		probs = keep
	}

	var errs []string
	seen := map[string]string{}
	for _, p := range probs {
		if prev, dup := seen[p.Slug]; dup {
			errs = append(errs, fmt.Sprintf("%s: slug %q already used by %s", p.file, p.Slug, prev))
		}
		seen[p.Slug] = p.file
		for _, e := range validate(p, topicSet) {
			errs = append(errs, p.file+": "+e)
		}
	}
	if len(errs) > 0 {
		for _, e := range errs {
			log.Println(e)
		}
		log.Fatalf("%d validation errors, nothing imported", len(errs))
	}

	rc := runnerclient.New(cfg.RunnerURL)
	built := map[string][]builtCase{}
	for _, p := range probs {
		t0 := time.Now()
		cases, err := build(ctx, rc, p)
		if err != nil {
			log.Fatalf("%s: %v", p.file, err)
		}
		built[p.Slug] = cases
		vis := 0
		for _, c := range cases {
			if !c.hidden {
				vis++
			}
		}
		log.Printf("ok  %-34s %3d tests (%d visible) in %s", p.Slug, len(cases), vis, time.Since(t0).Round(time.Millisecond))
	}
	if *dry {
		log.Printf("dry run: %d problems valid, nothing written", len(probs))
		return
	}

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

	topicIDs := map[string]uuid.UUID{}
	for i, t := range tf.Topics {
		id, err := q.UpsertTopic(ctx, gen.UpsertTopicParams{Slug: t.Slug, Name: t.Name, OrderIndex: int32(i), PosX: t.X, PosY: t.Y})
		if err != nil {
			log.Fatalf("topic %s: %v", t.Slug, err)
		}
		topicIDs[t.Slug] = id
	}
	if err := q.DeleteTopicEdges(ctx); err != nil {
		log.Fatal(err)
	}
	for _, e := range tf.Edges {
		if err := q.InsertTopicEdge(ctx, gen.InsertTopicEdgeParams{FromTopicID: topicIDs[e[0]], ToTopicID: topicIDs[e[1]]}); err != nil {
			log.Fatalf("edge %v: %v", e, err)
		}
	}

	for _, p := range probs {
		spec, _ := json.Marshal(p.spec())
		starter, _ := json.Marshal(map[string]string{"python": p.Starter})
		pid, err := q.UpsertProblem(ctx, gen.UpsertProblemParams{
			Slug: p.Slug, Title: p.Title, DsaTopicID: topicIDs[p.Topic], Difficulty: p.Difficulty,
			OrderIndex: p.Order, DescriptionMd: strings.TrimSpace(p.Description), ConstraintsMd: strings.TrimSpace(p.Constraints),
			Hints: nonNil(p.Hints), Tags: nonNil(p.Tags), FunctionSpec: spec, Comparator: p.Comparator,
			StarterCode: starter, ReferenceSolution: p.Reference, TimeLimitMs: p.TimeLimitMs, IsArenaEligible: p.Arena,
		})
		if err != nil {
			log.Fatalf("problem %s: %v", p.Slug, err)
		}
		if err := q.DeleteTestCases(ctx, pid); err != nil {
			log.Fatal(err)
		}
		for i, c := range built[p.Slug] {
			if err := q.InsertTestCase(ctx, gen.InsertTestCaseParams{
				ProblemID: pid, Input: c.input, Expected: c.expected, IsHidden: c.hidden, IsStress: c.stress,
				GroupName: c.group, Explanation: c.explain, OrderIndex: int32(i),
			}); err != nil {
				log.Fatalf("problem %s test %d: %v", p.Slug, i, err)
			}
		}
	}
	if err := tx.Commit(ctx); err != nil {
		log.Fatal(err)
	}
	log.Printf("imported %d topics, %d edges, %d problems", len(tf.Topics), len(tf.Edges), len(probs))
}

func validate(p *problem, topics map[string]bool) []string {
	var e []string
	add := func(f string, a ...any) { e = append(e, fmt.Sprintf(f, a...)) }
	if !slugRe.MatchString(p.Slug) {
		add("slug %q is not kebab-case", p.Slug)
	}
	if strings.TrimSpace(p.Title) == "" {
		add("title is empty")
	}
	if !topics[p.Topic] {
		add("unknown topic %q", p.Topic)
	}
	switch p.Difficulty {
	case "easy", "medium", "hard":
	default:
		add("difficulty must be easy, medium or hard")
	}
	if p.Comparator == "" {
		p.Comparator = "exact"
	}
	switch p.Comparator {
	case "exact", "unordered", "unordered_deep", "float":
	default:
		add("unknown comparator %q", p.Comparator)
	}
	if p.TimeLimitMs == 0 {
		p.TimeLimitMs = 1000
	}
	if p.TimeLimitMs < 100 || p.TimeLimitMs > 5000 {
		add("time_limit_ms must be 100 to 5000")
	}
	switch p.Kind {
	case "", "function":
		p.Kind = ""
		if !identRe.MatchString(p.Function.Name) {
			add("function.name %q is not an identifier", p.Function.Name)
		}
		if len(p.Function.Params) == 0 {
			add("function.params is empty")
		}
		checkParams(p.Function.Params, add)
		if !typeRe.MatchString(p.Function.Returns) {
			add("unsupported return type %q", p.Function.Returns)
		}
		if p.Class != "" || len(p.Methods) > 0 {
			add("class and methods are only for kind: design")
		}
	case "design":
		if !identRe.MatchString(p.Class) {
			add("class %q is not an identifier", p.Class)
		}
		if len(p.Methods) < 2 {
			add("a design problem needs at least one public method besides __init__")
		}
		seenM := map[string]bool{}
		for _, m := range p.Methods {
			if !identRe.MatchString(m.Name) || (strings.HasPrefix(m.Name, "_") && m.Name != "__init__") {
				add("method name %q must be public or __init__", m.Name)
			}
			if seenM[m.Name] {
				add("method %q is listed twice", m.Name)
			}
			seenM[m.Name] = true
			checkParams(m.Params, add)
			if m.Name != "__init__" && m.Returns != "None" && !typeRe.MatchString(m.Returns) {
				add("method %s has unsupported return type %q", m.Name, m.Returns)
			}
		}
		if p.Function.Name != "" {
			add("function is not used by kind: design")
		}
		if p.Comparator != "exact" && p.Comparator != "float" {
			add("a design problem compares return values in call order: use exact or float")
		}
	default:
		add("kind must be function or design")
	}
	if strings.TrimSpace(p.Description) == "" {
		add("description is empty")
	}
	if len(p.Hints) < 1 || len(p.Hints) > 3 {
		add("give 1 to 3 hints")
	}
	wantClass, wantDef := "class Solution", "def "+p.Function.Name+"("
	if p.design() {
		wantClass, wantDef = "class "+p.Class, ""
		for _, m := range p.Methods {
			if m.Name != "__init__" {
				wantDef = "def " + m.Name + "("
				break
			}
		}
	}
	for what, code := range map[string]string{"starter": p.Starter, "reference": p.Reference} {
		if !strings.Contains(code, wantClass) || !strings.Contains(code, wantDef) {
			add("%s must define %s with %s...)", what, wantClass, wantDef)
		}
	}
	if len(p.Examples) < 2 {
		add("give at least 2 examples (they are the visible tests)")
	}
	for i, ex := range append(append([]example{}, p.Examples...), p.Tests...) {
		if msg := p.checkInput(ex.Input); msg != "" {
			add("case %d: %s", i, msg)
		}
	}
	hidden := len(p.Tests)
	for _, g := range p.Generators {
		if !strings.Contains(g.Code, "def gen(") {
			add("generator must define gen(rng)")
		}
		if len(g.Seeds) == 0 {
			add("generator needs at least one seed")
		}
		hidden += len(g.Seeds) // each seed yields one or more cases
	}
	if hidden < 5 {
		add("needs at least 5 hidden cases from tests and generators (has at most %d)", hidden)
	}
	return e
}

func (p *problem) design() bool { return p.Kind == "design" }

// spec is what is stored in problems.function_spec and sent to the sandbox.
func (p *problem) spec() dsa.Spec {
	if p.design() {
		ms := make([]dsa.Method, 0, len(p.Methods))
		for _, m := range p.Methods {
			ms = append(ms, dsa.Method{Name: m.Name, Params: toParams(m.Params), Returns: m.Returns})
		}
		return dsa.Spec{Kind: "design", Class: p.Class, Methods: ms}
	}
	return dsa.Spec{Name: p.Function.Name, Params: toParams(p.Function.Params), Returns: p.Function.Returns}
}

func toParams(ps []param) []dsa.Param {
	out := make([]dsa.Param, 0, len(ps))
	for _, x := range ps {
		out = append(out, dsa.Param{Name: x.Name, Type: x.Type})
	}
	return out
}

// checkInput reports why one test input does not fit the problem, or "".
func (p *problem) checkInput(in map[string]any) string {
	if p.design() {
		raw, _ := json.Marshal(in)
		if !dsa.ValidDesignInput(raw, p.spec()) {
			return `must be {"ops": ["` + p.Class + `", ...], "args": [[...], ...]} with known public methods and matching argument counts`
		}
		return ""
	}
	names := map[string]bool{}
	for _, pr := range p.Function.Params {
		names[pr.Name] = true
		if _, ok := in[pr.Name]; !ok {
			return fmt.Sprintf("missing input %q", pr.Name)
		}
	}
	for k := range in {
		if !names[k] {
			return fmt.Sprintf("input key %q is not a parameter", k)
		}
	}
	return ""
}

// build expands generators, then runs the reference on every input.
func build(ctx context.Context, rc *runnerclient.Client, p *problem) ([]builtCase, error) {
	var cases []builtCase
	var inputs []json.RawMessage
	addCase := func(in map[string]any, hidden, stress bool, group, explain string) error {
		raw, err := json.Marshal(in)
		if err != nil {
			return err
		}
		if group == "" {
			group = "basic"
		}
		cases = append(cases, builtCase{input: raw, hidden: hidden, stress: stress, group: group, explain: strings.TrimSpace(explain)})
		inputs = append(inputs, raw)
		return nil
	}
	for _, ex := range p.Examples {
		if err := addCase(ex.Input, false, false, "example", ex.Explanation); err != nil {
			return nil, err
		}
	}
	for _, t := range p.Tests {
		g := t.Group
		if g == "" {
			g = "edge"
		}
		if err := addCase(t.Input, true, false, g, ""); err != nil {
			return nil, err
		}
	}
	for gi, g := range p.Generators {
		for _, seed := range g.Seeds {
			res, err := rc.Execute(ctx, runnerclient.Request{Mode: "generate", Code: g.Code, Seed: seed})
			if err != nil {
				return nil, err
			}
			if res.Status != "ok" {
				return nil, fmt.Errorf("generator %d seed %d: %s %s", gi, seed, res.Status, res.Error)
			}
			if len(res.Inputs) == 0 {
				return nil, fmt.Errorf("generator %d seed %d returned no inputs", gi, seed)
			}
			for _, raw := range res.Inputs {
				var in map[string]any
				if err := json.Unmarshal(raw, &in); err != nil {
					return nil, fmt.Errorf("generator %d seed %d: each input must be a JSON object", gi, seed)
				}
				if msg := p.checkInput(in); msg != "" {
					return nil, fmt.Errorf("generator %d seed %d: input %s", gi, seed, msg)
				}
				group := g.Group
				if group == "" {
					group = "random"
				}
				if err := addCase(in, true, g.Stress, group, ""); err != nil {
					return nil, err
				}
			}
		}
	}

	spec, _ := json.Marshal(p.spec())
	limit := int(p.TimeLimitMs) * 3 // the reference must pass with room to spare
	const chunk = 8
	for start := 0; start < len(inputs); start += chunk {
		end := min(start+chunk, len(inputs))
		res, err := rc.Execute(ctx, runnerclient.Request{Mode: "run", Code: p.Reference, Spec: spec, Inputs: inputs[start:end], TimeLimitMs: limit})
		if err != nil {
			return nil, err
		}
		if res.Status != "ok" {
			return nil, fmt.Errorf("reference: %s %s", res.Status, res.Error)
		}
		if len(res.Results) != end-start {
			return nil, fmt.Errorf("reference returned %d results for %d inputs", len(res.Results), end-start)
		}
		for i, r := range res.Results {
			k := start + i
			if r.Status != "ok" {
				return nil, fmt.Errorf("reference failed on case %d (%s): %s %s", k, cases[k].input, r.Status, r.Error)
			}
			if r.Ms > float64(p.TimeLimitMs) {
				return nil, fmt.Errorf("reference took %.0f ms on case %d, over the %d ms limit", r.Ms, k, p.TimeLimitMs)
			}
			cases[k].expected = r.Output
		}
	}
	// hand-written expectations must agree with the reference
	for i, ex := range append(append([]example{}, p.Examples...), p.Tests...) {
		if ex.Expected == nil {
			continue
		}
		want, _ := json.Marshal(ex.Expected)
		if !dsa.Equal(want, cases[i].expected, p.Comparator) {
			return nil, fmt.Errorf("case %d: the YAML expects %s but the reference returns %s", i, want, cases[i].expected)
		}
	}
	// other correct solutions must pass every test too: this catches tests
	// whose answer is not unique under the problem's comparator
	for ai, alt := range p.Alternatives {
		for start := 0; start < len(inputs); start += chunk {
			end := min(start+chunk, len(inputs))
			res, err := rc.Execute(ctx, runnerclient.Request{Mode: "run", Code: alt, Spec: spec, Inputs: inputs[start:end], TimeLimitMs: limit})
			if err != nil {
				return nil, err
			}
			if res.Status != "ok" || len(res.Results) != end-start {
				return nil, fmt.Errorf("alternative %d: %s %s", ai+1, res.Status, res.Error)
			}
			for i, r := range res.Results {
				k := start + i
				if r.Status != "ok" || !dsa.Equal(cases[k].expected, r.Output, p.Comparator) {
					return nil, fmt.Errorf("alternative %d disagrees on case %d (%s): reference %s, alternative %s %s %s",
						ai+1, k, truncate(string(cases[k].input), 200), cases[k].expected, r.Output, r.Status, r.Error)
				}
			}
		}
	}
	return cases, nil
}

func truncate(s string, n int) string {
	if len(s) > n {
		return s[:n] + "..."
	}
	return s
}

func loadProblems(root string) ([]*problem, error) {
	var out []*problem
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(path, ".yaml") {
			return nil
		}
		p := &problem{}
		if err := readYAML(path, p); err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, path)
		p.file = filepath.ToSlash(rel)
		out = append(out, p)
		return nil
	})
	sort.Slice(out, func(i, j int) bool { return out[i].file < out[j].file })
	return out, err
}

func readYAML(path string, v any) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	dec := yaml.NewDecoder(strings.NewReader(string(b)))
	dec.KnownFields(true)
	if err := dec.Decode(v); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	return nil
}

func findContent() string {
	for _, c := range []string{"content/dsa", "../content/dsa", "../../content/dsa", "../../../content/dsa"} {
		if st, err := os.Stat(c); err == nil && st.IsDir() {
			return c
		}
	}
	log.Fatal("content/dsa not found: pass -dir")
	return ""
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

func checkParams(ps []param, add func(string, ...any)) {
	for _, pr := range ps {
		if !identRe.MatchString(pr.Name) {
			add("param name %q is not an identifier", pr.Name)
		}
		if !typeRe.MatchString(pr.Type) {
			add("param %s has unsupported type %q", pr.Name, pr.Type)
		}
	}
}
