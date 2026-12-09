package exam

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"math/rand/v2"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"hireready/api/internal/activity"
	"hireready/api/internal/db/gen"
	"hireready/api/internal/httpx"
)

type Handlers struct {
	Pool *pgxpool.Pool
	Q    *gen.Queries
	// Module is the module whose exams List and Start serve ("aptitude", "corecs").
	// Get, SaveAnswer, Submit and Result work on any attempt the user owns.
	Module string
}

type option struct {
	Index int    `json:"index"`
	Text  string `json:"text"`
}

// List returns the ready-made exams, the running exam (if any) and the user's history.
func (h *Handlers) List(c *gin.Context) {
	uid := httpx.UserID(c)
	tpls, err := h.Q.AptExamTemplates(c, h.Module)
	if err != nil {
		httpx.Fail(c, 500, "internal", "Could not load exams")
		return
	}
	hist, err := h.Q.AptExamHistory(c, gen.AptExamHistoryParams{UserID: uid, Module: h.Module})
	if err != nil {
		httpx.Fail(c, 500, "internal", "Could not load exams")
		return
	}
	var active *uuid.UUID
	activeModule := ""
	if a, err := h.Q.AptActiveExam(c, uid); err == nil {
		active, activeModule = &a.ID, a.Module
	}
	type tplDTO struct {
		Slug    string   `json:"slug"`
		Name    string   `json:"name"`
		Desc    string   `json:"description"`
		Topics  []string `json:"topics"`
		Count   int32    `json:"question_count"`
		Seconds int32    `json:"duration_seconds"`
		Correct float64  `json:"marks_correct"`
		Wrong   float64  `json:"marks_wrong"`
	}
	ts := make([]tplDTO, 0, len(tpls))
	for _, t := range tpls {
		ts = append(ts, tplDTO{t.Slug, t.Name, t.Description, t.TopicSlugs, t.QuestionCount, t.DurationSeconds, t.MarksCorrect, t.MarksWrong})
	}
	type histDTO struct {
		ID       uuid.UUID  `json:"id"`
		Title    string     `json:"title"`
		Status   string     `json:"status"`
		Started  time.Time  `json:"started_at"`
		Finished *time.Time `json:"finished_at"`
		Score    float64    `json:"score"`
		Correct  int32      `json:"correct"`
		Wrong    int32      `json:"wrong"`
		Skipped  int32      `json:"skipped"`
	}
	hs := make([]histDTO, 0, len(hist))
	for _, e := range hist {
		hs = append(hs, histDTO{e.ID, e.Title, e.Status, e.StartedAt, e.FinishedAt, e.Score, e.CorrectCount, e.WrongCount, e.SkippedCount})
	}
	c.JSON(200, gin.H{"templates": ts, "active": active, "active_module": activeModule, "history": hs, "marks": gin.H{"correct": 1, "wrong": 0.25}})
}

type startReq struct {
	Template string `json:"template"`
	Custom   *struct {
		Topics  []string `json:"topics"`
		Count   int      `json:"count"`
		Minutes int      `json:"minutes"`
	} `json:"custom"`
}

const (
	minCount, maxCount     = 5, 50
	minMinutes, maxMinutes = 5, 120
)

// Start creates an exam: picks random questions, shuffles their option order, freezes the rules.
func (h *Handlers) Start(c *gin.Context) {
	uid := httpx.UserID(c)
	var r startReq
	if c.ShouldBindJSON(&r) != nil || (r.Template == "") == (r.Custom == nil) {
		httpx.Fail(c, 400, "bad_request", "Choose an exam to start")
		return
	}
	var (
		title      string
		templateID uuid.NullUUID
		topics     []string
		count      int
		seconds    int
		rules      = Rules{Correct: 1, Wrong: 0.25}
	)
	if r.Template != "" {
		t, err := h.Q.AptExamTemplateBySlug(c, gen.AptExamTemplateBySlugParams{Slug: r.Template, Module: h.Module})
		if errors.Is(err, pgx.ErrNoRows) {
			httpx.Fail(c, 404, "not_found", "That exam does not exist")
			return
		}
		if err != nil {
			httpx.Fail(c, 500, "internal", "Could not start the exam")
			return
		}
		title, templateID = t.Name, uuid.NullUUID{UUID: t.ID, Valid: true}
		topics, count, seconds = t.TopicSlugs, int(t.QuestionCount), int(t.DurationSeconds)
		rules = Rules{Correct: t.MarksCorrect, Wrong: t.MarksWrong}
	} else {
		cu := r.Custom
		if cu.Count < minCount || cu.Count > maxCount || cu.Minutes < minMinutes || cu.Minutes > maxMinutes {
			httpx.Fail(c, 400, "bad_request", "Pick 5 to 50 questions and 5 to 120 minutes")
			return
		}
		title, topics, count, seconds = "Custom exam", cu.Topics, cu.Count, cu.Minutes*60
	}
	if topics == nil {
		topics = []string{}
	}

	ids, err := h.Q.AptPickExamQuestions(c, gen.AptPickExamQuestionsParams{Column1: topics, Limit: int32(count), Module: h.Module})
	if err != nil {
		httpx.Fail(c, 500, "internal", "Could not start the exam")
		return
	}
	if len(ids) < count {
		httpx.Fail(c, 422, "not_enough_questions", "There are not enough questions for that exam yet. Try fewer questions or more topics.")
		return
	}
	qs, err := h.Q.AptExamQuestions(c, ids)
	if err != nil {
		httpx.Fail(c, 500, "internal", "Could not start the exam")
		return
	}
	rng := rand.New(rand.NewPCG(rand.Uint64(), rand.Uint64()))
	orders := map[string][]int{}
	for _, q := range qs {
		var texts []string
		if json.Unmarshal(q.Options, &texts) != nil || len(texts) < 2 {
			httpx.Fail(c, 500, "internal", "Could not start the exam")
			return
		}
		orders[q.ID.String()] = ShuffleOptions(texts, rng)
	}
	raw, _ := json.Marshal(orders)

	row, err := h.Q.AptCreateExamAttempt(c, gen.AptCreateExamAttemptParams{
		UserID: uid, TemplateID: templateID, Title: title, QuestionIds: ids, OptionOrders: raw,
		DurationSeconds: int32(seconds), MarksCorrect: rules.Correct, MarksWrong: rules.Wrong, Module: h.Module,
	})
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		a, _ := h.Q.AptActiveExam(c, uid)
		c.AbortWithStatusJSON(409, gin.H{"error": gin.H{"code": "exam_active", "message": "Finish or submit your running exam first"}, "active": a.ID, "active_module": a.Module})
		return
	}
	if err != nil {
		log.Printf("exam start: %v", err)
		httpx.Fail(c, 500, "internal", "Could not start the exam")
		return
	}
	c.JSON(201, gin.H{"id": row.ID})
}

func chosenOrNil(v pgtype.Int4) *int {
	if !v.Valid {
		return nil
	}
	n := int(v.Int32)
	return &n
}

// Get returns a running exam: questions in their frozen order with shuffled options, and no answer key.
func (h *Handlers) Get(c *gin.Context) {
	uid := httpx.UserID(c)
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.Fail(c, 404, "not_found", "Exam not found")
		return
	}
	a, err := h.Q.AptExamAttempt(c, gen.AptExamAttemptParams{ID: id, UserID: uid})
	if errors.Is(err, pgx.ErrNoRows) {
		httpx.Fail(c, 404, "not_found", "Exam not found")
		return
	}
	if err != nil {
		httpx.Fail(c, 500, "internal", "Could not load the exam")
		return
	}
	if a.Status == "in_progress" && !a.ServerNow.Before(a.DeadlineAt) {
		if _, err := h.Finish(c, id, "expired"); err != nil {
			httpx.Fail(c, 500, "internal", "Could not load the exam")
			return
		}
		a.Status = "expired"
	}
	if a.Status != "in_progress" {
		c.JSON(200, gin.H{"id": a.ID, "status": a.Status, "finished": true})
		return
	}

	var orders map[string][]int
	_ = json.Unmarshal(a.OptionOrders, &orders)
	rows, err := h.Q.AptExamQuestions(c, a.QuestionIds)
	if err != nil {
		httpx.Fail(c, 500, "internal", "Could not load the exam")
		return
	}
	byID := map[uuid.UUID]gen.AptExamQuestionsRow{}
	for _, q := range rows {
		byID[q.ID] = q
	}
	type qDTO struct {
		ID      uuid.UUID `json:"id"`
		Stem    string    `json:"stem"`
		Options []option  `json:"options"`
	}
	questions := make([]qDTO, 0, len(a.QuestionIds))
	for _, qid := range a.QuestionIds {
		q := byID[qid]
		var texts []string
		_ = json.Unmarshal(q.Options, &texts)
		opts := make([]option, 0, len(texts))
		for _, i := range orders[qid.String()] {
			if i >= 0 && i < len(texts) {
				opts = append(opts, option{i, texts[i]})
			}
		}
		questions = append(questions, qDTO{qid, q.Stem, opts})
	}
	type ansDTO struct {
		Chosen  *int `json:"chosen"`
		Flagged bool `json:"flagged"`
	}
	ans := map[string]ansDTO{}
	saved, _ := h.Q.AptExamAnswers(c, id)
	for _, s := range saved {
		ans[s.QuestionID.String()] = ansDTO{chosenOrNil(s.ChosenIndex), s.Flagged}
	}
	c.JSON(200, gin.H{
		"id": a.ID, "title": a.Title, "status": a.Status, "questions": questions, "answers": ans,
		"duration_seconds": a.DurationSeconds, "deadline_at": a.DeadlineAt, "server_now": a.ServerNow,
	})
}

type saveReq struct {
	Chosen  *int `json:"chosen"`
	Flagged bool `json:"flagged"`
	TimeMS  int  `json:"time_ms"`
}

// SaveAnswer records one answer. It is refused once the deadline has passed.
func (h *Handlers) SaveAnswer(c *gin.Context) {
	uid := httpx.UserID(c)
	id, err1 := uuid.Parse(c.Param("id"))
	qid, err2 := uuid.Parse(c.Param("qid"))
	var r saveReq
	if err1 != nil || err2 != nil || c.ShouldBindJSON(&r) != nil {
		httpx.Fail(c, 400, "bad_request", "Invalid answer")
		return
	}
	a, err := h.Q.AptExamAttempt(c, gen.AptExamAttemptParams{ID: id, UserID: uid})
	if err != nil {
		httpx.Fail(c, 404, "not_found", "Exam not found")
		return
	}
	var orders map[string][]int
	_ = json.Unmarshal(a.OptionOrders, &orders)
	order, ok := orders[qid.String()]
	if !ok {
		httpx.Fail(c, 404, "not_found", "That question is not in this exam")
		return
	}
	chosen := pgtype.Int4{}
	if r.Chosen != nil {
		valid := false
		for _, i := range order {
			valid = valid || i == *r.Chosen
		}
		if !valid {
			httpx.Fail(c, 400, "bad_request", "Invalid option")
			return
		}
		chosen = pgtype.Int4{Int32: int32(*r.Chosen), Valid: true}
	}
	n, err := h.Q.AptSaveExamAnswer(c, gen.AptSaveExamAnswerParams{
		ID: id, QuestionID: qid, ChosenIndex: chosen, Flagged: r.Flagged, TimeMs: int32(ClampTimeMS(r.TimeMS)), UserID: uid,
	})
	if err != nil {
		httpx.Fail(c, 500, "internal", "Could not save the answer")
		return
	}
	if n == 0 {
		httpx.Fail(c, 409, "time_up", "The exam has ended, so this answer was not saved")
		return
	}
	c.Status(204)
}

// Submit ends the exam now. Submitting twice, or after expiry, is not an error.
func (h *Handlers) Submit(c *gin.Context) {
	uid := httpx.UserID(c)
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.Fail(c, 404, "not_found", "Exam not found")
		return
	}
	if _, err := h.Q.AptExamAttempt(c, gen.AptExamAttemptParams{ID: id, UserID: uid}); err != nil {
		httpx.Fail(c, 404, "not_found", "Exam not found")
		return
	}
	if _, err := h.Finish(c, id, "submitted"); err != nil {
		log.Printf("exam submit: %v", err)
		httpx.Fail(c, 500, "internal", "Could not submit the exam")
		return
	}
	c.JSON(200, gin.H{"id": id})
}

// Finish scores an exam and moves it out of in_progress. Only one caller wins; the rest get false.
func (h *Handlers) Finish(ctx context.Context, id uuid.UUID, status string) (bool, error) {
	a, err := h.Q.AptExamAttemptByID(ctx, id)
	if err != nil {
		return false, err
	}
	if a.Status != "in_progress" {
		return false, nil
	}
	tx, err := h.Pool.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer tx.Rollback(ctx)
	qt := h.Q.WithTx(tx)

	keyRows, err := qt.AptExamQuestionsWithKey(ctx, a.QuestionIds)
	if err != nil {
		return false, err
	}
	keyOf := map[uuid.UUID]int{}
	for _, k := range keyRows {
		keyOf[k.ID] = int(k.CorrectIndex)
	}
	saved, err := qt.AptExamAnswers(ctx, id)
	if err != nil {
		return false, err
	}
	pick := map[uuid.UUID]int{}
	for _, s := range saved {
		if s.ChosenIndex.Valid {
			pick[s.QuestionID] = int(s.ChosenIndex.Int32)
		}
	}
	chosen := make([]int, len(a.QuestionIds))
	keys := make([]int, len(a.QuestionIds))
	for i, qid := range a.QuestionIds {
		keys[i] = keyOf[qid]
		chosen[i] = -1
		if p, ok := pick[qid]; ok {
			chosen[i] = p
		}
	}
	t := Score(Rules{Correct: a.MarksCorrect, Wrong: a.MarksWrong}, chosen, keys)
	if _, err := qt.AptFinishExam(ctx, gen.AptFinishExamParams{
		ID: id, Status: status, Score: t.Score, CorrectCount: int32(t.Correct), WrongCount: int32(t.Wrong), SkippedCount: int32(t.Skipped),
	}); errors.Is(err, pgx.ErrNoRows) {
		return false, nil // someone else finished it first
	} else if err != nil {
		return false, err
	}
	for i, qid := range a.QuestionIds {
		if chosen[i] >= 0 {
			if err := qt.AptMarkExamAnswer(ctx, gen.AptMarkExamAnswerParams{AttemptID: id, QuestionID: qid, IsCorrect: pgtype.Bool{Bool: chosen[i] == keys[i], Valid: true}}); err != nil {
				return false, err
			}
		}
	}
	// the day's count and the streak commit with the result (durably): one commit instead of three
	if err := activity.Touch(ctx, qt, a.UserID, func(day time.Time) error {
		return qt.AptBumpDailyExam(ctx, gen.AptBumpDailyExamParams{UserID: a.UserID, ActivityDate: day})
	}); err != nil {
		log.Printf("exam activity: %v", err)
		return false, err
	}
	if err := tx.Commit(ctx); err != nil {
		return false, err
	}
	return true, nil
}

// SweepOnce closes every exam whose deadline (plus a short grace) has passed.
func (h *Handlers) SweepOnce(ctx context.Context) {
	rows, err := h.Q.AptExpiredExams(ctx)
	if err != nil {
		log.Printf("exam sweeper: %v", err)
		return
	}
	for _, r := range rows {
		if _, err := h.Finish(ctx, r.ID, "expired"); err != nil {
			log.Printf("exam sweeper: finish %s: %v", r.ID, err)
		}
	}
}

// RunSweeper closes exams whose deadline passed while nobody had them open.
func (h *Handlers) RunSweeper(ctx context.Context) {
	t := time.NewTicker(30 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			h.SweepOnce(ctx)
		}
	}
}
