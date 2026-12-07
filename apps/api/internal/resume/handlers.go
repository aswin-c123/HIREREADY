// Package resume is the resume review: upload a resume and a job, see the match estimate, tick the suggestions that
// are true, download the new file. The Go API owns what is stored; the brain reads, scores, writes and renders.
package resume

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"path"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"hireready/api/internal/db/gen"
	"hireready/api/internal/httpx"
	"hireready/api/internal/interview"
)

const (
	maxFile    = 5 << 20
	maxResumes = 10
	maxChecks  = 40
)

type Handlers struct {
	Q     *gen.Queries
	Brain *interview.Brain
	// Busy says how long to hold back writing because someone is being interviewed on the same model.
	Busy func(context.Context) time.Duration
}

// Register adds the module's routes to a group that already requires a signed in user.
func (h *Handlers) Register(api *gin.RouterGroup) {
	upload := httpx.PerUser(httpx.NewLimiter(10, 10*time.Minute), "Too many resume uploads. Wait a few minutes.")
	check := httpx.PerUser(httpx.NewLimiter(15, time.Hour), "Too many checks in one hour. Please wait a while.")
	tick := httpx.PerUser(httpx.NewLimiter(150, time.Minute), "That is very fast. Wait a moment.")
	file := httpx.PerUser(httpx.NewLimiter(30, time.Minute), "Too many downloads. Wait a moment.")
	api.GET("/resume", h.Overview)
	api.POST("/resume/files", upload, h.Upload)
	api.POST("/resume/text", upload, h.Paste)
	api.GET("/resume/files/:id/original", file, h.Original)
	api.DELETE("/resume/files/:id", h.DeleteResume)
	api.POST("/resume/checks", check, h.Create)
	api.GET("/resume/checks/:id", h.Get)
	api.PUT("/resume/checks/:id/choices", tick, h.SaveChoices)
	api.POST("/resume/checks/:id/retry", h.Retry)
	api.GET("/resume/checks/:id/download", file, h.Download)
	api.DELETE("/resume/checks/:id", h.DeleteCheck)
}

func fail(c *gin.Context, status int, code, msg string) { httpx.Fail(c, status, code, msg) }

// brainFail passes on what the brain said about the input, and otherwise says the service is away.
func brainFail(c *gin.Context, err error) {
	var ae *interview.APIError
	if errors.As(err, &ae) && ae.Status == 422 && ae.Message != "" {
		fail(c, 422, ae.Code, ae.Message)
		return
	}
	_ = c.Error(err)
	fail(c, 503, "resume_offline", "The resume service is not available right now. Try again in a moment.")
}

func idParam(c *gin.Context) (uuid.UUID, bool) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		fail(c, 404, "not_found", "Not found")
		return uuid.Nil, false
	}
	return id, true
}

// clean removes what Postgres cannot store.
func clean(s string) string {
	return strings.TrimSpace(strings.ReplaceAll(strings.ToValidUTF8(s, ""), "\x00", ""))
}

var unsafeName = regexp.MustCompile(`[^\p{L}\p{N} ._()-]+`)

func safeName(s, fallback string) string {
	s = strings.TrimSpace(unsafeName.ReplaceAllString(path.Base(strings.ReplaceAll(s, `\`, "/")), ""))
	if r := []rune(s); len(r) > 80 {
		s = string(r[:80])
	}
	if strings.Trim(s, ". ") == "" {
		return fallback
	}
	return s
}

func attach(c *gin.Context, name, mime string, data []byte) {
	c.Header("Content-Disposition", `attachment; filename="`+name+`"`)
	c.Header("Cache-Control", "no-store")
	c.Data(200, mime, data)
}

// ---- resumes ----------------------------------------------------------------------------------

// Overview lists what the person has saved, and whether the AI writer can run now.
func (h *Handlers) Overview(c *gin.Context) {
	uid := httpx.UserID(c)
	files, err := h.Q.ResumeList(c, uid)
	if err != nil {
		fail(c, 500, "internal", "Could not load your resumes")
		return
	}
	checks, err := h.Q.CheckList(c, uid)
	if err != nil {
		fail(c, 500, "internal", "Could not load your checks")
		return
	}
	writer := "ready"
	if st, _ := h.Brain.Status(c); st == "offline" {
		writer = "offline"
	}
	c.JSON(200, gin.H{"resumes": files, "checks": checks, "writer": writer})
}

type readResp struct {
	Text     string          `json:"text"`
	Doc      json.RawMessage `json:"doc"`
	Lost     int             `json:"lost"`
	Words    int             `json:"words"`
	Warnings []string        `json:"warnings"`
	Mime     string          `json:"mime"`
}

func (h *Handlers) room(c *gin.Context) bool {
	n, err := h.Q.ResumeCount(c, httpx.UserID(c))
	if err != nil {
		fail(c, 500, "internal", "Could not save your resume")
		return false
	}
	if n >= maxResumes {
		fail(c, 409, "too_many", "You have 10 saved resumes. Delete one you no longer need first.")
		return false
	}
	return true
}

func (h *Handlers) save(c *gin.Context, name string, file []byte, got readResp) {
	row, err := h.Q.ResumeCreate(c, gen.ResumeCreateParams{UserID: httpx.UserID(c), Name: name, File: file, Mime: got.Mime,
		Body: clean(got.Text), Doc: got.Doc, Lost: int32(got.Lost)})
	if err != nil {
		_ = c.Error(err)
		fail(c, 500, "internal", "Could not save your resume")
		return
	}
	warnings := got.Warnings
	if warnings == nil {
		warnings = []string{}
	}
	c.JSON(201, gin.H{"id": row.ID, "name": name, "created_at": row.CreatedAt, "doc": got.Doc, "lost": got.Lost, "warnings": warnings})
}

// Upload reads a PDF or Word file and keeps it with its text.
func (h *Handlers) Upload(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxFile+1<<20)
	fh, err := c.FormFile("file")
	if err != nil {
		fail(c, 400, "bad_request", "Choose a PDF or Word file")
		return
	}
	if fh.Size > maxFile {
		fail(c, 413, "too_big", "The file is larger than 5 MB.")
		return
	}
	if !h.room(c) {
		return
	}
	f, err := fh.Open()
	if err != nil {
		fail(c, 400, "bad_request", "Could not read the file")
		return
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxFile+1))
	if err != nil {
		fail(c, 400, "bad_request", "Could not read the file")
		return
	}
	var got readResp
	if err := h.Brain.PostFile(c, "/resume/read", data, &got, 40*time.Second); err != nil {
		brainFail(c, err)
		return
	}
	h.save(c, safeName(fh.Filename, "resume"), data, got)
}

// Paste takes the text itself, for files that cannot be read.
func (h *Handlers) Paste(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 200<<10)
	var r struct {
		Text string `json:"text"`
	}
	if c.ShouldBindJSON(&r) != nil {
		fail(c, 400, "bad_request", "Paste your resume text")
		return
	}
	text := clean(r.Text)
	if n := utf8.RuneCountInString(text); n < 200 || n > 20000 {
		fail(c, 422, "length", "Paste your whole resume: between 200 and 20,000 characters.")
		return
	}
	if !h.room(c) {
		return
	}
	var got readResp
	if err := h.Brain.PostJSON(c, "/resume/parse", gin.H{"text": text}, &got, 20*time.Second); err != nil {
		brainFail(c, err)
		return
	}
	h.save(c, "Pasted resume", nil, got)
}

// Original sends back the file exactly as it was uploaded.
func (h *Handlers) Original(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	f, err := h.Q.ResumeFile(c, gen.ResumeFileParams{ID: id, UserID: httpx.UserID(c)})
	if err != nil {
		fail(c, 404, "not_found", "File not found")
		return
	}
	attach(c, safeName(f.Name, "resume"), f.Mime, f.File)
}

func (h *Handlers) DeleteResume(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	n, err := h.Q.ResumeDelete(c, gen.ResumeDeleteParams{ID: id, UserID: httpx.UserID(c)})
	if err != nil || n == 0 {
		fail(c, 404, "not_found", "Resume not found")
		return
	}
	c.Status(204)
}

// ---- checks -----------------------------------------------------------------------------------

type analysis struct {
	Role        string          `json:"role"`
	Keywords    json.RawMessage `json:"keywords"`
	Score       json.RawMessage `json:"score"`
	Advice      json.RawMessage `json:"advice"`
	Suggestions json.RawMessage `json:"suggestions"`
	Units       []string        `json:"units"`
	Ceiling     int             `json:"ceiling"`
}

func totalOf(score json.RawMessage) int32 {
	var s struct {
		Total int32 `json:"total"`
	}
	_ = json.Unmarshal(score, &s)
	return s.Total
}

func mustJSON(v any) json.RawMessage {
	b, err := json.Marshal(v)
	if err != nil {
		return json.RawMessage("null")
	}
	return b
}

// Create scores a saved resume against a job, and queues the writing of suggestions.
func (h *Handlers) Create(c *gin.Context) {
	uid := httpx.UserID(c)
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 200<<10)
	var r struct {
		ResumeID string `json:"resume_id"`
		Title    string `json:"title"`
		JD       string `json:"jd_text"`
	}
	if c.ShouldBindJSON(&r) != nil {
		fail(c, 400, "bad_request", "Something is missing from the form")
		return
	}
	title, jd := clean(r.Title), clean(r.JD)
	if n := utf8.RuneCountInString(title); n < 2 || n > 120 {
		fail(c, 422, "title", "Type the job title, for example Junior Backend Engineer.")
		return
	}
	if n := utf8.RuneCountInString(jd); n < 40 || n > 20000 {
		fail(c, 422, "jd", "Paste the job description: between 40 and 20,000 characters.")
		return
	}
	rid, err := uuid.Parse(r.ResumeID)
	if err != nil {
		fail(c, 422, "resume", "Choose a resume first.")
		return
	}
	res, err := h.Q.ResumeGet(c, gen.ResumeGetParams{ID: rid, UserID: uid})
	if err != nil {
		fail(c, 404, "not_found", "Resume not found")
		return
	}
	if n, err := h.Q.CheckCount(c, uid); err != nil || n >= maxChecks {
		fail(c, 409, "too_many", "You have 40 saved checks. Delete some old ones first.")
		return
	}
	var a analysis
	if err := h.Brain.PostJSON(c, "/resume/analyze", gin.H{"doc": res.Doc, "title": title, "jd_text": jd}, &a, 30*time.Second); err != nil {
		brainFail(c, err)
		return
	}
	id, err := h.Q.CheckCreate(c, gen.CheckCreateParams{UserID: uid, ResumeID: rid, RoleTitle: a.Role, JdText: jd, Keywords: a.Keywords,
		Report:      mustJSON(gin.H{"score": a.Score, "advice": a.Advice, "ceiling": a.Ceiling}),
		Suggestions: a.Suggestions, Pending: mustJSON(a.Units), Units: int32(len(a.Units)), ScoreOriginal: totalOf(a.Score)})
	if err != nil {
		_ = c.Error(err)
		fail(c, 500, "internal", "Could not save the check")
		return
	}
	c.JSON(201, gin.H{"id": id})
}

func (h *Handlers) load(c *gin.Context) (gen.CheckGetRow, bool) {
	id, ok := idParam(c)
	if !ok {
		return gen.CheckGetRow{}, false
	}
	row, err := h.Q.CheckGet(c, gen.CheckGetParams{ID: id, UserID: httpx.UserID(c)})
	if errors.Is(err, pgx.ErrNoRows) {
		fail(c, 404, "not_found", "Check not found")
		return row, false
	}
	if err != nil {
		fail(c, 500, "internal", "Could not load the check")
		return row, false
	}
	return row, true
}

type preview struct {
	Doc           json.RawMessage `json:"doc"`
	Changed       []string        `json:"changed"`
	MissingBlanks int             `json:"missing_blanks"`
	Score         json.RawMessage `json:"score"`
	Advice        json.RawMessage `json:"advice"`
	Ceiling       int             `json:"ceiling"`
	Text          string          `json:"text"`
}

func (h *Handlers) preview(ctx context.Context, row gen.CheckGetRow, choices json.RawMessage) (preview, error) {
	k := row.ResumeCheck
	var out preview
	err := h.Brain.PostJSON(ctx, "/resume/preview", gin.H{"doc": row.Doc, "keywords": k.Keywords, "role": k.RoleTitle,
		"suggestions": k.Suggestions, "choices": choices}, &out, 20*time.Second)
	return out, err
}

func (h *Handlers) Get(c *gin.Context) {
	row, ok := h.load(c)
	if !ok {
		return
	}
	k := row.ResumeCheck
	p, err := h.preview(c, row, k.Choices)
	if err != nil {
		brainFail(c, err)
		return
	}
	var pending []string
	_ = json.Unmarshal(k.Pending, &pending)
	c.JSON(200, gin.H{
		"id": k.ID, "resume_id": k.ResumeID, "resume_name": row.ResumeName, "lost": row.Lost, "role": k.RoleTitle, "jd_text": k.JdText,
		"created_at": k.CreatedAt, "status": k.Status, "progress": gin.H{"done": int(k.Units) - len(pending), "total": k.Units},
		"original": k.Report, "original_doc": row.Doc, "suggestions": k.Suggestions, "choices": k.Choices, "preview": p,
	})
}

// Choices is everything the person has decided about a check.
type Choices struct {
	On      map[string][]string `json:"on"`    // suggestion id -> what they typed into its blanks
	Entry   map[string]string   `json:"entry"` // new line id -> the job or project it goes under
	Project *struct {
		ID     string   `json:"id"`
		Mode   string   `json:"mode"` // built or wip
		Values []string `json:"values"`
	} `json:"project"`
	Edits map[string]string `json:"edits"` // line id -> their own wording
}

func (ch *Choices) tidy() error {
	bad := errors.New("too much")
	if len(ch.On) > 100 || len(ch.Entry) > 100 || len(ch.Edits) > 200 {
		return bad
	}
	values := func(v []string) ([]string, error) {
		if len(v) > 12 {
			return nil, bad
		}
		out := make([]string, len(v))
		for i, s := range v {
			out[i] = clean(s)
			if utf8.RuneCountInString(out[i]) > 60 {
				return nil, bad
			}
		}
		return out, nil
	}
	for id, v := range ch.On {
		out, err := values(v)
		if err != nil || len(id) > 60 {
			return bad
		}
		ch.On[id] = out
	}
	for id, v := range ch.Edits {
		v = clean(v)
		if len(id) > 60 || utf8.RuneCountInString(v) > 900 {
			return bad
		}
		ch.Edits[id] = v
	}
	if p := ch.Project; p != nil {
		if p.Mode != "built" && p.Mode != "wip" {
			return bad
		}
		out, err := values(p.Values)
		if err != nil {
			return bad
		}
		p.Values = out
	}
	return nil
}

// SaveChoices stores what is ticked and answers with the resume and estimate as they now are.
func (h *Handlers) SaveChoices(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 100<<10)
	var ch Choices
	if c.ShouldBindJSON(&ch) != nil || ch.tidy() != nil {
		fail(c, 400, "bad_request", "Those changes could not be saved. Shorten what you typed.")
		return
	}
	row, ok := h.load(c)
	if !ok {
		return
	}
	choices := mustJSON(ch)
	p, err := h.preview(c, row, choices)
	if err != nil {
		brainFail(c, err)
		return
	}
	if err := h.Q.CheckSetChoices(c, gen.CheckSetChoicesParams{ID: row.ResumeCheck.ID, UserID: httpx.UserID(c), Choices: choices, ScoreNow: totalOf(p.Score)}); err != nil {
		fail(c, 500, "internal", "Could not save your changes")
		return
	}
	c.JSON(200, p)
}

// Retry asks the writer again for the parts it could not do while the AI was away.
func (h *Handlers) Retry(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	n, err := h.Q.CheckRetry(c, gen.CheckRetryParams{ID: id, UserID: httpx.UserID(c)})
	if err != nil || n == 0 {
		fail(c, 409, "nothing_to_retry", "There is nothing to write again.")
		return
	}
	c.Status(202)
}

var types = map[string]string{
	"pdf":  "application/pdf",
	"docx": "application/vnd.openxmlformats-officedocument.wordprocessingml.document",
}

// Download writes the new resume. A line with an unfilled blank never leaves the app.
func (h *Handlers) Download(c *gin.Context) {
	format := c.Query("format")
	mime, known := types[format]
	if !known {
		fail(c, 400, "bad_request", "Choose PDF or Word")
		return
	}
	row, ok := h.load(c)
	if !ok {
		return
	}
	p, err := h.preview(c, row, row.ResumeCheck.Choices)
	if err != nil {
		brainFail(c, err)
		return
	}
	if p.MissingBlanks > 0 {
		fail(c, 409, "blanks", "Some added lines still have blanks. Fill them in, or untick those lines.")
		return
	}
	data, err := h.Brain.PostBytes(c, "/resume/render", gin.H{"doc": p.Doc, "format": format}, 40*time.Second)
	if err != nil {
		brainFail(c, err)
		return
	}
	var doc struct {
		Name string `json:"name"`
	}
	_ = json.Unmarshal(p.Doc, &doc)
	// header values must be plain ASCII
	name := strings.Map(func(r rune) rune {
		if r > 126 {
			return -1
		}
		return r
	}, safeName(doc.Name, "My"))
	attach(c, strings.TrimSpace(name)+" resume."+format, mime, data)
}

func (h *Handlers) DeleteCheck(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	n, err := h.Q.CheckDelete(c, gen.CheckDeleteParams{ID: id, UserID: httpx.UserID(c)})
	if err != nil || n == 0 {
		fail(c, 404, "not_found", "Check not found")
		return
	}
	c.Status(204)
}
