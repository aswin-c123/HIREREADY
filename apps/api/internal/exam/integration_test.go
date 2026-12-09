package exam_test

// Integration test for Aptitude practice and exams against a real Postgres.
// Set APT_TEST_DATABASE_URL to a scratch database (it is migrated and filled with fixtures); otherwise the test is skipped.

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"hireready/api/internal/aptitude"
	"hireready/api/internal/db"
	"hireready/api/internal/db/gen"
	"hireready/api/internal/exam"
	"hireready/api/internal/httpx"
)

type env struct {
	t     *testing.T
	r     *gin.Engine
	pool  *pgxpool.Pool
	uid   uuid.UUID
	sweep func(context.Context)
}

func (e *env) call(method, path string, body any) (int, map[string]any) {
	var rd *bytes.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	} else {
		rd = bytes.NewReader(nil)
	}
	req := httptest.NewRequest(method, path, rd)
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	e.r.ServeHTTP(w, req)
	var out map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	return w.Code, out
}

func (e *env) newUser(email string) uuid.UUID {
	var id uuid.UUID
	if err := e.pool.QueryRow(context.Background(), `INSERT INTO users (email, name) VALUES ($1, 'T') RETURNING id`, email).Scan(&id); err != nil {
		e.t.Fatal(err)
	}
	return id
}

func setup(t *testing.T) *env {
	url := os.Getenv("APT_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("APT_TEST_DATABASE_URL not set")
	}
	// The test empties tables, so refuse to run against anything that is not clearly a scratch database.
	if !strings.Contains(url, "scratch") && !strings.Contains(url, "test") {
		t.Fatal("APT_TEST_DATABASE_URL must name a scratch or test database: this test deletes rows")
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
	for _, s := range []string{"apt_exam_answers", "apt_exam_attempts", "apt_exam_templates", "apt_practice_answers", "apt_user_topic_stats", "apt_question_reports", "apt_questions", "apt_topics", "users"} {
		if _, err := pool.Exec(ctx, "DELETE FROM "+s); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := pool.Exec(ctx, `DELETE FROM apt_subjects WHERE module <> 'aptitude'`); err != nil {
		t.Fatal(err)
	}
	var subj uuid.UUID
	_ = pool.QueryRow(ctx, `SELECT id FROM apt_subjects WHERE slug='quantitative'`).Scan(&subj)
	var topic uuid.UUID
	_ = pool.QueryRow(ctx, `INSERT INTO apt_topics (subject_id, slug, name) VALUES ($1,'percentages','Percentages') RETURNING id`, subj).Scan(&topic)
	// Question i has the right answer at canonical index i%4; the options are "a","b","c","d" suffixed with i.
	for i := 0; i < 12; i++ {
		opts, _ := json.Marshal([]string{fmt.Sprintf("a%d", i), fmt.Sprintf("b%d", i), fmt.Sprintf("c%d", i), fmt.Sprintf("d%d", i)})
		if _, err := pool.Exec(ctx, `INSERT INTO apt_questions (key, topic_id, stem, options, correct_index, explanation, source, license)
			VALUES ($1,$2,$3,$4,$5,'because','test','test')`, fmt.Sprintf("q-%02d", i), topic, fmt.Sprintf("Question number %d?", i), opts, i%4); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := pool.Exec(ctx, `INSERT INTO apt_exam_templates (slug, name, question_count, duration_seconds, marks_correct, marks_wrong) VALUES ('mini','Mini',8,600,1,0.25)`); err != nil {
		t.Fatal(err)
	}
	// A second module sharing the same tables: its content must never leak into Aptitude, or the reverse.
	var csSubj, csTopic uuid.UUID
	if err := pool.QueryRow(ctx, `INSERT INTO apt_subjects (slug, name, is_live, module) VALUES ('operating-systems','Operating systems',true,'corecs') RETURNING id`).Scan(&csSubj); err != nil {
		t.Fatal(err)
	}
	_ = pool.QueryRow(ctx, `INSERT INTO apt_topics (subject_id, slug, name) VALUES ($1,'os-processes','Processes') RETURNING id`, csSubj).Scan(&csTopic)
	for i := 0; i < 6; i++ {
		opts, _ := json.Marshal([]string{"w", "x", "y", "z"})
		if _, err := pool.Exec(ctx, `INSERT INTO apt_questions (key, topic_id, stem, options, correct_index, source, license)
			VALUES ($1,$2,$3,$4,0,'test','test')`, fmt.Sprintf("cs-%02d", i), csTopic, fmt.Sprintf("Core CS question %d?", i), opts); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := pool.Exec(ctx, `INSERT INTO apt_exam_templates (slug, name, question_count, duration_seconds, marks_correct, marks_wrong, module) VALUES ('cs-mini','CS mini',5,600,1,0.25,'corecs')`); err != nil {
		t.Fatal(err)
	}

	q := gen.New(pool)
	e := &env{t: t, pool: pool}
	e.uid = e.newUser("a@test.dev")
	gin.SetMode(gin.TestMode)
	e.r = gin.New()
	e.r.Use(func(c *gin.Context) {
		if id, err := uuid.Parse(c.GetHeader("X-User")); err == nil {
			httpx.SetUser(c, id)
		} else {
			httpx.SetUser(c, e.uid)
		}
	})
	ah := &aptitude.Handlers{Pool: pool, Q: q, Module: "aptitude"}
	eh := &exam.Handlers{Pool: pool, Q: q, Module: "aptitude"}
	cah := &aptitude.Handlers{Pool: pool, Q: q, Module: "corecs"}
	ceh := &exam.Handlers{Pool: pool, Q: q, Module: "corecs"}
	e.r.GET("/core-cs", cah.Overview)
	e.r.GET("/core-cs/topics/:slug/next", cah.NextQuestion)
	e.r.GET("/core-cs/exams", ceh.List)
	e.r.POST("/core-cs/exams", ceh.Start)
	e.r.GET("/core-cs/exams/:id", ceh.Get)
	e.r.GET("/aptitude", ah.Overview)
	e.r.GET("/aptitude/topics/:slug/next", ah.NextQuestion)
	e.r.POST("/aptitude/questions/:id/answer", ah.Answer)
	e.r.POST("/aptitude/questions/:id/report", ah.Report)
	e.r.GET("/aptitude/exams", eh.List)
	e.r.POST("/aptitude/exams", eh.Start)
	e.r.GET("/aptitude/exams/:id", eh.Get)
	e.r.PUT("/aptitude/exams/:id/answers/:qid", eh.SaveAnswer)
	e.r.POST("/aptitude/exams/:id/submit", eh.Submit)
	e.r.GET("/aptitude/exams/:id/result", eh.Result)
	e.sweep = eh.SweepOnce
	return e
}

func TestPractice(t *testing.T) {
	e := setup(t)
	code, q := e.call("GET", "/aptitude/topics/percentages/next", nil)
	if code != 200 {
		t.Fatalf("next: %d %v", code, q)
	}
	if _, leaked := q["correct_index"]; leaked {
		t.Fatal("the answer key leaked into the practice question")
	}
	qid := q["id"].(string)
	opts := q["options"].([]any)
	if len(opts) != 4 {
		t.Fatalf("options: %v", opts)
	}
	// Find the canonical index of the right answer from the key stored in the DB.
	var key int
	_ = e.pool.QueryRow(context.Background(), `SELECT correct_index FROM apt_questions WHERE id=$1`, qid).Scan(&key)
	code, a := e.call("POST", "/aptitude/questions/"+qid+"/answer", map[string]any{"chosen": key, "time_ms": 4000})
	if code != 200 || a["correct"] != true || a["explanation"] != "because" {
		t.Fatalf("right answer: %d %v", code, a)
	}
	code, a = e.call("POST", "/aptitude/questions/"+qid+"/answer", map[string]any{"chosen": (key + 1) % 4})
	if code != 200 || a["correct"] != false || int(a["correct_index"].(float64)) != key {
		t.Fatalf("wrong answer: %d %v", code, a)
	}
	if code, _ = e.call("POST", "/aptitude/questions/"+qid+"/answer", map[string]any{"chosen": 9}); code != 400 {
		t.Fatalf("out of range option: %d", code)
	}
	_, ov := e.call("GET", "/aptitude", nil)
	topics := ov["topics"].([]any)
	st := topics[0].(map[string]any)
	if st["answered"].(float64) != 2 || st["correct"].(float64) != 1 || st["question_count"].(float64) != 12 {
		t.Fatalf("stats: %v", st)
	}
	if ov["score"].(map[string]any)["percent"].(float64) != 50 {
		t.Fatalf("score: %v", ov["score"])
	}

	// The answer, today's count and the streak are saved together (one transaction).
	var mcqs, streak int
	if err := e.pool.QueryRow(context.Background(), `SELECT COALESCE(sum(mcqs_answered),0) FROM daily_activity WHERE user_id=$1`, e.uid).Scan(&mcqs); err != nil {
		t.Fatal(err)
	}
	if err := e.pool.QueryRow(context.Background(), `SELECT current_streak FROM users WHERE id=$1`, e.uid).Scan(&streak); err != nil {
		t.Fatal(err)
	}
	if mcqs != 2 || streak != 1 {
		t.Fatalf("activity after two answers: mcqs %d (want 2), streak %d (want 1)", mcqs, streak)
	}

	// A new question is preferred over one already answered.
	_, q2 := e.call("GET", "/aptitude/topics/percentages/next", nil)
	if q2["id"] == qid {
		t.Fatal("served an answered question while unseen ones exist")
	}
}

func TestReportsHideAQuestion(t *testing.T) {
	e := setup(t)
	var qid string
	_ = e.pool.QueryRow(context.Background(), `SELECT id FROM apt_questions WHERE key='q-00'`).Scan(&qid)
	for i := 0; i < 5; i++ {
		u := e.newUser(fmt.Sprintf("r%d@test.dev", i))
		req := httptest.NewRequest("POST", "/aptitude/questions/"+qid+"/report", bytes.NewReader([]byte(`{"reason":"wrong_answer"}`)))
		req.Header.Set("X-User", u.String())
		w := httptest.NewRecorder()
		e.r.ServeHTTP(w, req)
		if w.Code != 200 {
			t.Fatalf("report %d: %d %s", i, w.Code, w.Body)
		}
		if i == 0 { // the same user reporting twice must not count twice
			w2 := httptest.NewRecorder()
			req2 := httptest.NewRequest("POST", "/aptitude/questions/"+qid+"/report", bytes.NewReader([]byte(`{"reason":"typo"}`)))
			req2.Header.Set("X-User", u.String())
			e.r.ServeHTTP(w2, req2)
		}
	}
	var status string
	var n int
	_ = e.pool.QueryRow(context.Background(), `SELECT status, report_count FROM apt_questions WHERE id=$1`, qid).Scan(&status, &n)
	if status != "hidden" || n != 5 {
		t.Fatalf("status %s, reports %d", status, n)
	}
}

func startMini(e *env) string {
	code, r := e.call("POST", "/aptitude/exams", map[string]any{"template": "mini"})
	if code != 201 {
		e.t.Fatalf("start: %d %v", code, r)
	}
	return r["id"].(string)
}

func TestExamFlow(t *testing.T) {
	e := setup(t)
	id := startMini(e)

	if code, r := e.call("POST", "/aptitude/exams", map[string]any{"template": "mini"}); code != 409 || r["active"] != id {
		t.Fatalf("second exam should conflict: %d %v", code, r)
	}
	if code, _ := e.call("GET", "/aptitude/exams/"+id+"/result", nil); code != 409 {
		t.Fatalf("result before submit: %d", code)
	}

	code, g := e.call("GET", "/aptitude/exams/"+id, nil)
	if code != 200 {
		t.Fatalf("get: %d", code)
	}
	qs := g["questions"].([]any)
	if len(qs) != 8 {
		t.Fatalf("%d questions", len(qs))
	}
	for _, qq := range qs {
		if _, leaked := qq.(map[string]any)["correct_index"]; leaked {
			t.Fatal("the answer key leaked into a running exam")
		}
	}

	// Answer: first 5 correct, 2 wrong, 1 skipped. The right option is found via the DB key; the
	// client only ever sends the canonical index of the option it picked.
	right, wrong := 0, 0
	for i, qq := range qs {
		qm := qq.(map[string]any)
		qid := qm["id"].(string)
		var key int
		_ = e.pool.QueryRow(context.Background(), `SELECT correct_index FROM apt_questions WHERE id=$1`, qid).Scan(&key)
		var chosen int
		switch {
		case i < 5:
			chosen, right = key, right+1
		case i < 7:
			chosen, wrong = (key+1)%4, wrong+1
		default:
			continue
		}
		if code, r := e.call("PUT", "/aptitude/exams/"+id+"/answers/"+qid, map[string]any{"chosen": chosen, "time_ms": 3000}); code != 204 {
			t.Fatalf("save: %d %v", code, r)
		}
	}
	if code, _ := e.call("PUT", "/aptitude/exams/"+id+"/answers/"+qs[0].(map[string]any)["id"].(string), map[string]any{"chosen": 77}); code != 400 {
		t.Fatalf("invalid option accepted: %d", code)
	}

	if code, _ := e.call("POST", "/aptitude/exams/"+id+"/submit", nil); code != 200 {
		t.Fatalf("submit: %d", code)
	}
	if code, _ := e.call("POST", "/aptitude/exams/"+id+"/submit", nil); code != 200 {
		t.Fatalf("second submit must be harmless: %d", code)
	}
	code, res := e.call("GET", "/aptitude/exams/"+id+"/result", nil)
	if code != 200 {
		t.Fatalf("result: %d %v", code, res)
	}
	want := float64(right) - 0.25*float64(wrong)
	if res["score"].(float64) != want || int(res["correct"].(float64)) != 5 || int(res["wrong"].(float64)) != 2 || int(res["skipped"].(float64)) != 1 {
		t.Fatalf("score: %v (want %v)", res, want)
	}
	if res["percentile"] != nil {
		t.Fatalf("percentile shown with one attempt: %v", res["percentile"])
	}
	if len(res["questions"].([]any)) != 8 {
		t.Fatal("review is missing questions")
	}

	// Once finished, saving is refused and a new exam can start.
	if code, _ := e.call("PUT", "/aptitude/exams/"+id+"/answers/"+qs[7].(map[string]any)["id"].(string), map[string]any{"chosen": 0}); code != 409 {
		t.Fatalf("late save accepted: %d", code)
	}
	startMini(e)
}

func TestExamExpiry(t *testing.T) {
	e := setup(t)
	id := startMini(e)
	_, g := e.call("GET", "/aptitude/exams/"+id, nil)
	qid := g["questions"].([]any)[0].(map[string]any)["id"].(string)
	if code, _ := e.call("PUT", "/aptitude/exams/"+id+"/answers/"+qid, map[string]any{"chosen": 0}); code != 204 {
		t.Fatalf("save: %d", code)
	}
	// Time runs out while nobody has the exam open: the sweeper closes it.
	if _, err := e.pool.Exec(context.Background(), `UPDATE apt_exam_attempts SET deadline_at = now() - interval '1 minute' WHERE id=$1`, id); err != nil {
		t.Fatal(err)
	}
	if code, _ := e.call("PUT", "/aptitude/exams/"+id+"/answers/"+qid, map[string]any{"chosen": 1}); code != 409 {
		t.Fatalf("save after the deadline accepted: %d", code)
	}
	e.sweep(context.Background())
	code, res := e.call("GET", "/aptitude/exams/"+id+"/result", nil)
	if code != 200 || res["status"] != "expired" {
		t.Fatalf("expected an expired result: %d %v", code, res)
	}
	if int(res["skipped"].(float64))+int(res["correct"].(float64))+int(res["wrong"].(float64)) != 8 {
		t.Fatalf("counts do not add up: %v", res)
	}
}

func TestExamNeedsEnoughQuestions(t *testing.T) {
	e := setup(t)
	if code, _ := e.call("POST", "/aptitude/exams", map[string]any{"custom": map[string]any{"topics": []string{"percentages"}, "count": 30, "minutes": 30}}); code != 422 {
		t.Fatalf("expected 422, got %d", code)
	}
	if code, _ := e.call("POST", "/aptitude/exams", map[string]any{"custom": map[string]any{"count": 2, "minutes": 30}}); code != 400 {
		t.Fatalf("expected 400 for a tiny exam, got %d", code)
	}
	if code, _ := e.call("POST", "/aptitude/exams", map[string]any{"custom": map[string]any{"topics": []string{"percentages"}, "count": 6, "minutes": 10}}); code != 201 {
		t.Fatalf("custom exam: %d", code)
	}
}

func TestModulesAreIsolated(t *testing.T) {
	e := setup(t)
	ctx := context.Background()

	// Each module lists only its own topics and templates.
	_, apt := e.call("GET", "/aptitude", nil)
	for _, tp := range apt["topics"].([]any) {
		if tp.(map[string]any)["slug"] == "os-processes" {
			t.Fatal("Aptitude overview lists a Core CS topic")
		}
	}
	_, cs := e.call("GET", "/core-cs", nil)
	topics := cs["topics"].([]any)
	if len(topics) != 1 || topics[0].(map[string]any)["slug"] != "os-processes" {
		t.Fatalf("Core CS topics: %v", topics)
	}
	if code, _ := e.call("GET", "/aptitude/topics/os-processes/next", nil); code != 404 {
		t.Fatalf("a Core CS topic must not open under Aptitude, got %d", code)
	}
	if code, _ := e.call("GET", "/core-cs/topics/percentages/next", nil); code != 404 {
		t.Fatalf("an Aptitude topic must not open under Core CS, got %d", code)
	}

	// An answer in one module never moves the other module's score.
	_, q := e.call("GET", "/core-cs/topics/os-processes/next", nil)
	if code, _ := e.call("POST", "/aptitude/questions/"+q["id"].(string)+"/answer", map[string]any{"chosen": 0, "time_ms": 1000}); code != 200 {
		t.Fatalf("answer: %d", code)
	}
	_, apt = e.call("GET", "/aptitude", nil)
	if apt["score"].(map[string]any)["answered"].(float64) != 0 {
		t.Fatal("a Core CS answer counted toward the Aptitude score")
	}
	_, cs = e.call("GET", "/core-cs", nil)
	if cs["score"].(map[string]any)["answered"].(float64) != 1 {
		t.Fatal("the Core CS score did not count its own answer")
	}

	// An exam only draws from its own module, and a custom exam with no topics does too.
	code, out := e.call("POST", "/core-cs/exams", map[string]any{"custom": map[string]any{"count": 6, "minutes": 10}})
	if code != 201 {
		t.Fatalf("core cs custom exam: %d %v", code, out)
	}
	var n int
	_ = e.pool.QueryRow(ctx, `SELECT count(*) FROM apt_exam_attempts a, unnest(a.question_ids) u(qid)
		JOIN apt_questions q ON q.id = u.qid JOIN apt_topics t ON t.id = q.topic_id JOIN apt_subjects s ON s.id = t.subject_id
		WHERE a.id = $1 AND s.module = 'corecs'`, out["id"]).Scan(&n)
	if n != 6 {
		t.Fatalf("exam drew %d Core CS questions, want 6", n)
	}
	// Aptitude has 12 questions but a Core CS exam of 8 must not borrow them.
	_ = e.pool.QueryRow(ctx, "UPDATE apt_exam_attempts SET status='expired' WHERE id=$1 RETURNING 1", out["id"]).Scan(&n)
	if code, _ := e.call("POST", "/core-cs/exams", map[string]any{"custom": map[string]any{"count": 8, "minutes": 10}}); code != 422 {
		t.Fatalf("Core CS must not borrow Aptitude questions, got %d", code)
	}
	if code, _ := e.call("POST", "/core-cs/exams", map[string]any{"template": "mini"}); code != 404 {
		t.Fatalf("an Aptitude template must not start under Core CS, got %d", code)
	}

	// Retiring "missing" questions for one module leaves the other alone.
	q2 := gen.New(e.pool)
	if _, err := q2.AptRetireMissingQuestions(ctx, gen.AptRetireMissingQuestionsParams{Column1: []string{}, Module: "corecs"}); err != nil {
		t.Fatal(err)
	}
	var active int
	_ = e.pool.QueryRow(ctx, "SELECT count(*) FROM apt_questions WHERE status='active' AND key LIKE 'q-%'").Scan(&active)
	if active != 12 {
		t.Fatalf("seeding Core CS retired Aptitude questions: %d active left", active)
	}
	_ = e.pool.QueryRow(ctx, "SELECT count(*) FROM apt_questions WHERE status='active' AND key LIKE 'cs-%'").Scan(&active)
	if active != 0 {
		t.Fatalf("Core CS questions were not retired: %d active", active)
	}
}
