// Package aptitude serves the Aptitude practice screens: topics, questions, answers and reports.
package aptitude

import (
	"encoding/json"
	"errors"
	"log"
	"math/rand/v2"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"hireready/api/internal/activity"
	"hireready/api/internal/db"
	"hireready/api/internal/db/gen"
	"hireready/api/internal/exam"
	"hireready/api/internal/httpx"
)

type Handlers struct {
	Pool *pgxpool.Pool
	Q    *gen.Queries
	// Module picks which module's subjects, topics and stats these handlers serve.
	Module string
}

type Option struct {
	Index int    `json:"index"` // the option's canonical index; the client sends this back
	Text  string `json:"text"`
}

// ShuffledOptions parses a question's stored options and returns them in a random order.
func ShuffledOptions(raw json.RawMessage, rng *rand.Rand) ([]Option, error) {
	var texts []string
	if err := json.Unmarshal(raw, &texts); err != nil || len(texts) < 2 {
		return nil, errors.New("bad options")
	}
	out := make([]Option, 0, len(texts))
	for _, i := range exam.ShuffleOptions(texts, rng) {
		out = append(out, Option{Index: i, Text: texts[i]})
	}
	return out, nil
}

// noteDTO is a topic's concept note with its source, or nil when the topic has none.
func noteDTO(text, source, url, license string) gin.H {
	if text == "" {
		return nil
	}
	return gin.H{"text": text, "source": source, "url": url, "license": license}
}

type topicDTO struct {
	Slug          string `json:"slug"`
	Name          string `json:"name"`
	Subject       string `json:"subject"`
	QuestionCount int32  `json:"question_count"`
	Answered      int32  `json:"answered"`
	Correct       int32  `json:"correct"`
}

// Overview feeds the Aptitude home screen.
func (h *Handlers) Overview(c *gin.Context) {
	uid := httpx.UserID(c)
	subjects, err := h.Q.AptSubjects(c, h.Module)
	if err != nil {
		httpx.Fail(c, 500, "internal", "Could not load Aptitude")
		return
	}
	topics, err := h.Q.AptTopicsWithStats(c, gen.AptTopicsWithStatsParams{UserID: uid, Module: h.Module})
	if err != nil {
		httpx.Fail(c, 500, "internal", "Could not load Aptitude")
		return
	}
	acc, _ := h.Q.AptRecentAccuracy(c, gen.AptRecentAccuracyParams{UserID: uid, Module: h.Module})
	weak, _ := h.Q.AptWeakTopics(c, gen.AptWeakTopicsParams{UserID: uid, Module: h.Module})
	hist, _ := h.Q.AptExamHistory(c, gen.AptExamHistoryParams{UserID: uid, Module: h.Module})

	type subj struct {
		Slug   string `json:"slug"`
		Name   string `json:"name"`
		IsLive bool   `json:"is_live"`
	}
	ss := make([]subj, 0, len(subjects))
	for _, s := range subjects {
		ss = append(ss, subj{s.Slug, s.Name, s.IsLive})
	}
	ts := make([]topicDTO, 0, len(topics))
	for _, t := range topics {
		ts = append(ts, topicDTO{t.Slug, t.Name, t.SubjectSlug, t.QuestionCount, t.Answered, t.Correct})
	}
	type weakDTO struct {
		Slug     string `json:"slug"`
		Name     string `json:"name"`
		Answered int32  `json:"answered"`
		Correct  int32  `json:"correct"`
	}
	ws := make([]weakDTO, 0, len(weak))
	for _, w := range weak {
		ws = append(ws, weakDTO{w.Slug, w.Name, w.Answered, w.Correct})
	}
	type examDTO struct {
		ID      uuid.UUID `json:"id"`
		Title   string    `json:"title"`
		Status  string    `json:"status"`
		Started time.Time `json:"started_at"`
		Score   float64   `json:"score"`
		Correct int32     `json:"correct"`
	}
	es := []examDTO{}
	for _, e := range hist {
		if e.Status == "in_progress" || len(es) == 3 {
			continue
		}
		es = append(es, examDTO{e.ID, e.Title, e.Status, e.StartedAt, e.Score, e.CorrectCount})
	}
	var scorePct *int
	if acc.Answered > 0 {
		p := int(acc.Correct) * 100 / int(acc.Answered)
		scorePct = &p
	}
	c.JSON(200, gin.H{
		"subjects": ss, "topics": ts, "weak": ws, "recent_exams": es,
		"score": gin.H{"percent": scorePct, "answered": acc.Answered},
	})
}

// NextQuestion serves one question for a topic, options shuffled, without the answer.
func (h *Handlers) NextQuestion(c *gin.Context) {
	uid := httpx.UserID(c)
	t, err := h.Q.AptTopicBySlug(c, gen.AptTopicBySlugParams{Slug: c.Param("slug"), Module: h.Module})
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && !t.IsLive) {
		httpx.Fail(c, 404, "not_found", "That topic is not available yet")
		return
	}
	if err != nil {
		httpx.Fail(c, 500, "internal", "Could not load a question")
		return
	}
	q, err := h.Q.AptNextPracticeQuestion(c, gen.AptNextPracticeQuestionParams{TopicID: t.ID, UserID: uid})
	if errors.Is(err, pgx.ErrNoRows) {
		httpx.Fail(c, 404, "no_questions", "There are no questions in this topic yet")
		return
	}
	if err != nil {
		httpx.Fail(c, 500, "internal", "Could not load a question")
		return
	}
	opts, err := ShuffledOptions(q.Options, rand.New(rand.NewPCG(rand.Uint64(), rand.Uint64())))
	if err != nil {
		log.Printf("aptitude: question %s has bad options", q.ID)
		httpx.Fail(c, 500, "internal", "Could not load a question")
		return
	}
	c.JSON(200, gin.H{"id": q.ID, "stem": q.Stem, "difficulty": q.Difficulty, "options": opts,
		"topic": gin.H{"slug": t.Slug, "name": t.Name, "note": noteDTO(t.Note, t.NoteSource, t.NoteUrl, t.NoteLicense)}})
}

type answerReq struct {
	Chosen int `json:"chosen"`
	TimeMS int `json:"time_ms"`
}

// Answer checks a practice answer and returns the key and the explanation.
func (h *Handlers) Answer(c *gin.Context) {
	uid := httpx.UserID(c)
	qid, err := uuid.Parse(c.Param("id"))
	var r answerReq
	if err != nil || c.ShouldBindJSON(&r) != nil {
		httpx.Fail(c, 400, "bad_request", "Invalid answer")
		return
	}
	q, err := h.Q.AptQuestionByID(c, qid)
	if errors.Is(err, pgx.ErrNoRows) {
		httpx.Fail(c, 404, "not_found", "Question not found")
		return
	}
	if err != nil {
		httpx.Fail(c, 500, "internal", "Could not check the answer")
		return
	}
	var n int
	var texts []string
	_ = json.Unmarshal(q.Options, &texts)
	n = len(texts)
	if r.Chosen < 0 || r.Chosen >= n {
		httpx.Fail(c, 400, "bad_request", "Invalid option")
		return
	}
	correct := int32(r.Chosen) == q.CorrectIndex
	one := int32(0)
	if correct {
		one = 1
	}

	tx, err := h.Pool.Begin(c)
	if err != nil {
		httpx.Fail(c, 500, "internal", "Could not save the answer")
		return
	}
	defer tx.Rollback(c)
	// A practice answer is cheap to lose (see db.RelaxDurability), and the answer, the topic counters, the day's
	// count and the streak now commit together: one commit instead of three.
	if err := db.RelaxDurability(c, tx); err != nil {
		httpx.Fail(c, 500, "internal", "Could not save the answer")
		return
	}
	qt := h.Q.WithTx(tx)
	steps := []error{
		qt.AptInsertPracticeAnswer(c, gen.AptInsertPracticeAnswerParams{UserID: uid, QuestionID: qid, ChosenIndex: int32(r.Chosen), IsCorrect: correct, TimeMs: int32(exam.ClampTimeMS(r.TimeMS))}),
		qt.AptBumpTopicStats(c, gen.AptBumpTopicStatsParams{UserID: uid, TopicID: q.TopicID, Correct: one}),
		qt.AptBumpQuestionCounters(c, gen.AptBumpQuestionCountersParams{ID: qid, CorrectCount: one}),
	}
	for _, e := range steps {
		if e != nil {
			log.Printf("aptitude answer: %v", e)
			httpx.Fail(c, 500, "internal", "Could not save the answer")
			return
		}
	}
	if err := activity.Touch(c, qt, uid, func(day time.Time) error {
		return qt.AptBumpDailyPractice(c, gen.AptBumpDailyPracticeParams{UserID: uid, ActivityDate: day})
	}); err != nil {
		log.Printf("aptitude activity: %v", err)
		httpx.Fail(c, 500, "internal", "Could not save the answer")
		return
	}
	if err := tx.Commit(c); err != nil {
		httpx.Fail(c, 500, "internal", "Could not save the answer")
		return
	}
	c.JSON(200, gin.H{"correct": correct, "correct_index": q.CorrectIndex, "explanation": q.Explanation})
}

var reportReasons = map[string]bool{"wrong_answer": true, "unclear": true, "typo": true, "other": true}

// Report lets a student flag a bad question. Five distinct reports hide it.
func (h *Handlers) Report(c *gin.Context) {
	uid := httpx.UserID(c)
	qid, err := uuid.Parse(c.Param("id"))
	var r struct {
		Reason string `json:"reason"`
		Note   string `json:"note"`
	}
	if err != nil || c.ShouldBindJSON(&r) != nil || !reportReasons[r.Reason] {
		httpx.Fail(c, 400, "bad_request", "Pick a reason for the report")
		return
	}
	note := strings.TrimSpace(r.Note)
	if len([]rune(note)) > 500 {
		note = string([]rune(note)[:500])
	}
	if _, err := h.Q.AptQuestionByID(c, qid); err != nil {
		httpx.Fail(c, 404, "not_found", "Question not found")
		return
	}
	tx, err := h.Pool.Begin(c)
	if err != nil {
		httpx.Fail(c, 500, "internal", "Could not send the report")
		return
	}
	defer tx.Rollback(c)
	qt := h.Q.WithTx(tx)
	_, err = qt.AptInsertReport(c, gen.AptInsertReportParams{QuestionID: qid, UserID: uid, Reason: r.Reason, Note: note})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		c.JSON(200, gin.H{"ok": true, "already": true}) // this user already reported it
		return
	case err != nil:
		httpx.Fail(c, 500, "internal", "Could not send the report")
		return
	}
	if err := qt.AptBumpReportCount(c, qid); err != nil || tx.Commit(c) != nil {
		httpx.Fail(c, 500, "internal", "Could not send the report")
		return
	}
	c.JSON(200, gin.H{"ok": true})
}
