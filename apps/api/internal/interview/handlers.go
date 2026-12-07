package interview

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"sync/atomic"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"hireready/api/internal/db/gen"
	"hireready/api/internal/httpx"
)

type Handlers struct {
	Pool  *pgxpool.Pool
	Q     *gen.Queries
	Brain *Brain
	// MaxActive is how many interviews may run at once on this machine (the GPU serves one at a time).
	MaxActive int
	// VoiceURL is only reported to the page, which talks to the voice service itself.
	VoiceAvailable func(context.Context) bool

	lastTurn atomic.Int64 // unix nanoseconds when the interviewer last finished speaking; grading waits a little after it
	inflight atomic.Int32 // turns being generated right now; grading waits for 0 so the GPU serves the turn first
}

func isUnique(err error) bool {
	var pe *pgconn.PgError
	return errors.As(err, &pe) && pe.Code == "23505"
}

func fail(c *gin.Context, status int, code, msg string) { httpx.Fail(c, status, code, msg) }

// ---- views ------------------------------------------------------------------------------------

type topicView struct {
	ID      int    `json:"id"`
	Kind    string `json:"kind"`
	Title   string `json:"title"`
	Source  string `json:"source"`
	Grading string `json:"grading"`
	Why     string `json:"why"`
	Enabled bool   `json:"enabled"`
	Locked  bool   `json:"locked"`
}

type turnView struct {
	TurnID     uuid.UUID `json:"turn_id"`
	Question   string    `json:"question"`
	Kind       string    `json:"kind"` // question, follow_up, clarify, closing
	TopicTitle string    `json:"topic_title"`
	Finished   bool      `json:"finished"`
	Progress   Progress  `json:"progress"`
}

type lineView struct {
	Role string `json:"role"`
	Text string `json:"text"`
}

func (h *Handlers) turnView(topics []Topic, t gen.InterviewTurn, finished bool) turnView {
	kind := t.Kind
	title := ""
	if int(t.TopicIdx) < len(topics) {
		title = topics[t.TopicIdx].Title
		if topics[t.TopicIdx].Kind == "closing" && kind == "question" {
			kind = "closing"
		}
	}
	return turnView{TurnID: t.ID, Question: t.Question, Kind: kind, TopicTitle: title, Finished: finished, Progress: progress(topics, int(t.TopicIdx))}
}

func (h *Handlers) view(ctx context.Context, iv gen.Interview) gin.H {
	topics := parseTopics(iv.Topics)
	tv := make([]topicView, 0, len(topics))
	for i, t := range topics {
		tv = append(tv, topicView{i, t.Kind, t.Title, t.Source, t.Grading, t.Why, t.Enabled, locked(t)})
	}
	var warnings []string
	_ = json.Unmarshal(iv.Warnings, &warnings)
	if warnings == nil {
		warnings = []string{}
	}
	out := gin.H{
		"id": iv.ID, "status": iv.Status, "kind": iv.Kind, "mode": iv.Mode, "role": iv.RoleTitle, "error": iv.Error,
		"analysis": json.RawMessage(iv.Analysis), "topics": tv, "warnings": warnings, "question_count": iv.QuestionCount,
		"planned_seconds": iv.PlannedSeconds, "created_at": iv.CreatedAt, "started_at": iv.StartedAt, "ended_at": iv.EndedAt,
		"awaiting": "", "current": nil, "transcript": []lineView{},
	}
	if iv.Status == "ready" || iv.Status == "planning" {
		out["progress"] = progress(topics, 0)
		return out
	}
	turns, _ := h.Q.TurnsForInterview(ctx, iv.ID)
	lines := make([]lineView, 0, len(turns)*2)
	for _, t := range turns {
		lines = append(lines, lineView{"interviewer", t.Question})
		if t.Answer != nil && *t.Answer != "" {
			lines = append(lines, lineView{"candidate", *t.Answer})
		}
	}
	out["transcript"] = lines
	out["progress"] = progress(topics, int(iv.CurIdx))
	if iv.Status == "active" && len(turns) > 0 {
		last := turns[len(turns)-1]
		out["current"] = h.turnView(topics, last, false)
		if last.Answer == nil {
			out["awaiting"] = "answer"
		} else {
			out["awaiting"] = "question" // the answer was saved but the next question was not: the page asks again
		}
		if iv.StartedAt != nil {
			out["elapsed_seconds"] = int(time.Since(*iv.StartedAt).Seconds())
		}
	}
	return out
}

// ---- status, list -----------------------------------------------------------------------------

// Status says whether an interview can start now, so the page can explain before the user fills anything in.
func (h *Handlers) Status(c *gin.Context) {
	st, hh := h.Brain.Status(c)
	busy := false
	if n, err := h.Q.InterviewCountActive(c); err == nil && int(n) >= h.MaxActive {
		busy = true
	}
	voice := false
	if h.VoiceAvailable != nil {
		voice = h.VoiceAvailable(c)
	}
	c.JSON(200, gin.H{"interviewer": st, "warm": hh.Warm, "voice": voice, "busy": busy})
}

func (h *Handlers) List(c *gin.Context) {
	uid := httpx.UserID(c)
	rows, err := h.Q.InterviewList(c, uid)
	if err != nil {
		fail(c, 500, "internal", "Could not load your interviews")
		return
	}
	type row struct {
		ID      uuid.UUID  `json:"id"`
		Kind    string     `json:"kind"`
		Mode    string     `json:"mode"`
		Status  string     `json:"status"`
		Role    string     `json:"role"`
		Count   int32      `json:"question_count"`
		Created time.Time  `json:"created_at"`
		Ended   *time.Time `json:"ended_at"`
		Overall *float64   `json:"overall"`
	}
	list := make([]row, 0, len(rows))
	for _, r := range rows {
		var o *float64
		if r.Overall >= 0 {
			v := r.Overall
			o = &v
		}
		list = append(list, row{r.ID, r.Kind, r.Mode, r.Status, r.RoleTitle, r.QuestionCount, r.CreatedAt, r.EndedAt, o})
	}
	var open gin.H
	if o, err := h.Q.InterviewOpenForUser(c, uid); err == nil {
		open = gin.H{"id": o.ID, "status": o.Status}
	}
	c.JSON(200, gin.H{"interviews": list, "open": open})
}

// ---- resume file ------------------------------------------------------------------------------

// Resume reads the text out of an uploaded resume. The file is not stored anywhere.
func (h *Handlers) Resume(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 6<<20)
	fh, err := c.FormFile("file")
	if err != nil {
		fail(c, 400, "bad_request", "Choose a PDF or Word file")
		return
	}
	if fh.Size > 5<<20 {
		fail(c, 413, "too_big", "The file is larger than 5 MB.")
		return
	}
	f, err := fh.Open()
	if err != nil {
		fail(c, 400, "bad_request", "Could not read the file")
		return
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, 5<<20+1))
	if err != nil {
		fail(c, 400, "bad_request", "Could not read the file")
		return
	}
	out, err := h.Brain.Extract(c, fh.Filename, data)
	var ae *APIError
	switch {
	case errors.As(err, &ae) && ae.Status == 422:
		fail(c, 422, ae.Code, ae.Message)
	case err != nil:
		fail(c, 503, "interviewer_offline", "The resume reader is not available right now. You can paste your resume text instead.")
	default:
		out.Text = cleanText(out.Text)
		c.JSON(200, out)
	}
}

// ---- create, plan, start ----------------------------------------------------------------------

type createReq struct {
	JD        string `json:"jd_text"`
	Resume    string `json:"resume_text"`
	Kind      string `json:"kind"`
	Mode      string `json:"mode"`
	Questions int    `json:"questions"`
	Level     string `json:"level"`
}

func (h *Handlers) Create(c *gin.Context) {
	uid := httpx.UserID(c)
	var r createReq
	if c.ShouldBindJSON(&r) != nil {
		fail(c, 400, "bad_request", "Add the job description and your resume")
		return
	}
	r.JD, r.Resume = cleanText(r.JD), cleanText(r.Resume)
	if r.Level == "" {
		r.Level = "auto"
	}
	switch {
	case len(r.JD) < 60:
		fail(c, 400, "jd_short", "The job description is too short. Paste the whole posting.")
		return
	case len(r.Resume) < 150:
		fail(c, 400, "resume_short", "Your resume text is too short. Upload your resume or paste more of it.")
		return
	case len(r.JD) > 20000 || len(r.Resume) > 20000:
		fail(c, 400, "too_long", "That text is too long. Keep it under 20,000 characters.")
		return
	case r.Kind != "technical" && r.Kind != "hr" && r.Kind != "mixed":
		fail(c, 400, "bad_request", "Choose an interview type")
		return
	case r.Mode != "voice" && r.Mode != "text":
		fail(c, 400, "bad_request", "Choose voice or text")
		return
	case r.Questions != 10 && r.Questions != 15 && r.Questions != 20:
		fail(c, 400, "bad_request", "Choose 10, 15 or 20 questions")
		return
	case r.Level != "auto" && r.Level != "fresher" && r.Level != "mid" && r.Level != "senior":
		fail(c, 400, "bad_request", "Choose the experience level")
		return
	}
	if st, _ := h.Brain.Status(c); st == "offline" {
		fail(c, 503, "interviewer_offline", "The interviewer is not available right now. Everything else on HireReady still works.")
		return
	}
	if _, err := h.Q.InterviewActiveForUser(c, uid); err == nil {
		fail(c, 409, "active_exists", "You already have an interview running. Resume it or end it first.")
		return
	}
	tx, err := h.Pool.Begin(c)
	if err != nil {
		fail(c, 500, "internal", "Could not start")
		return
	}
	defer tx.Rollback(c)
	q := h.Q.WithTx(tx)
	_, _ = q.InterviewDiscardUnstarted(c, uid) // an earlier plan that was never started is replaced
	id, err := q.InterviewCreate(c, gen.InterviewCreateParams{UserID: uid, Kind: r.Kind, Mode: r.Mode, QuestionCount: int32(r.Questions), JdText: r.JD, ResumeText: r.Resume, Level: r.Level})
	if err == nil {
		err = q.JobEnqueue(c, gen.JobEnqueueParams{InterviewID: id, Kind: "plan"})
	}
	if err == nil {
		err = q.EventAdd(c, gen.EventAddParams{InterviewID: id, Type: "created", Data: mustJSON(gin.H{"kind": r.Kind, "mode": r.Mode, "questions": r.Questions})})
	}
	if err != nil || tx.Commit(c) != nil {
		fail(c, 500, "internal", "Could not start")
		return
	}
	c.JSON(201, gin.H{"id": id})
}

func (h *Handlers) load(c *gin.Context) (gen.Interview, bool) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		fail(c, 404, "not_found", "Interview not found")
		return gen.Interview{}, false
	}
	iv, err := h.Q.InterviewGet(c, gen.InterviewGetParams{ID: id, UserID: httpx.UserID(c)})
	if errors.Is(err, pgx.ErrNoRows) {
		fail(c, 404, "not_found", "Interview not found")
		return gen.Interview{}, false
	}
	if err != nil {
		fail(c, 500, "internal", "Could not load the interview")
		return gen.Interview{}, false
	}
	return iv, true
}

func (h *Handlers) Get(c *gin.Context) {
	iv, ok := h.load(c)
	if !ok {
		return
	}
	c.JSON(200, h.view(c, iv))
}

// SetPlan switches topics on or off before the interview starts.
func (h *Handlers) SetPlan(c *gin.Context) {
	iv, ok := h.load(c)
	if !ok {
		return
	}
	var r struct {
		Off []int `json:"off"`
	}
	if c.ShouldBindJSON(&r) != nil || iv.Status != "ready" {
		fail(c, 409, "not_ready", "The plan can only be changed before the interview starts")
		return
	}
	topics := parseTopics(iv.Topics)
	off := map[int]bool{}
	for _, i := range r.Off {
		if i >= 0 && i < len(topics) && !locked(topics[i]) {
			off[i] = true
		}
	}
	for i := range topics {
		topics[i].Enabled = !off[i]
	}
	n := len(enabledIdx(topics))
	if n < 4 {
		fail(c, 400, "too_few", "Keep at least 4 questions in the interview")
		return
	}
	rows, err := h.Q.InterviewSetEnabled(c, gen.InterviewSetEnabledParams{ID: iv.ID, UserID: iv.UserID, Topics: mustJSON(topics), PlannedSeconds: int32(n * secondsPerQuestion)})
	if err != nil || rows == 0 {
		fail(c, 409, "not_ready", "The plan can only be changed before the interview starts")
		return
	}
	iv.Topics, iv.PlannedSeconds = mustJSON(topics), int32(n*secondsPerQuestion)
	c.JSON(200, h.view(c, iv))
}

const greeting = "Hello, and thanks for joining. I will ask you a few questions about your background and this role. Take your time. Let's begin. "

func (h *Handlers) Start(c *gin.Context) {
	iv, ok := h.load(c)
	if !ok {
		return
	}
	if iv.Status == "active" { // starting twice, for example after a refresh, just shows the running interview
		c.JSON(200, h.view(c, iv))
		return
	}
	if iv.Status != "ready" {
		fail(c, 409, "not_ready", "This interview is not ready to start")
		return
	}
	if st, _ := h.Brain.Status(c); st == "offline" {
		fail(c, 503, "interviewer_offline", "The interviewer is not available right now. Try again in a moment.")
		return
	}
	topics := parseTopics(iv.Topics)
	en := enabledIdx(topics)
	if len(en) < 4 {
		fail(c, 409, "not_ready", "This interview has too few questions")
		return
	}
	tx, err := h.Pool.Begin(c)
	if err != nil {
		fail(c, 500, "internal", "Could not start")
		return
	}
	defer tx.Rollback(c)
	// one lock so two people starting at the same moment cannot both pass the capacity check
	if _, err := tx.Exec(c, `SELECT pg_advisory_xact_lock(4001)`); err != nil {
		fail(c, 500, "internal", "Could not start")
		return
	}
	q := h.Q.WithTx(tx)
	if n, err := q.InterviewCountActive(c); err != nil || int(n) >= h.MaxActive {
		fail(c, 409, "busy", "Another interview is running on this machine. Please try again in a few minutes.")
		return
	}
	first := en[0]
	planned := int32(len(en) * secondsPerQuestion)
	rows, err := q.InterviewActivate(c, gen.InterviewActivateParams{ID: iv.ID, UserID: iv.UserID, CurIdx: int32(first), PlannedSeconds: planned})
	if isUnique(err) {
		fail(c, 409, "active_exists", "You already have an interview running.")
		return
	}
	if err != nil || rows == 0 {
		fail(c, 409, "not_ready", "This interview is not ready to start")
		return
	}
	if _, err := q.TurnInsert(c, gen.TurnInsertParams{InterviewID: iv.ID, Seq: 1, TopicIdx: int32(first), Kind: "question", Question: greeting + topics[first].Question, Flags: mustJSON([]string{})}); err != nil {
		fail(c, 500, "internal", "Could not start")
		return
	}
	_ = q.EventAdd(c, gen.EventAddParams{InterviewID: iv.ID, Type: "started", Data: mustJSON(gin.H{"topics": len(en)})})
	if tx.Commit(c) != nil {
		fail(c, 500, "internal", "Could not start")
		return
	}
	iv, _ = h.Q.InterviewGet(c, gen.InterviewGetParams{ID: iv.ID, UserID: iv.UserID})
	c.JSON(200, h.view(c, iv))
}

// ---- end, delete, report ----------------------------------------------------------------------

func (h *Handlers) End(c *gin.Context) {
	iv, ok := h.load(c)
	if !ok {
		return
	}
	if iv.Status == "active" {
		h.finish(c, iv, "ended_by_user")
		iv, _ = h.Q.InterviewGet(c, gen.InterviewGetParams{ID: iv.ID, UserID: iv.UserID})
	}
	c.JSON(200, h.view(c, iv))
}

// finish ends an active interview once and queues the grading of what was answered, then the report.
func (h *Handlers) finish(ctx context.Context, iv gen.Interview, why string) {
	rows, err := h.Q.InterviewFinish(ctx, iv.ID)
	if err != nil || rows == 0 {
		return // someone else already ended it
	}
	_ = h.Q.EventAdd(ctx, gen.EventAddParams{InterviewID: iv.ID, Type: "finished", Data: mustJSON(gin.H{"why": why})})
	if topics := parseTopics(iv.Topics); int(iv.CurIdx) < len(topics) && topics[iv.CurIdx].Kind != "closing" {
		h.queueEval(ctx, h.Q, iv.ID, int(iv.CurIdx)) // the topic that was running when it ended
	}
	_ = h.Q.JobEnqueue(ctx, gen.JobEnqueueParams{InterviewID: iv.ID, Kind: "report", DelaySeconds: 2})
}

func (h *Handlers) queueEval(ctx context.Context, q *gen.Queries, id uuid.UUID, topicIdx int) {
	_ = q.EvalUpsert(ctx, gen.EvalUpsertParams{InterviewID: id, TopicIdx: int32(topicIdx), Status: "queued", Data: mustJSON(gin.H{})})
	_ = q.JobEnqueue(ctx, gen.JobEnqueueParams{InterviewID: id, Kind: "evaluate", TopicIdx: pgtype.Int4{Int32: int32(topicIdx), Valid: true}})
}

func (h *Handlers) Delete(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		fail(c, 404, "not_found", "Interview not found")
		return
	}
	rows, err := h.Q.InterviewDelete(c, gen.InterviewDeleteParams{ID: id, UserID: httpx.UserID(c)})
	if err != nil {
		fail(c, 500, "internal", "Could not delete")
		return
	}
	if rows == 0 {
		fail(c, 404, "not_found", "Interview not found")
		return
	}
	c.Status(204)
}

type qaView struct {
	Kind     string `json:"kind"`
	Question string `json:"question"`
	Answer   string `json:"answer"`
}

type topicReport struct {
	ID      int             `json:"id"`
	Title   string          `json:"title"`
	Kind    string          `json:"kind"`
	Source  string          `json:"source"`
	Grading string          `json:"grading"`
	QA      []qaView        `json:"qa"`
	Status  string          `json:"status"` // graded, queued, skipped, failed, not_asked
	Eval    json.RawMessage `json:"eval"`
}

func (h *Handlers) Report(c *gin.Context) {
	iv, ok := h.load(c)
	if !ok {
		return
	}
	if iv.Status != "finished" && iv.Status != "finishing" {
		fail(c, 409, "not_finished", "This interview has not finished")
		return
	}
	topics := parseTopics(iv.Topics)
	turns, _ := h.Q.TurnsForInterview(c, iv.ID)
	evals, _ := h.Q.EvalsForInterview(c, iv.ID)
	ev := map[int]gen.EvalsForInterviewRow{}
	for _, e := range evals {
		ev[int(e.TopicIdx)] = e
	}
	byTopic := map[int][]qaView{}
	for _, t := range turns {
		a := ""
		if t.Answer != nil {
			a = *t.Answer
		}
		byTopic[int(t.TopicIdx)] = append(byTopic[int(t.TopicIdx)], qaView{t.Kind, t.Question, a})
	}
	items := []topicReport{}
	pending := 0
	for i, t := range topics {
		qa, asked := byTopic[i]
		if !asked || t.Kind == "closing" {
			continue
		}
		tr := topicReport{ID: i, Title: t.Title, Kind: t.Kind, Source: t.Source, Grading: t.Grading, QA: qa, Status: "queued", Eval: json.RawMessage("null")}
		if e, ok := ev[i]; ok {
			tr.Status, tr.Eval = e.Status, e.Data
		}
		if tr.Status == "queued" {
			pending++
		}
		items = append(items, tr)
	}
	out := gin.H{"id": iv.ID, "status": iv.Status, "role": iv.RoleTitle, "kind": iv.Kind, "mode": iv.Mode, "created_at": iv.CreatedAt, "ended_at": iv.EndedAt,
		"topics": items, "pending": pending, "report": json.RawMessage("null"), "analysis": json.RawMessage(iv.Analysis)}
	if iv.Report != nil {
		out["report"] = json.RawMessage(iv.Report)
	}
	code := 200
	if iv.Status == "finishing" {
		code = 202
	}
	c.JSON(code, out)
}
