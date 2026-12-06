package exam

import (
	"encoding/json"
	"errors"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"hireready/api/internal/db/gen"
	"hireready/api/internal/httpx"
)

// Result returns the marked exam. Before the exam ends it is refused, so the answer key never leaks early.
func (h *Handlers) Result(c *gin.Context) {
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
		httpx.Fail(c, 500, "internal", "Could not load the result")
		return
	}
	if a.Status == "in_progress" && !a.ServerNow.Before(a.DeadlineAt) {
		if _, err := h.Finish(c, id, "expired"); err != nil {
			httpx.Fail(c, 500, "internal", "Could not load the result")
			return
		}
		if a, err = h.Q.AptExamAttempt(c, gen.AptExamAttemptParams{ID: id, UserID: uid}); err != nil {
			httpx.Fail(c, 500, "internal", "Could not load the result")
			return
		}
	}
	if a.Status == "in_progress" {
		httpx.Fail(c, 409, "exam_running", "The result is available after you submit")
		return
	}

	keyRows, err := h.Q.AptExamQuestionsWithKey(c, a.QuestionIds)
	if err != nil {
		httpx.Fail(c, 500, "internal", "Could not load the result")
		return
	}
	qOf := map[uuid.UUID]gen.AptExamQuestionsWithKeyRow{}
	for _, k := range keyRows {
		qOf[k.ID] = k
	}
	saved, _ := h.Q.AptExamAnswers(c, id)
	ansOf := map[uuid.UUID]gen.AptExamAnswersRow{}
	var totalMS, timed int
	for _, s := range saved {
		ansOf[s.QuestionID] = s
		if s.TimeMs > 0 {
			totalMS += int(s.TimeMs)
			timed++
		}
	}
	var orders map[string][]int
	_ = json.Unmarshal(a.OptionOrders, &orders)

	type review struct {
		ID          uuid.UUID `json:"id"`
		N           int       `json:"n"`
		Stem        string    `json:"stem"`
		Options     []option  `json:"options"`
		Chosen      *int      `json:"chosen"`
		CorrectIdx  int       `json:"correct_index"`
		Verdict     string    `json:"verdict"` // correct | wrong | skipped
		Explanation string    `json:"explanation"`
		TimeMS      int32     `json:"time_ms"`
		Flagged     bool      `json:"flagged"`
	}
	rv := make([]review, 0, len(a.QuestionIds))
	for i, qid := range a.QuestionIds {
		q := qOf[qid]
		var texts []string
		_ = json.Unmarshal(q.Options, &texts)
		opts := []option{}
		for _, oi := range orders[qid.String()] {
			if oi >= 0 && oi < len(texts) {
				opts = append(opts, option{oi, texts[oi]})
			}
		}
		r := review{ID: qid, N: i + 1, Stem: q.Stem, Options: opts, CorrectIdx: int(q.CorrectIndex), Explanation: q.Explanation, Verdict: "skipped"}
		if s, ok := ansOf[qid]; ok {
			r.Chosen, r.TimeMS, r.Flagged = chosenOrNil(s.ChosenIndex), s.TimeMs, s.Flagged
			if r.Chosen != nil {
				r.Verdict = "wrong"
				if *r.Chosen == r.CorrectIdx {
					r.Verdict = "correct"
				}
			}
		}
		rv = append(rv, r)
	}

	answered := int(a.CorrectCount + a.WrongCount)
	var accuracy *int
	if answered > 0 {
		p := int(a.CorrectCount) * 100 / answered
		accuracy = &p
	}
	var avgSec *int
	if timed > 0 {
		s := totalMS / timed / 1000
		avgSec = &s
	}
	var percentile *int
	var attempts int32
	if a.TemplateID.Valid {
		if p, err := h.Q.AptExamPercentile(c, gen.AptExamPercentileParams{TemplateID: a.TemplateID, Score: a.Score}); err == nil {
			attempts = p.Total
			if v, ok := Percentile(int(p.Total), int(p.Below)); ok {
				percentile = &v
			}
		}
	}
	type topicDTO struct {
		Name    string `json:"name"`
		Total   int32  `json:"total"`
		Correct int32  `json:"correct"`
	}
	topics := []topicDTO{}
	if rows, err := h.Q.AptExamTopicBreakdown(c, id); err == nil {
		for _, t := range rows {
			topics = append(topics, topicDTO{t.Name, t.Total, t.Correct})
		}
	}
	var usedSec int
	if a.FinishedAt != nil {
		usedSec = int(a.FinishedAt.Sub(a.StartedAt).Seconds())
	}
	max := float64(len(a.QuestionIds)) * a.MarksCorrect
	c.JSON(200, gin.H{
		"id": a.ID, "title": a.Title, "status": a.Status, "started_at": a.StartedAt, "finished_at": a.FinishedAt,
		"duration_seconds": a.DurationSeconds, "used_seconds": usedSec,
		"score": a.Score, "max_score": max, "correct": a.CorrectCount, "wrong": a.WrongCount, "skipped": a.SkippedCount,
		"accuracy": accuracy, "avg_seconds": avgSec, "is_template": a.TemplateID.Valid,
		"percentile": percentile, "attempts": attempts, "percentile_min_attempts": MinPercentileAttempts,
		"topics": topics, "questions": rv,
	})
}
