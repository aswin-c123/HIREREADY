// Package interview runs mock interviews. The Go API is the conductor: it owns the state in Postgres and calls the
// brain (a separate Python service) for the parts that need the language model.
package interview

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"strings"
	"sync"
	"time"
)

// Brain is the client for the AI service. Every call has its own timeout.
type Brain struct {
	base string
	key  string
	http *http.Client

	mu        sync.Mutex
	health    Health
	healthAt  time.Time
	healthErr error
}

func NewBrain(base, key string) *Brain {
	return &Brain{base: strings.TrimRight(base, "/"), key: key, http: &http.Client{}}
}

type Health struct {
	OK        bool   `json:"ok"`
	Warm      bool   `json:"warm"`
	Degraded  bool   `json:"degraded"`
	Fake      bool   `json:"fake"`
	Model     string `json:"model"`
	LastError string `json:"last_error"`
}

// Status is "ready", "degraded" (slower than usual) or "offline". Cached for a few seconds.
func (b *Brain) Status(ctx context.Context) (string, Health) {
	b.mu.Lock()
	if time.Since(b.healthAt) < 4*time.Second {
		h := b.health
		b.mu.Unlock()
		return statusOf(h), h
	}
	b.mu.Unlock()
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	var h Health
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, b.base+"/health", nil)
	if resp, err := b.http.Do(req); err == nil {
		defer resp.Body.Close()
		if resp.StatusCode == 200 {
			_ = json.NewDecoder(resp.Body).Decode(&h)
		}
	}
	b.mu.Lock()
	b.health, b.healthAt = h, time.Now()
	b.mu.Unlock()
	return statusOf(h), h
}

func statusOf(h Health) string {
	switch {
	case !h.OK:
		return "offline"
	case h.Degraded || !h.Warm:
		return "degraded"
	}
	return "ready"
}

// ---- request and response shapes (they mirror apps/brain/brain/app.py) ----

type PlanReq struct {
	JDText     string   `json:"jd_text"`
	ResumeText string   `json:"resume_text"`
	Kind       string   `json:"kind"`
	Questions  int      `json:"questions"`
	Level      string   `json:"level"`
	Avoid      []string `json:"avoid"` // bank question ids asked before
}

type PlanResp struct {
	Analysis json.RawMessage   `json:"analysis"`
	Topics   []Topic           `json:"topics"`
	Warnings []string          `json:"warnings"`
	Trace    []json.RawMessage `json:"trace"`
}

type TopicIn struct {
	Title     string   `json:"title"`
	Question  string   `json:"question"`
	Kind      string   `json:"kind"`
	KeyPoints []string `json:"key_points"`
	FollowUp  string   `json:"follow_up"`
}

type Msg struct {
	Role string `json:"role"`
	Text string `json:"text"`
}

type TurnReq struct {
	Role            string    `json:"role"`
	Claims          []string  `json:"claims"`
	Topics          []TopicIn `json:"topics"`
	Idx             int       `json:"idx"`
	CurrentQuestion string    `json:"current_question"`
	FollowupsUsed   int       `json:"followups_used"`
	ClarifiesUsed   int       `json:"clarifies_used"`
	History         []Msg     `json:"history"`
	Answer          string    `json:"answer"`
	ElapsedS        float64   `json:"elapsed_s"`
	BudgetS         float64   `json:"budget_s"`
}

type TurnResult struct {
	Action    string            `json:"action"`
	Say       string            `json:"say"`
	TargetIdx int               `json:"target_idx"`
	Flags     []string          `json:"flags"`
	Trace     []json.RawMessage `json:"trace"`
}

type EvalReq struct {
	Question  string          `json:"question"`
	Answer    string          `json:"answer"`
	KeyPoints []string        `json:"key_points"`
	Kind      string          `json:"kind"`
	Reference json.RawMessage `json:"reference,omitempty"`
	AnswerMs  int             `json:"answer_ms"`
}

type ReportReq struct {
	Topics         []Topic           `json:"topics"`
	Turns          []map[string]any  `json:"turns"`
	Requirements   []json.RawMessage `json:"requirements"`
	Claims         []string          `json:"claims"`
	Minutes        float64           `json:"minutes"`
	PlannedMinutes float64           `json:"planned_minutes"`
}

type ExtractResp struct {
	Text     string   `json:"text"`
	Pages    int      `json:"pages"`
	Words    int      `json:"words"`
	Warnings []string `json:"warnings"`
}

// APIError is an error the brain reported on purpose, with a message safe to show.
type APIError struct {
	Status  int
	Code    string
	Message string
}

func (e *APIError) Error() string { return fmt.Sprintf("brain %d %s: %s", e.Status, e.Code, e.Message) }

func (b *Brain) newReq(ctx context.Context, path string, body io.Reader, ctype string) (*http.Request, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, b.base+path, body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", ctype)
	req.Header.Set("X-Internal-Key", b.key)
	return req, nil
}

// post sends a request and returns the body. An error the brain reported on purpose comes back as *APIError.
func (b *Brain) post(ctx context.Context, path string, body io.Reader, ctype string, timeout time.Duration) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	req, err := b.newReq(ctx, path, body, ctype)
	if err != nil {
		return nil, err
	}
	resp, err := b.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 400 {
		var e struct {
			Error struct{ Code, Message string } `json:"error"`
		}
		_ = json.Unmarshal(data, &e)
		return nil, &APIError{resp.StatusCode, e.Error.Code, e.Error.Message}
	}
	return data, nil
}

func (b *Brain) postJSON(ctx context.Context, path string, in, out any, timeout time.Duration) error {
	buf, err := json.Marshal(in)
	if err != nil {
		return err
	}
	data, err := b.post(ctx, path, bytes.NewReader(buf), "application/json", timeout)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, out)
}

// PostJSON, PostBytes and PostFile are for other modules that use the same AI service.
func (b *Brain) PostJSON(ctx context.Context, path string, in, out any, timeout time.Duration) error {
	return b.postJSON(ctx, path, in, out, timeout)
}

// PostBytes sends JSON and returns whatever comes back, for a generated file.
func (b *Brain) PostBytes(ctx context.Context, path string, in any, timeout time.Duration) ([]byte, error) {
	buf, err := json.Marshal(in)
	if err != nil {
		return nil, err
	}
	return b.post(ctx, path, bytes.NewReader(buf), "application/json", timeout)
}

// PostFile uploads a file and reads a JSON answer.
func (b *Brain) PostFile(ctx context.Context, path string, data []byte, out any, timeout time.Duration) error {
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, err := mw.CreateFormFile("file", "resume")
	if err != nil {
		return err
	}
	_, _ = fw.Write(data)
	_ = mw.Close()
	body, err := b.post(ctx, path, &buf, mw.FormDataContentType(), timeout)
	if err != nil {
		return err
	}
	return json.Unmarshal(body, out)
}

func (b *Brain) Plan(ctx context.Context, r PlanReq) (PlanResp, error) {
	var out PlanResp
	err := b.postJSON(ctx, "/plan", r, &out, 200*time.Second)
	return out, err
}

func (b *Brain) Evaluate(ctx context.Context, r EvalReq) (json.RawMessage, error) {
	var out json.RawMessage
	err := b.postJSON(ctx, "/evaluate", r, &out, 90*time.Second)
	return out, err
}

func (b *Brain) Report(ctx context.Context, r ReportReq) (json.RawMessage, error) {
	var out json.RawMessage
	err := b.postJSON(ctx, "/report", r, &out, 30*time.Second)
	return out, err
}

// Extract sends a resume file to be read. The file is not kept anywhere.
func (b *Brain) Extract(ctx context.Context, filename string, data []byte) (ExtractResp, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, _ := mw.CreateFormFile("file", "resume")
	_, _ = fw.Write(data)
	_ = mw.Close()
	req, err := b.newReq(ctx, "/extract", &buf, mw.FormDataContentType())
	if err != nil {
		return ExtractResp{}, err
	}
	resp, err := b.http.Do(req)
	if err != nil {
		return ExtractResp{}, err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode == 422 {
		var e struct {
			Error struct{ Code, Message string } `json:"error"`
		}
		_ = json.Unmarshal(body, &e)
		return ExtractResp{}, &APIError{422, e.Error.Code, e.Error.Message}
	}
	if resp.StatusCode >= 400 {
		return ExtractResp{}, &APIError{resp.StatusCode, "brain", string(body[:min(len(body), 160)])}
	}
	var out ExtractResp
	return out, json.Unmarshal(body, &out)
}

// Turn streams the interviewer's next words. onSay gets the full text so far each time it grows or changes.
// It returns an error if the brain never produced a result, and the caller then uses a template question.
func (b *Brain) Turn(ctx context.Context, r TurnReq, onSay func(string)) (TurnResult, error) {
	ctx, cancel := context.WithTimeout(ctx, 40*time.Second)
	defer cancel()
	buf, _ := json.Marshal(r)
	req, err := b.newReq(ctx, "/turn", bytes.NewReader(buf), "application/json")
	if err != nil {
		return TurnResult{}, err
	}
	resp, err := b.http.Do(req)
	if err != nil {
		return TurnResult{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		detail, _ := io.ReadAll(io.LimitReader(resp.Body, 400))
		return TurnResult{}, &APIError{Status: resp.StatusCode, Code: "brain", Message: "turn rejected: " + string(detail)}
	}
	sc := bufio.NewScanner(resp.Body)
	sc.Buffer(make([]byte, 64<<10), 1<<20)
	for sc.Scan() {
		var ev struct {
			Type    string `json:"type"`
			Text    string `json:"text"`
			Message string `json:"message"`
			TurnResult
		}
		if json.Unmarshal(sc.Bytes(), &ev) != nil {
			continue
		}
		switch ev.Type {
		case "say":
			onSay(ev.Text)
		case "result":
			return ev.TurnResult, nil
		case "error":
			return TurnResult{}, errors.New("brain: " + ev.Message)
		}
	}
	if err := sc.Err(); err != nil {
		return TurnResult{}, err
	}
	return TurnResult{}, errors.New("brain: stream ended without a result")
}

// VoiceChecker reports whether the speech service answers, cached for a few seconds.
func VoiceChecker(base string) func(context.Context) bool {
	var mu sync.Mutex
	var at time.Time
	var ok bool
	base = strings.TrimRight(base, "/")
	return func(ctx context.Context) bool {
		mu.Lock()
		defer mu.Unlock()
		if time.Since(at) < 4*time.Second {
			return ok
		}
		ctx, cancel := context.WithTimeout(ctx, time.Second)
		defer cancel()
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, base+"/health", nil)
		resp, err := http.DefaultClient.Do(req)
		ok = err == nil && resp.StatusCode == 200
		if resp != nil {
			resp.Body.Close()
		}
		at = time.Now()
		return ok
	}
}
