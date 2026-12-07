package interview_test

// Integration test for the interview conductor against a real Postgres and a stand-in brain.
// Set APT_TEST_DATABASE_URL to a scratch database; otherwise the test is skipped.

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"hireready/api/internal/db"
	"hireready/api/internal/db/gen"
	"hireready/api/internal/httpx"
	"hireready/api/internal/interview"
)

const jd = "Junior Backend Engineer. You will build REST APIs and work with SQL databases in a small team. Requirements: Java or Python, SQL, REST."
const resume = "Asha Verma. B.Tech Computer Science. Projects: Library management system built with Spring Boot and MySQL for 500 members. Job portal: led a team of 3 in Java. Skills: Java, Python, SQL, Git."

type fakeBrain struct {
	srv       *httptest.Server
	turnFails atomic.Bool
	evalFails atomic.Bool
	turns     atomic.Int32
}

func newFakeBrain() *fakeBrain {
	fb := &fakeBrain{}
	mux := http.NewServeMux()
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]any{"ok": true, "warm": true})
	})
	mux.HandleFunc("/plan", func(w http.ResponseWriter, r *http.Request) {
		var topics []map[string]any
		kinds := []string{"intro", "resume", "jd", "jd", "corecs", "hr", "closing"}
		for i, k := range kinds {
			grading := "ai"
			if k == "closing" {
				grading = "none"
			}
			t := map[string]any{"id": i, "kind": k, "title": "Topic " + k, "source": "x", "grading": grading, "question": fmt.Sprintf("Question %d?", i),
				"key_points": []string{"Explains it", "Gives an example", "Mentions a trade-off"}, "why": "because", "quote": nil, "requirement": nil, "reference": nil, "enabled": true, "follow_up": fmt.Sprintf("Follow-up %d?", i)}
			if k == "corecs" {
				t["grading"], t["reference"] = "reference", map[string]any{"bank_id": "b", "answer": "a", "explanation": "e"}
			}
			topics = append(topics, t)
		}
		json.NewEncoder(w).Encode(map[string]any{
			"analysis": map[string]any{"role": "Junior Backend Engineer", "level": "junior", "requirements": []map[string]any{{"name": "SQL", "must_have": true, "state": "shown", "note": "x"}}, "claims": []string{"Built it for 500 members"}},
			"topics":   topics, "warnings": []string{}, "trace": []any{}})
	})
	mux.HandleFunc("/turn", func(w http.ResponseWriter, r *http.Request) {
		fb.turns.Add(1)
		if fb.turnFails.Load() {
			http.Error(w, "boom", 500)
			return
		}
		var req interview.TurnReq
		_ = json.NewDecoder(r.Body).Decode(&req)
		res := map[string]any{"type": "result", "flags": []string{}, "trace": []any{}}
		switch {
		case req.Topics[req.Idx].Kind == "closing":
			res["action"], res["say"], res["target_idx"] = "wrap_up", "Thanks, goodbye.", req.Idx
		case req.FollowupsUsed < 3: // deliberately more eager than the allowed 2: the conductor must cap it
			res["action"], res["say"], res["target_idx"] = "follow_up", "Tell me more about that?", req.Idx
		default:
			res["action"], res["say"], res["target_idx"] = "next_topic", "Ok. "+req.Topics[req.Idx+1].Question, req.Idx+1
		}
		fmt.Fprintln(w, `{"type":"say","text":"Tell me"}`)
		b, _ := json.Marshal(res)
		fmt.Fprintln(w, string(b))
	})
	mux.HandleFunc("/evaluate", func(w http.ResponseWriter, r *http.Request) {
		if fb.evalFails.Load() {
			json.NewEncoder(w).Encode(map[string]any{"status": "failed"})
			return
		}
		json.NewEncoder(w).Encode(map[string]any{"status": "graded", "score": 7.0, "accuracy": 7.0, "communication": 6.0, "missing": []string{"Mentions a trade-off"},
			"stats": map[string]any{"wpm": 140, "fillers": 1, "words": 50}})
	})
	mux.HandleFunc("/report", func(w http.ResponseWriter, r *http.Request) {
		var req interview.ReportReq
		_ = json.NewDecoder(r.Body).Decode(&req)
		json.NewEncoder(w).Encode(map[string]any{"overall": 7.0, "graded": len(req.Turns), "fit": []any{}, "by_topic": []any{}, "next_steps": []any{}})
	})
	fb.srv = httptest.NewServer(mux)
	return fb
}

type env struct {
	t     *testing.T
	pool  *pgxpool.Pool
	h     *interview.Handlers
	w     *interview.Worker
	r     *gin.Engine
	fb    *fakeBrain
	users map[string]uuid.UUID
}

func setup(t *testing.T) *env {
	url := os.Getenv("APT_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("APT_TEST_DATABASE_URL not set")
	}
	if !strings.Contains(url, "scratch") && !strings.Contains(url, "test") {
		t.Fatal("APT_TEST_DATABASE_URL must name a scratch or test database")
	}
	ctx := context.Background()
	pool, err := db.Open(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if err := db.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	_, _ = pool.Exec(ctx, `DELETE FROM interviews`)
	fb := newFakeBrain()
	t.Cleanup(fb.srv.Close)
	q := gen.New(pool)
	h := &interview.Handlers{Pool: pool, Q: q, Brain: interview.NewBrain(fb.srv.URL, "k"), MaxActive: 1}
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(func(c *gin.Context) {
		if id, err := uuid.Parse(c.GetHeader("X-User")); err == nil {
			httpx.SetUser(c, id)
		}
	})
	r.POST("/interviews", h.Create)
	r.GET("/interviews/:id", h.Get)
	r.PATCH("/interviews/:id/plan", h.SetPlan)
	r.POST("/interviews/:id/start", h.Start)
	r.POST("/interviews/:id/turn", h.Turn)
	r.POST("/interviews/:id/end", h.End)
	r.GET("/interviews/:id/report", h.Report)
	r.DELETE("/interviews/:id", h.Delete)
	return &env{t: t, pool: pool, h: h, w: &interview.Worker{H: h}, r: r, fb: fb, users: map[string]uuid.UUID{}}
}

func (e *env) user(name string) uuid.UUID {
	if id, ok := e.users[name]; ok {
		return id
	}
	var id uuid.UUID
	email := fmt.Sprintf("%s-%d@iv.test", name, time.Now().UnixNano())
	if err := e.pool.QueryRow(context.Background(), `INSERT INTO users (email, name) VALUES ($1, 'T') RETURNING id`, email).Scan(&id); err != nil {
		e.t.Fatal(err)
	}
	e.users[name] = id
	return id
}

func (e *env) call(user, method, path string, body any) (int, map[string]any, string) {
	var rd *bytes.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	} else {
		rd = bytes.NewReader(nil)
	}
	req := httptest.NewRequest(method, path, rd)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-User", e.user(user).String())
	w := httptest.NewRecorder()
	e.r.ServeHTTP(w, req)
	var out map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	return w.Code, out, w.Body.String()
}

// events parses a server sent event body into the data of its last "done" event.
func doneOf(t *testing.T, body string) map[string]any {
	var last map[string]any
	for _, block := range strings.Split(body, "\n\n") {
		if strings.Contains(block, "event: done") {
			for _, ln := range strings.Split(block, "\n") {
				if strings.HasPrefix(ln, "data: ") {
					_ = json.Unmarshal([]byte(strings.TrimPrefix(ln, "data: ")), &last)
				}
			}
		}
	}
	if last == nil {
		t.Fatalf("no done event in: %s", body)
	}
	return last
}

// drain runs every queued job, treating delays as already passed.
func (e *env) drain() {
	for i := 0; i < 60; i++ {
		_, _ = e.pool.Exec(context.Background(), `UPDATE interview_jobs SET run_after = now() WHERE status = 'queued'`)
		if !e.w.RunOnce(context.Background()) {
			return
		}
	}
}

func (e *env) newReady(user string) string {
	code, out, _ := e.call(user, "POST", "/interviews", map[string]any{"jd_text": jd, "resume_text": resume + strings.Repeat(" More about projects.", 3), "kind": "technical", "mode": "text", "questions": 10})
	if code != 201 {
		e.t.Fatalf("create: %d %v", code, out)
	}
	id := out["id"].(string)
	e.drain()
	_, v, _ := e.call(user, "GET", "/interviews/"+id, nil)
	if v["status"] != "ready" {
		e.t.Fatalf("not ready: %v", v["status"])
	}
	return id
}

func TestInterviewFlow(t *testing.T) {
	e := setup(t)
	id := e.newReady("a")

	// the plan hides questions and key points from the page
	_, v, raw := e.call("a", "GET", "/interviews/"+id, nil)
	if strings.Contains(raw, "key_points") || strings.Contains(raw, "Question 1?") || strings.Contains(raw, "follow_up") || strings.Contains(raw, "Follow-up 1?") {
		t.Fatal("the plan view leaks questions or key points")
	}
	if v["role"] != "Junior Backend Engineer" {
		t.Fatalf("role %v", v["role"])
	}

	// the opening and closing cannot be switched off; at least 4 questions stay
	code, _, _ := e.call("a", "PATCH", "/interviews/"+id+"/plan", map[string]any{"off": []int{0, 2, 5, 6}})
	if code != 200 {
		t.Fatalf("patch %d", code)
	}
	_, v, _ = e.call("a", "GET", "/interviews/"+id, nil)
	for _, tv := range v["topics"].([]any) {
		m := tv.(map[string]any)
		if (m["kind"] == "intro" || m["kind"] == "closing") && m["enabled"] != true {
			t.Fatalf("%v was switched off", m["kind"])
		}
	}
	if code, _, _ := e.call("a", "PATCH", "/interviews/"+id+"/plan", map[string]any{"off": []int{1, 2, 3, 4, 5}}); code != 400 {
		t.Fatalf("too few questions allowed: %d", code)
	}
	e.call("a", "PATCH", "/interviews/"+id+"/plan", map[string]any{"off": []int{5}})

	// another user cannot see or change it
	if code, _, _ := e.call("b", "GET", "/interviews/"+id, nil); code != 404 {
		t.Fatalf("stranger saw it: %d", code)
	}

	code, v, _ = e.call("a", "POST", "/interviews/"+id+"/start", nil)
	if code != 200 || v["status"] != "active" {
		t.Fatalf("start %d %v", code, v)
	}
	cur := v["current"].(map[string]any)
	if !strings.Contains(cur["question"].(string), "Question 0?") {
		t.Fatalf("first question: %v", cur["question"])
	}
	// starting twice shows the running interview and does not make a second first question
	if code, _, _ := e.call("a", "POST", "/interviews/"+id+"/start", nil); code != 200 {
		t.Fatalf("second start %d", code)
	}

	// answer: the brain keeps asking for follow-ups, the conductor must stop at 2 and move on
	kinds := []string{}
	turnID := cur["turn_id"].(string)
	for i := 0; i < 40; i++ {
		code, _, body := e.call("a", "POST", "/interviews/"+id+"/turn", map[string]any{"turn_id": turnID, "answer": "I built it with Java and used SQL tables.", "answer_ms": 9000})
		if code != 200 {
			t.Fatalf("turn %d: %d %s", i, code, body)
		}
		d := doneOf(t, body)
		if d["finished"] == true {
			kinds = append(kinds, "finished")
			break
		}
		kinds = append(kinds, d["kind"].(string))
		next := d["turn_id"].(string)
		if i == 0 { // sending the same turn again replays the same next question and does not create another
			_, _, again := e.call("a", "POST", "/interviews/"+id+"/turn", map[string]any{"turn_id": turnID, "answer": "different", "answer_ms": 1})
			if doneOf(t, again)["turn_id"] != next {
				t.Fatal("replay returned a different question")
			}
		}
		turnID = next
	}
	run := 0
	for _, k := range kinds {
		if k == "follow_up" {
			run++
			if run > 2 {
				t.Fatalf("more than 2 follow-ups in a row: %v", kinds)
			}
		} else {
			run = 0
		}
	}
	if kinds[len(kinds)-1] != "finished" {
		t.Fatalf("interview did not finish: %v", kinds)
	}

	// grading and the report run in the background
	_, _, _ = e.call("a", "GET", "/interviews/"+id+"/report", nil)
	e.drain()
	code, rep, _ := e.call("a", "GET", "/interviews/"+id+"/report", nil)
	if code != 200 || rep["status"] != "finished" {
		t.Fatalf("report %d %v", code, rep["status"])
	}
	if rep["report"].(map[string]any)["overall"].(float64) != 7.0 {
		t.Fatalf("report %v", rep["report"])
	}
	items := rep["topics"].([]any)
	if len(items) == 0 || items[0].(map[string]any)["status"] != "graded" {
		t.Fatalf("topics %v", items)
	}

	// delete removes everything
	if code, _, _ := e.call("a", "DELETE", "/interviews/"+id, nil); code != 204 {
		t.Fatalf("delete %d", code)
	}
	var n int
	_ = e.pool.QueryRow(context.Background(), `SELECT count(*) FROM interview_turns WHERE interview_id = $1`, id).Scan(&n)
	if n != 0 {
		t.Fatalf("%d turns left after delete", n)
	}
}

func TestBrainFailureNeverStopsTheInterview(t *testing.T) {
	e := setup(t)
	id := e.newReady("c")
	_, v, _ := e.call("c", "POST", "/interviews/"+id+"/start", nil)
	turnID := v["current"].(map[string]any)["turn_id"].(string)
	e.fb.turnFails.Store(true)
	defer e.fb.turnFails.Store(false)
	code, _, body := e.call("c", "POST", "/interviews/"+id+"/turn", map[string]any{"turn_id": turnID, "answer": "My answer is about Java.", "answer_ms": 5000})
	d := doneOf(t, body)
	if code != 200 || d["kind"] != "question" || !strings.Contains(d["question"].(string), "Question 1?") {
		t.Fatalf("no fallback question: %d %v", code, d)
	}
	var flags string
	_ = e.pool.QueryRow(context.Background(), `SELECT data::text FROM interview_events WHERE interview_id = $1 AND type = 'turn' ORDER BY id DESC LIMIT 1`, id).Scan(&flags)
	if !strings.Contains(flags, "fallback") {
		t.Fatalf("fallback not recorded: %s", flags)
	}
}

func TestOneAtATimeAndAbandonedInterviewsAreGraded(t *testing.T) {
	e := setup(t)
	a := e.newReady("d")
	b := e.newReady("e")
	if code, _, _ := e.call("d", "POST", "/interviews/"+a+"/start", nil); code != 200 {
		t.Fatalf("start %d", code)
	}
	// the machine serves one interview at a time
	if code, out, _ := e.call("e", "POST", "/interviews/"+b+"/start", nil); code != 409 || out["error"].(map[string]any)["code"] != "busy" {
		t.Fatalf("second start while busy: %d %v", code, out)
	}
	// one running interview per user
	if code, out, _ := e.call("d", "POST", "/interviews", map[string]any{"jd_text": jd, "resume_text": resume + strings.Repeat(" More.", 20), "kind": "hr", "mode": "text", "questions": 10}); code != 409 {
		t.Fatalf("second interview for the same user: %d %v", code, out)
	}
	// nobody touches it for 11 minutes: it is ended and graded
	_, _ = e.pool.Exec(context.Background(), `UPDATE interviews SET last_activity_at = now() - interval '11 minutes' WHERE id = $1`, a)
	e.h.SweepOnce(context.Background())
	e.drain()
	_, v, _ := e.call("d", "GET", "/interviews/"+a, nil)
	if v["status"] != "finished" {
		t.Fatalf("status after timeout: %v", v["status"])
	}
	// the slot is free again
	if code, _, _ := e.call("e", "POST", "/interviews/"+b+"/start", nil); code != 200 {
		t.Fatalf("start after the first ended: %d", code)
	}
}

func TestGradingFailureStillProducesAReport(t *testing.T) {
	e := setup(t)
	id := e.newReady("f")
	_, v, _ := e.call("f", "POST", "/interviews/"+id+"/start", nil)
	turnID := v["current"].(map[string]any)["turn_id"].(string)
	e.fb.evalFails.Store(true)
	defer e.fb.evalFails.Store(false)
	e.call("f", "POST", "/interviews/"+id+"/turn", map[string]any{"turn_id": turnID, "answer": "Hello, I am a final year student.", "answer_ms": 4000})
	e.call("f", "POST", "/interviews/"+id+"/end", nil)
	// make every retry due now, so the test does not wait for the delays
	e.drain()
	code, rep, _ := e.call("f", "GET", "/interviews/"+id+"/report", nil)
	if code != 200 || rep["status"] != "finished" {
		t.Fatalf("report after grading failure: %d %v", code, rep["status"])
	}
	items := rep["topics"].([]any)
	if len(items) == 0 || items[0].(map[string]any)["status"] != "failed" {
		t.Fatalf("a failed grade must be shown as failed, not hidden: %v", items)
	}
}

func TestValidation(t *testing.T) {
	e := setup(t)
	for name, body := range map[string]map[string]any{
		"short jd":     {"jd_text": "too short", "resume_text": resume + strings.Repeat(" x", 80), "kind": "technical", "mode": "text", "questions": 10},
		"short resume": {"jd_text": jd, "resume_text": "tiny", "kind": "technical", "mode": "text", "questions": 10},
		"bad kind":     {"jd_text": jd, "resume_text": resume + strings.Repeat(" x", 80), "kind": "other", "mode": "text", "questions": 10},
		"bad count":    {"jd_text": jd, "resume_text": resume + strings.Repeat(" x", 80), "kind": "hr", "mode": "text", "questions": 7},
	} {
		if code, _, _ := e.call("g", "POST", "/interviews", body); code != 400 {
			t.Errorf("%s: %d, want 400", name, code)
		}
	}
}
