// Package dsa serves the roadmap, problems, runs and judged submissions.
package dsa

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"hireready/api/internal/db/gen"
	"hireready/api/internal/httpx"
	"hireready/api/internal/runnerclient"
)

type Handlers struct {
	Pool   *pgxpool.Pool
	Q      *gen.Queries
	Runner *runnerclient.Client
}

const maxCodeBytes = 64 << 10
const maxCustomInputs = 5

// ---- roadmap -------------------------------------------------------------

type topicDTO struct {
	Slug   string `json:"slug"`
	Name   string `json:"name"`
	X      int32  `json:"x"`
	Y      int32  `json:"y"`
	Solved int32  `json:"solved"`
	Total  int32  `json:"total"`
}

func (h *Handlers) Roadmap(c *gin.Context) {
	uid := httpx.UserID(c)
	topics, err := h.Q.ListTopicsWithProgress(c, uid)
	if err != nil {
		httpx.Fail(c, 500, "internal", "Could not load the roadmap")
		return
	}
	edges, err := h.Q.ListTopicEdges(c)
	if err != nil {
		httpx.Fail(c, 500, "internal", "Could not load the roadmap")
		return
	}
	out := make([]topicDTO, 0, len(topics))
	var solved, total int32
	for _, t := range topics {
		out = append(out, topicDTO{Slug: t.Slug, Name: t.Name, X: t.PosX, Y: t.PosY, Solved: t.Solved, Total: t.Total})
		solved += t.Solved
		total += t.Total
	}
	type edge struct {
		From string `json:"from"`
		To   string `json:"to"`
	}
	es := make([]edge, 0, len(edges))
	for _, e := range edges {
		es = append(es, edge{From: e.FromSlug, To: e.ToSlug})
	}
	c.JSON(200, gin.H{"topics": out, "edges": es, "solved": solved, "total": total})
}

func (h *Handlers) TopicProblems(c *gin.Context) {
	rows, err := h.Q.ListProblemsByTopic(c, gen.ListProblemsByTopicParams{UserID: httpx.UserID(c), Slug: c.Param("slug")})
	if err != nil {
		httpx.Fail(c, 500, "internal", "Could not load problems")
		return
	}
	type p struct {
		Slug       string `json:"slug"`
		Title      string `json:"title"`
		Difficulty string `json:"difficulty"`
		Solved     bool   `json:"solved"`
		Attempted  bool   `json:"attempted"`
	}
	out := make([]p, 0, len(rows))
	for _, r := range rows {
		out = append(out, p{Slug: r.Slug, Title: r.Title, Difficulty: r.Difficulty, Solved: r.Status == "solved", Attempted: r.Status == "attempted"})
	}
	c.JSON(200, gin.H{"problems": out})
}

// ---- problem -------------------------------------------------------------

type Param struct {
	Name string `json:"name"`
	Type string `json:"type"`
}

// Spec describes what a solution exposes. A function problem has Name,
// Params and Returns. A design problem (Kind "design") has Class and Methods,
// and each test is a sequence of calls: {"ops": [...], "args": [[...], ...]}.
type Spec struct {
	Kind    string   `json:"kind,omitempty"`
	Name    string   `json:"name,omitempty"`
	Params  []Param  `json:"params,omitempty"`
	Returns string   `json:"returns,omitempty"`
	Class   string   `json:"class,omitempty"`
	Methods []Method `json:"methods,omitempty"`
}

type Method struct {
	Name    string  `json:"name"`
	Params  []Param `json:"params"`
	Returns string  `json:"returns,omitempty"`
}

const maxDesignOps = 50000

// ValidDesignInput checks a call sequence: the first op constructs the class,
// every later op names a public method, and each call has its argument count.
func ValidDesignInput(raw json.RawMessage, spec Spec) bool {
	var in struct {
		Ops  []string            `json:"ops"`
		Args [][]json.RawMessage `json:"args"`
	}
	var keys map[string]json.RawMessage
	if json.Unmarshal(raw, &keys) != nil || len(keys) != 2 || json.Unmarshal(raw, &in) != nil {
		return false
	}
	if len(in.Ops) == 0 || len(in.Ops) > maxDesignOps || len(in.Ops) != len(in.Args) || in.Ops[0] != spec.Class {
		return false
	}
	methods := map[string]Method{}
	for _, m := range spec.Methods {
		methods[m.Name] = m
	}
	for i, op := range in.Ops {
		name := op
		if i == 0 {
			name = "__init__"
		}
		m, ok := methods[name]
		if !ok {
			if i == 0 && len(in.Args[0]) == 0 {
				continue // no __init__ declared: a constructor without arguments
			}
			return false
		}
		if i > 0 && strings.HasPrefix(op, "_") {
			return false
		}
		if len(in.Args[i]) != len(m.Params) {
			return false
		}
	}
	return true
}

func (h *Handlers) loadProblem(c *gin.Context) (gen.GetProblemBySlugRow, bool) {
	p, err := h.Q.GetProblemBySlug(c, c.Param("slug"))
	if errors.Is(err, pgx.ErrNoRows) {
		httpx.Fail(c, 404, "not_found", "Problem not found")
		return p, false
	}
	if err != nil {
		httpx.Fail(c, 500, "internal", "Could not load the problem")
		return p, false
	}
	return p, true
}

func (h *Handlers) Problem(c *gin.Context) {
	p, ok := h.loadProblem(c)
	if !ok {
		return
	}
	uid := httpx.UserID(c)
	visible, err := h.Q.ListVisibleTestCases(c, p.ID)
	if err != nil {
		httpx.Fail(c, 500, "internal", "Could not load the problem")
		return
	}
	pos, _ := h.Q.ProblemPosition(c, p.ID)
	prog, err := h.Q.GetProgress(c, gen.GetProgressParams{UserID: uid, ProblemID: p.ID})
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		httpx.Fail(c, 500, "internal", "Could not load the problem")
		return
	}
	var starter map[string]string
	_ = json.Unmarshal(p.StarterCode, &starter)
	type example struct {
		Input       json.RawMessage `json:"input"`
		Expected    json.RawMessage `json:"expected"`
		Explanation string          `json:"explanation,omitempty"`
	}
	ex := make([]example, 0, len(visible))
	for _, t := range visible {
		ex = append(ex, example{Input: t.Input, Expected: t.Expected, Explanation: t.Explanation})
	}
	revealed := int(prog.HintsRevealed)
	if revealed > len(p.Hints) {
		revealed = len(p.Hints)
	}
	c.JSON(200, gin.H{
		"slug": p.Slug, "title": p.Title, "difficulty": p.Difficulty, "tags": p.Tags,
		"topic":    gin.H{"slug": p.TopicSlug, "name": p.TopicName},
		"position": pos.Position, "in_topic": pos.InTopic,
		"description": p.DescriptionMd, "constraints": p.ConstraintsMd,
		"spec": json.RawMessage(p.FunctionSpec), "time_limit_ms": p.TimeLimitMs,
		"starter_code": starter["python"], "examples": ex,
		"hints": p.Hints[:revealed], "hints_total": len(p.Hints),
		"status": prog.Status, "last_code": prog.LastCode,
	})
}

func (h *Handlers) RevealHint(c *gin.Context) {
	p, ok := h.loadProblem(c)
	if !ok {
		return
	}
	if len(p.Hints) == 0 {
		c.JSON(200, gin.H{"hints": []string{}, "hints_total": 0})
		return
	}
	n, err := h.Q.RevealHint(c, gen.RevealHintParams{UserID: httpx.UserID(c), ProblemID: p.ID, MaxHints: int32(len(p.Hints))})
	if err != nil {
		httpx.Fail(c, 500, "internal", "Could not open the hint")
		return
	}
	c.JSON(200, gin.H{"hints": p.Hints[:n], "hints_total": len(p.Hints)})
}

func (h *Handlers) SaveDraft(c *gin.Context) {
	var r struct {
		Code string `json:"code"`
	}
	if err := c.ShouldBindJSON(&r); err != nil || len(r.Code) > maxCodeBytes {
		httpx.Fail(c, 400, "invalid", "Invalid draft")
		return
	}
	p, ok := h.loadProblem(c)
	if !ok {
		return
	}
	if err := h.Q.SaveDraft(c, gen.SaveDraftParams{UserID: httpx.UserID(c), ProblemID: p.ID, LastCode: r.Code}); err != nil {
		httpx.Fail(c, 500, "internal", "Could not save the draft")
		return
	}
	c.Status(http.StatusNoContent)
}

// ---- run and submit ------------------------------------------------------

// CaseOut is what the workspace shows for one test.
type CaseOut struct {
	Index    int             `json:"index"`
	Group    string          `json:"group"`
	Hidden   bool            `json:"hidden"`
	Custom   bool            `json:"custom,omitempty"`
	Status   string          `json:"status"` // passed | failed | tle | mle | runtime_error
	Input    json.RawMessage `json:"input,omitempty"`
	Expected json.RawMessage `json:"expected,omitempty"`
	Output   json.RawMessage `json:"output,omitempty"`
	Ms       float64         `json:"ms"`
	Error    string          `json:"error,omitempty"`
	Stdout   string          `json:"stdout,omitempty"`
}

type Verdict struct {
	Status    string    `json:"status"` // accepted | wrong_answer | tle | mle | runtime_error | compile_error | internal_error
	Error     string    `json:"error,omitempty"`
	Passed    int       `json:"passed"`
	Total     int       `json:"total"`
	RuntimeMs int       `json:"runtime_ms"`
	Cases     []CaseOut `json:"cases"`
	Groups    []Group   `json:"groups,omitempty"`
}

type Group struct {
	Name   string `json:"name"`
	Passed int    `json:"passed"`
	Total  int    `json:"total"`
}

type codeReq struct {
	Code         string            `json:"code"`
	CustomInputs []json.RawMessage `json:"custom_inputs"`
}

func (h *Handlers) bindCode(c *gin.Context) (codeReq, bool) {
	var r codeReq
	if err := c.ShouldBindJSON(&r); err != nil {
		httpx.Fail(c, 400, "invalid", "Invalid request")
		return r, false
	}
	if strings.TrimSpace(r.Code) == "" || len(r.Code) > maxCodeBytes {
		httpx.Fail(c, 400, "invalid_code", "Write some code first (64 KB at most)")
		return r, false
	}
	if len(r.CustomInputs) > maxCustomInputs {
		httpx.Fail(c, 400, "too_many_inputs", fmt.Sprintf("Up to %d custom inputs per run", maxCustomInputs))
		return r, false
	}
	return r, true
}

// Run executes the visible examples plus any custom inputs. Custom inputs get
// their expected output from the reference solution. Runs are not judged.
func (h *Handlers) Run(c *gin.Context) {
	r, ok := h.bindCode(c)
	if !ok {
		return
	}
	p, ok := h.loadProblem(c)
	if !ok {
		return
	}
	visible, err := h.Q.ListVisibleTestCases(c, p.ID)
	if err != nil {
		httpx.Fail(c, 500, "internal", "Could not load tests")
		return
	}
	var spec Spec
	_ = json.Unmarshal(p.FunctionSpec, &spec)
	custom := make([]json.RawMessage, 0, len(r.CustomInputs))
	for _, in := range r.CustomInputs {
		if !validInput(in, spec) {
			httpx.Fail(c, 400, "invalid_input", "Each custom input must be a JSON object with keys: "+paramNames(spec))
			return
		}
		custom = append(custom, in)
	}

	cases := make([]tcase, 0, len(visible)+len(custom))
	for _, t := range visible {
		cases = append(cases, tcase{input: t.Input, expected: t.Expected, group: t.GroupName})
	}
	if len(custom) > 0 {
		ref, err := h.Runner.Execute(c, runnerclient.Request{Mode: "run", Code: p.ReferenceSolution, Spec: p.FunctionSpec, Inputs: custom, TimeLimitMs: int(p.TimeLimitMs) * 3})
		if err != nil || ref.Status != "ok" || len(ref.Results) != len(custom) {
			runnerFailed(c, err)
			return
		}
		for i, in := range custom {
			exp := ref.Results[i].Output
			if ref.Results[i].Status != "ok" {
				exp = nil // input outside the problem's constraints
			}
			cases = append(cases, tcase{input: in, expected: exp, group: "custom", custom: true})
		}
	}

	v, err := h.judge(c, p, r.Code, cases, true)
	if err != nil {
		runnerFailed(c, err)
		return
	}
	_ = h.Q.MarkAttempted(c, gen.MarkAttemptedParams{UserID: httpx.UserID(c), ProblemID: p.ID, LastCode: r.Code})
	c.JSON(200, v)
}

// Submit judges every test, hidden included, and marks the problem solved
// only when all of them pass.
func (h *Handlers) Submit(c *gin.Context) {
	r, ok := h.bindCode(c)
	if !ok {
		return
	}
	p, ok := h.loadProblem(c)
	if !ok {
		return
	}
	uid := httpx.UserID(c)
	all, err := h.Q.ListTestCases(c, p.ID)
	if err != nil || len(all) == 0 {
		httpx.Fail(c, 500, "internal", "This problem has no tests yet")
		return
	}
	cases := make([]tcase, 0, len(all))
	for _, t := range all {
		cases = append(cases, tcase{input: t.Input, expected: t.Expected, group: t.GroupName, hidden: t.IsHidden})
	}
	v, err := h.judge(c, p, r.Code, cases, false)
	if err != nil {
		runnerFailed(c, err)
		return
	}

	prev, perr := h.Q.GetProgress(c, gen.GetProgressParams{UserID: uid, ProblemID: p.ID})
	wasSolved := perr == nil && prev.Status == "solved"
	stored, _ := json.Marshal(v)
	sub, err := h.Q.CreateSubmission(c, gen.CreateSubmissionParams{
		UserID: uid, ProblemID: p.ID, Kind: "submit", Code: r.Code, Status: v.Status,
		Passed: int32(v.Passed), Total: int32(v.Total), RuntimeMs: int32(v.RuntimeMs), Results: stored,
	})
	if err != nil {
		httpx.Fail(c, 500, "internal", "Could not save the submission")
		return
	}
	newlySolved := false
	if v.Status == "accepted" {
		_ = h.Q.MarkSolved(c, gen.MarkSolvedParams{UserID: uid, ProblemID: p.ID, LastCode: r.Code})
		newlySolved = !wasSolved
	} else {
		_ = h.Q.MarkAttempted(c, gen.MarkAttemptedParams{UserID: uid, ProblemID: p.ID, LastCode: r.Code})
	}
	if err := h.recordActivity(c, uid, newlySolved); err != nil {
		log.Printf("activity: %v", err)
	}
	c.JSON(200, gin.H{"id": sub.ID, "created_at": sub.CreatedAt, "verdict": v, "newly_solved": newlySolved})
}

func (h *Handlers) Submissions(c *gin.Context) {
	p, ok := h.loadProblem(c)
	if !ok {
		return
	}
	rows, err := h.Q.ListSubmissions(c, gen.ListSubmissionsParams{UserID: httpx.UserID(c), ProblemID: p.ID})
	if err != nil {
		httpx.Fail(c, 500, "internal", "Could not load submissions")
		return
	}
	c.JSON(200, gin.H{"submissions": rows})
}

func (h *Handlers) SubmissionCode(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.Fail(c, 404, "not_found", "Submission not found")
		return
	}
	s, err := h.Q.GetSubmission(c, gen.GetSubmissionParams{ID: id, UserID: httpx.UserID(c)})
	if err != nil {
		httpx.Fail(c, 404, "not_found", "Submission not found")
		return
	}
	c.JSON(200, gin.H{"id": s.ID, "code": s.Code, "status": s.Status, "created_at": s.CreatedAt})
}

type tcase struct {
	input, expected json.RawMessage
	group           string
	hidden, custom  bool
}

// judge runs the user's code on the cases and compares outputs in Go.
// Hidden inputs and outputs are never returned to the client.
func (h *Handlers) judge(ctx context.Context, p gen.GetProblemBySlugRow, code string, cases []tcase, isRun bool) (Verdict, error) {
	inputs := make([]json.RawMessage, len(cases))
	for i, t := range cases {
		inputs[i] = t.input
	}
	res, err := h.Runner.Execute(ctx, runnerclient.Request{Mode: "run", Code: code, Spec: p.FunctionSpec, Inputs: inputs, TimeLimitMs: int(p.TimeLimitMs)})
	if err != nil {
		return Verdict{}, err
	}
	v := Verdict{Total: len(cases), Cases: []CaseOut{}}
	switch res.Status {
	case "ok":
	case "compile_error":
		v.Status, v.Error = "compile_error", res.Error
		return v, nil
	case "timeout":
		v.Status, v.Error = "tle", "Your code took too long across the tests"
		return v, nil
	case "memory":
		v.Status, v.Error = "mle", "Your code used more than 256 MB of memory"
		return v, nil
	default:
		v.Status, v.Error = "internal_error", "The sandbox failed, try again"
		return v, nil
	}
	if len(res.Results) != len(cases) {
		v.Status, v.Error = "internal_error", "The sandbox returned an incomplete result"
		return v, nil
	}

	groups := map[string]*Group{}
	order := []string{}
	var runtime float64
	first := ""
	for i, t := range cases {
		r := res.Results[i]
		co := CaseOut{Index: i + 1, Group: t.group, Hidden: t.hidden, Custom: t.custom, Ms: r.Ms}
		switch {
		case r.Status == "ok" && t.expected == nil:
			co.Status = "passed" // custom input with no reference answer: shown, not judged
		case r.Status == "ok" && Equal(t.expected, r.Output, p.Comparator):
			co.Status = "passed"
		case r.Status == "ok":
			co.Status = "failed"
		default:
			co.Status = r.Status
			co.Error = r.Error
		}
		runtime += r.Ms
		if co.Status == "passed" {
			v.Passed++
		} else if first == "" {
			first = co.Status
		}
		if !t.hidden {
			co.Input, co.Expected, co.Output, co.Stdout = t.input, t.expected, r.Output, r.Stdout
		} else if co.Status != "passed" && co.Error == "" {
			co.Error = "Wrong answer on a hidden test"
		}
		if isRun || !t.hidden || co.Status != "passed" {
			v.Cases = append(v.Cases, co)
		}
		g := groups[t.group]
		if g == nil {
			g = &Group{Name: t.group}
			groups[t.group] = g
			order = append(order, t.group)
		}
		g.Total++
		if co.Status == "passed" {
			g.Passed++
		}
	}
	for _, name := range order {
		v.Groups = append(v.Groups, *groups[name])
	}
	v.RuntimeMs = int(runtime + 0.5)
	switch first {
	case "":
		v.Status = "accepted"
	case "failed":
		v.Status = "wrong_answer"
	case "tle":
		v.Status = "tle"
	case "mle":
		v.Status = "mle"
	default:
		v.Status = "runtime_error"
	}
	if !isRun && len(v.Cases) > 3 {
		v.Cases = v.Cases[:3] // the first failures are enough to debug
	}
	return v, nil
}

// recordActivity bumps today's activity and the streak, in the user's timezone.
func (h *Handlers) recordActivity(ctx context.Context, uid uuid.UUID, solved bool) error {
	u, err := h.Q.GetUser(ctx, uid)
	if err != nil {
		return err
	}
	loc, err := time.LoadLocation(u.Timezone)
	if err != nil {
		loc = time.UTC
	}
	today := DateIn(time.Now(), loc)
	n := int32(0)
	if solved {
		n = 1
	}
	if err := h.Q.BumpActivity(ctx, gen.BumpActivityParams{UserID: uid, ActivityDate: today, ProblemsSolved: n, Submissions: 1}); err != nil {
		return err
	}
	streak := NextStreak(u.LastActiveDate, u.CurrentStreak, today)
	return h.Q.SetStreak(ctx, gen.SetStreakParams{ID: uid, CurrentStreak: streak, LastActiveDate: &today})
}

// DateIn is the calendar date of t in loc, as midnight UTC (how Postgres dates are scanned).
func DateIn(t time.Time, loc *time.Location) time.Time {
	y, m, d := t.In(loc).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

// NextStreak extends the streak for activity today.
func NextStreak(last *time.Time, current int32, today time.Time) int32 {
	if last == nil {
		return 1
	}
	l := time.Date(last.Year(), last.Month(), last.Day(), 0, 0, 0, 0, time.UTC)
	switch {
	case l.Equal(today):
		if current < 1 {
			return 1
		}
		return current
	case l.Equal(today.AddDate(0, 0, -1)):
		return current + 1
	default:
		return 1
	}
}

func validInput(raw json.RawMessage, spec Spec) bool {
	if spec.Kind == "design" {
		return ValidDesignInput(raw, spec)
	}
	var m map[string]json.RawMessage
	if json.Unmarshal(raw, &m) != nil || len(m) != len(spec.Params) {
		return false
	}
	for _, p := range spec.Params {
		if _, ok := m[p.Name]; !ok {
			return false
		}
	}
	return true
}

func paramNames(spec Spec) string {
	if spec.Kind == "design" {
		return `ops and args, as in {"ops": ["` + spec.Class + `", ...], "args": [[], ...]}`
	}
	names := make([]string, len(spec.Params))
	for i, p := range spec.Params {
		names[i] = p.Name
	}
	return strings.Join(names, ", ")
}

// runnerFailed answers a failed runner call. A full waiting line is a short, retryable 503 with its own code;
// anything else is the usual 502.
func runnerFailed(c *gin.Context, err error) {
	if errors.Is(err, runnerclient.ErrBusy) {
		c.Header("Retry-After", "5")
		httpx.Fail(c, 503, "runner_busy", "Lots of people are running code right now. Try again in a few seconds.")
		return
	}
	httpx.Fail(c, 502, "runner_unavailable", "The code runner is not available right now")
}
