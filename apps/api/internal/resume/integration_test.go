package resume_test

// Integration test for the resume review against a real Postgres and a stand-in brain.
// Set APT_TEST_DATABASE_URL to a scratch database; otherwise the test is skipped.

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"mime/multipart"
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
	"hireready/api/internal/resume"
)

const jd = "Backend Developer. Requirements: Python, Django, REST APIs, PostgreSQL and unit testing in a small team."

type fakeBrain struct {
	srv        *httptest.Server
	writerDown atomic.Bool
}

func newFakeBrain() *fakeBrain {
	fb := &fakeBrain{}
	mux := http.NewServeMux()
	say := func(w http.ResponseWriter, v any) { _ = json.NewEncoder(w).Encode(v) }
	doc := map[string]any{"name": "Asha Verma / <x>", "contact": []string{}, "sections": []any{}}
	read := map[string]any{"text": "Asha Verma\nProjects", "doc": doc, "lost": 0, "words": 2, "warnings": []string{}, "mime": "application/pdf"}
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) { say(w, map[string]any{"ok": true, "warm": true}) })
	mux.HandleFunc("/resume/read", func(w http.ResponseWriter, r *http.Request) {
		f, _, err := r.FormFile("file")
		head := make([]byte, 4)
		if err == nil {
			_, _ = f.Read(head)
		}
		if string(head) != "%PDF" {
			w.WriteHeader(422)
			say(w, map[string]any{"error": map[string]string{"code": "type", "message": "Upload a PDF or a Word (.docx) file."}})
			return
		}
		say(w, read)
	})
	mux.HandleFunc("/resume/parse", func(w http.ResponseWriter, r *http.Request) { say(w, read) })
	mux.HandleFunc("/resume/analyze", func(w http.ResponseWriter, r *http.Request) {
		say(w, map[string]any{"role": "Backend Developer", "keywords": []any{}, "score": map[string]any{"total": 55}, "advice": []any{},
			"suggestions": []any{map[string]any{"id": "n0", "type": "bullet"}}, "units": []string{"summary", "e1"}, "ceiling": 90})
	})
	mux.HandleFunc("/resume/write", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Unit string `json:"unit"`
		}
		_ = json.NewDecoder(r.Body).Decode(&in)
		if in.Unit == "e1" && fb.writerDown.Load() {
			say(w, map[string]any{"suggestions": []any{map[string]any{"id": "r-rule"}}, "failed": true})
			return
		}
		out := []any{map[string]any{"id": "r-" + in.Unit}}
		if in.Unit == "e1" {
			out = append(out, map[string]any{"id": "r-rule"})
		}
		say(w, map[string]any{"suggestions": out, "failed": false})
	})
	mux.HandleFunc("/resume/preview", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Doc     json.RawMessage `json:"doc"`
			Choices resume.Choices  `json:"choices"`
		}
		_ = json.NewDecoder(r.Body).Decode(&in)
		missing := 0
		for _, v := range in.Choices.On {
			if len(v) > 0 && v[0] == "" {
				missing++
			}
		}
		say(w, map[string]any{"doc": in.Doc, "changed": []string{}, "missing_blanks": missing, "score": map[string]any{"total": 55 + 10*len(in.Choices.On)},
			"advice": []any{}, "ceiling": 90, "text": "Asha"})
	})
	mux.HandleFunc("/resume/render", func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte("%PDF-made")) })
	fb.srv = httptest.NewServer(mux)
	return fb
}

type env struct {
	t     *testing.T
	pool  *pgxpool.Pool
	h     *resume.Handlers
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
	_, _ = pool.Exec(ctx, `DELETE FROM resumes`)
	fb := newFakeBrain()
	t.Cleanup(fb.srv.Close)
	h := &resume.Handlers{Q: gen.New(pool), Brain: interview.NewBrain(fb.srv.URL, "k")}
	gin.SetMode(gin.TestMode)
	r := gin.New()
	g := r.Group("", func(c *gin.Context) {
		if id, err := uuid.Parse(c.GetHeader("X-User")); err == nil {
			httpx.SetUser(c, id)
		}
	})
	h.Register(g)
	return &env{t: t, pool: pool, h: h, r: r, fb: fb, users: map[string]uuid.UUID{}}
}

func (e *env) user(name string) uuid.UUID {
	if id, ok := e.users[name]; ok {
		return id
	}
	var id uuid.UUID
	email := fmt.Sprintf("%s-%d@rs.test", name, time.Now().UnixNano())
	if err := e.pool.QueryRow(context.Background(), `INSERT INTO users (email, name) VALUES ($1, 'T') RETURNING id`, email).Scan(&id); err != nil {
		e.t.Fatal(err)
	}
	e.users[name] = id
	return id
}

func (e *env) do(user string, req *http.Request) (*httptest.ResponseRecorder, map[string]any) {
	req.Header.Set("X-User", e.user(user).String())
	w := httptest.NewRecorder()
	e.r.ServeHTTP(w, req)
	var out map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	return w, out
}

func (e *env) call(user, method, path string, body any) (int, map[string]any) {
	b := []byte{}
	if body != nil {
		b, _ = json.Marshal(body)
	}
	req := httptest.NewRequest(method, path, bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	w, out := e.do(user, req)
	return w.Code, out
}

func (e *env) upload(user, name string, data []byte) (int, map[string]any) {
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, _ := mw.CreateFormFile("file", name)
	_, _ = fw.Write(data)
	_ = mw.Close()
	req := httptest.NewRequest("POST", "/resume/files", &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	w, out := e.do(user, req)
	return w.Code, out
}

// write runs the writer until nothing is due, without waiting out the pauses between tries.
func (e *env) write() {
	ctx := context.Background()
	for i := 0; i < 20; i++ {
		_, _ = e.pool.Exec(ctx, `UPDATE resume_checks SET run_after = now() WHERE status = 'writing'`)
		if !e.h.RunOnce(ctx) {
			return
		}
	}
	e.t.Fatal("the writer never finished")
}

func ids(v any) string {
	var out []string
	for _, s := range v.([]any) {
		out = append(out, s.(map[string]any)["id"].(string))
	}
	return strings.Join(out, " ")
}

func TestResumeReview(t *testing.T) {
	e := setup(t)
	pdf := []byte("%PDF-1.4 my resume")

	if code, out := e.upload("asha", "x.txt", []byte("hello")); code != 422 || !strings.Contains(fmt.Sprint(out), "PDF") {
		t.Fatalf("a text file: %d %v", code, out)
	}
	code, up := e.upload("asha", `C:\docs\my "resume".pdf`, pdf)
	if code != 201 || up["name"] != "my resume.pdf" {
		t.Fatalf("upload: %d %v", code, up)
	}
	rid := up["id"].(string)

	w, _ := e.do("asha", httptest.NewRequest("GET", "/resume/files/"+rid+"/original", nil))
	if w.Code != 200 || !bytes.Equal(w.Body.Bytes(), pdf) {
		t.Fatalf("the kept file: %d %q", w.Code, w.Body.String())
	}

	// someone else sees none of it
	if code, _ := e.call("ravi", "POST", "/resume/checks", map[string]any{"resume_id": rid, "title": "Dev", "jd_text": jd}); code != 404 {
		t.Fatalf("another person's resume: %d", code)
	}
	if w, _ := e.do("ravi", httptest.NewRequest("GET", "/resume/files/"+rid+"/original", nil)); w.Code != 404 {
		t.Fatalf("another person's file: %d", w.Code)
	}

	if code, _ := e.call("asha", "POST", "/resume/checks", map[string]any{"resume_id": rid, "title": "Dev", "jd_text": "short"}); code != 422 {
		t.Fatalf("a short job description: %d", code)
	}
	if code, _ := e.call("asha", "POST", "/resume/checks", map[string]any{"resume_id": rid, "title": " ", "jd_text": jd}); code != 422 {
		t.Fatalf("no job title: %d", code)
	}
	code, made := e.call("asha", "POST", "/resume/checks", map[string]any{"resume_id": rid, "title": "Backend Developer", "jd_text": jd})
	if code != 201 {
		t.Fatalf("check: %d %v", code, made)
	}
	path := "/resume/checks/" + made["id"].(string)
	for _, m := range []string{"GET " + path, "DELETE " + path, "GET " + path + "/download?format=pdf"} {
		method, p, _ := strings.Cut(m, " ")
		if code, _ := e.call("ravi", method, p, nil); code != 404 {
			t.Fatalf("another person, %s: %d", m, code)
		}
	}

	// the model is away: the part is tried three times, what needed no model is kept, and it can be asked again
	e.fb.writerDown.Store(true)
	e.write()
	_, got := e.call("asha", "GET", path, nil)
	if got["status"] != "offline" || ids(got["suggestions"]) != "n0 r-summary r-rule" {
		t.Fatalf("writer away: %v %v", got["status"], got["suggestions"])
	}
	e.fb.writerDown.Store(false)
	if code, _ := e.call("asha", "POST", path+"/retry", nil); code != 202 {
		t.Fatalf("retry: %d", code)
	}
	e.write()
	_, got = e.call("asha", "GET", path, nil)
	progress := got["progress"].(map[string]any)
	if got["status"] != "done" || ids(got["suggestions"]) != "n0 r-summary r-rule r-e1" || progress["done"] != progress["total"] {
		t.Fatalf("after retry: %v %v %v", got["status"], got["suggestions"], progress)
	}
	if code, _ := e.call("asha", "POST", path+"/retry", nil); code != 409 {
		t.Fatalf("nothing to retry: %d", code)
	}

	// ticking is stored, a blank blocks the download, and filling it allows it
	if code, _ := e.call("asha", "PUT", path+"/choices", map[string]any{"project": map[string]any{"id": "p", "mode": "lie"}}); code != 400 {
		t.Fatalf("bad choice: %d", code)
	}
	if code, _ := e.call("asha", "PUT", path+"/choices", map[string]any{"on": map[string]any{"n0": []string{strings.Repeat("x", 61)}}}); code != 400 {
		t.Fatalf("too long: %d", code)
	}
	code, p := e.call("asha", "PUT", path+"/choices", map[string]any{"on": map[string]any{"n0": []string{""}}})
	if code != 200 || p["missing_blanks"] != 1.0 {
		t.Fatalf("tick: %d %v", code, p)
	}
	if code, out := e.call("asha", "GET", path+"/download?format=pdf", nil); code != 409 || !strings.Contains(fmt.Sprint(out), "blanks") {
		t.Fatalf("download with a blank: %d %v", code, out)
	}
	e.call("asha", "PUT", path+"/choices", map[string]any{"on": map[string]any{"n0": []string{"40\x00"}}})
	w, _ = e.do("asha", httptest.NewRequest("GET", path+"/download?format=pdf", nil))
	if w.Code != 200 || w.Body.String() != "%PDF-made" || w.Header().Get("Content-Disposition") != `attachment; filename="x resume.pdf"` {
		t.Fatalf("download: %d %q %q", w.Code, w.Body.String(), w.Header().Get("Content-Disposition"))
	}
	if code, _ := e.call("asha", "GET", path+"/download?format=exe", nil); code != 400 {
		t.Fatalf("format: %d", code)
	}
	_, list := e.call("asha", "GET", "/resume", nil)
	row := list["checks"].([]any)[0].(map[string]any)
	if row["score_original"] != 55.0 || row["score_now"] != 65.0 {
		t.Fatalf("scores in the list: %v", row)
	}

	// deleting the resume removes the file and its checks
	if code, _ := e.call("asha", "DELETE", "/resume/files/"+rid, nil); code != 204 {
		t.Fatalf("delete: %d", code)
	}
	if code, _ := e.call("asha", "GET", path, nil); code != 404 {
		t.Fatalf("the check outlived its resume: %d", code)
	}
}
