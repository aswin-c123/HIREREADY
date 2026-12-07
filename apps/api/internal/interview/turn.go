package interview

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"
	"unicode"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"hireready/api/internal/db/gen"
)

const maxFollowups = 2

type sse struct {
	c *gin.Context
	f http.Flusher
}

func newSSE(c *gin.Context) *sse {
	h := c.Writer.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("Cache-Control", "no-cache, no-transform")
	h.Set("X-Accel-Buffering", "no")
	c.Status(200)
	f, _ := c.Writer.(http.Flusher)
	s := &sse{c, f}
	s.send("open", gin.H{})
	return s
}

func (s *sse) send(event string, data any) {
	b, _ := json.Marshal(data)
	fmt.Fprintf(s.c.Writer, "event: %s\ndata: %s\n\n", event, b)
	if s.f != nil {
		s.f.Flush()
	}
}

func cleanAnswer(s string) string {
	s = strings.Map(func(r rune) rune {
		if r == '\n' || r == '\t' {
			return ' '
		}
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, s)
	s = strings.Join(strings.Fields(s), " ")
	if len(s) > 6000 {
		s = s[:6000]
	}
	return s
}

type turnBody struct {
	TurnID   uuid.UUID `json:"turn_id"`
	Answer   string    `json:"answer"`
	AnswerMs int       `json:"answer_ms"`
}

// Turn takes the candidate's answer and streams the interviewer's next words (server sent events):
//
//	event: say   {"text": "..."}    the full text so far, whenever it grows or is replaced
//	event: done  {turn view}        the saved next question, and whether the interview is over
//	event: error {"message": ...}
//
// Sending the same turn_id again is safe: if the interview already moved on, the next question is replayed, and if
// the answer was saved but the next question was not (a crash), the next question is made again from the saved answer.
func (h *Handlers) Turn(c *gin.Context) {
	iv, ok := h.load(c)
	if !ok {
		return
	}
	var r turnBody
	if c.ShouldBindJSON(&r) != nil {
		fail(c, 400, "bad_request", "Missing answer")
		return
	}
	if iv.Status != "active" {
		fail(c, 409, "not_active", "This interview is not running")
		return
	}
	t, err := h.Q.TurnByID(c, gen.TurnByIDParams{ID: r.TurnID, InterviewID: iv.ID})
	if errors.Is(err, pgx.ErrNoRows) {
		fail(c, 404, "not_found", "That question does not belong to this interview")
		return
	}
	last, err2 := h.Q.TurnLast(c, iv.ID)
	if err != nil || err2 != nil {
		fail(c, 500, "internal", "Could not load the interview")
		return
	}
	topics := parseTopics(iv.Topics)
	enabled := enabledIdx(topics)

	if t.ID != last.ID { // replay
		nextID, err := h.Q.TurnNextAfter(c, gen.TurnNextAfterParams{InterviewID: iv.ID, Seq: t.Seq + 1})
		if err != nil {
			fail(c, 409, "stale", "That question was already answered")
			return
		}
		next, _ := h.Q.TurnByID(c, gen.TurnByIDParams{ID: nextID, InterviewID: iv.ID})
		s := newSSE(c)
		s.send("say", gin.H{"text": next.Question})
		s.send("done", h.turnView(topics, next, false))
		return
	}

	answer := cleanAnswer(r.Answer)
	if last.Answer == nil {
		ms := max(0, min(r.AnswerMs, 600000))
		rows, err := h.Q.TurnAnswer(c, gen.TurnAnswerParams{ID: last.ID, Answer: &answer, AnswerMs: int32(ms)})
		if err != nil {
			fail(c, 500, "internal", "Could not save your answer")
			return
		}
		if rows == 0 {
			fail(c, 409, "busy", "Your answer is already being handled")
			return
		}
		last.Answer = &answer
	} else {
		answer = *last.Answer // retry after a crash: use what was saved
	}
	_ = h.Q.InterviewTouch(c, iv.ID)

	h.inflight.Add(1)
	defer func() {
		h.lastTurn.Store(time.Now().UnixNano())
		h.inflight.Add(-1)
	}()
	s := newSSE(c)
	began := time.Now()

	turns, _ := h.Q.TurnsForInterview(c, iv.ID)
	req := h.brainReq(iv, topics, enabled, last, answer, turns)
	pos := req.Idx

	res, err := h.Brain.Turn(c.Request.Context(), req, func(text string) { s.send("say", gin.H{"text": text}) })
	source := "brain"
	if err != nil || !validResult(res, req) {
		source = "fallback"
		why := "invalid_result"
		if err != nil {
			why = err.Error()
		}
		log.Printf("interview %s: brain turn failed (%s), using the fallback question", iv.ID, why)
		res = fallbackResult(topics, enabled, pos)
		s.send("say", gin.H{"text": res.Say})
		res.Flags = append(res.Flags, "brain_unavailable:"+truncate(why, 80))
	}
	res = enforceRules(res, topics, enabled, pos, req.FollowupsUsed)

	next, finished, err := h.apply(c, iv, topics, enabled, last, res)
	if err != nil {
		s.send("error", gin.H{"message": "Could not save the next question. Try again."})
		return
	}
	_ = h.Q.EventAdd(c, gen.EventAddParams{InterviewID: iv.ID, Type: "turn", Data: mustJSON(gin.H{
		"ms": time.Since(began).Milliseconds(), "action": res.Action, "flags": res.Flags, "source": source, "trace": res.Trace, "say": res.Say})})
	if finished {
		s.send("done", turnView{Question: res.Say, Kind: "closing", Finished: true, Progress: progress(topics, int(last.TopicIdx))})
		return
	}
	s.send("done", h.turnView(topics, next, false))
}

func (h *Handlers) brainReq(iv gen.Interview, topics []Topic, enabled []int, last gen.InterviewTurn, answer string, turns []gen.InterviewTurn) TurnReq {
	in := make([]TopicIn, 0, len(enabled))
	for _, i := range enabled {
		t := topics[i]
		in = append(in, TopicIn{Title: t.Title, Question: t.Question, Kind: t.Kind, KeyPoints: nonNil(t.KeyPoints), FollowUp: t.FollowUp})
	}
	fu, cl := 0, 0
	hist := []Msg{}
	for _, t := range turns {
		if t.TopicIdx == last.TopicIdx {
			switch t.Kind {
			case "follow_up":
				fu++
			case "clarify":
				cl++
			}
		}
		if t.ID == last.ID {
			continue
		}
		hist = append(hist, Msg{"interviewer", t.Question})
		if t.Answer != nil && *t.Answer != "" {
			hist = append(hist, Msg{"candidate", *t.Answer})
		}
	}
	if len(hist) > 6 {
		hist = hist[len(hist)-6:]
	}
	claims := claimsOf(iv.Analysis)
	if len(claims) > 4 {
		claims = claims[:4]
	}
	role := iv.RoleTitle
	if role == "" {
		role = "the role"
	}
	elapsed := 0.0
	if iv.StartedAt != nil {
		elapsed = time.Since(*iv.StartedAt).Seconds()
	}
	return TurnReq{Role: role, Claims: nonNil(claims), Topics: in, Idx: positionOf(enabled, int(last.TopicIdx)), CurrentQuestion: last.Question,
		FollowupsUsed: fu, ClarifiesUsed: cl, History: hist, Answer: answer, ElapsedS: elapsed, BudgetS: float64(iv.PlannedSeconds)}
}

func validResult(r TurnResult, req TurnReq) bool {
	switch r.Action {
	case "follow_up", "clarify", "wrap_up":
		return strings.TrimSpace(r.Say) != ""
	case "next_topic":
		return strings.TrimSpace(r.Say) != "" && r.TargetIdx > req.Idx && r.TargetIdx < len(req.Topics)
	}
	return false
}

// fallbackResult is a plain next question, used when the brain fails. The interview never stops because of the AI.
func fallbackResult(topics []Topic, enabled []int, pos int) TurnResult {
	if pos >= len(enabled)-1 || topics[enabled[pos]].Kind == "closing" {
		return TurnResult{Action: "wrap_up", Say: "Thank you, that is everything from me. I will prepare your feedback now."}
	}
	return TurnResult{Action: "next_topic", TargetIdx: pos + 1, Say: "Thanks for that. " + topics[enabled[pos+1]].Question}
}

// enforceRules checks the brain's choice against the rules that must always hold, whatever the model said.
func enforceRules(r TurnResult, topics []Topic, enabled []int, pos, followups int) TurnResult {
	last := len(enabled) - 1
	if topics[enabled[pos]].Kind == "closing" || pos >= last {
		if r.Action != "wrap_up" {
			return TurnResult{Action: "wrap_up", Say: "Thank you, that is everything from me. I will prepare your feedback now.", Flags: append(r.Flags, "forced_wrap_up")}
		}
		return r
	}
	if r.Action == "wrap_up" || (r.Action == "follow_up" && followups >= maxFollowups) {
		f := fallbackResult(topics, enabled, pos)
		f.Flags = append(r.Flags, "rule_override:"+r.Action)
		return f
	}
	return r
}

// apply saves the next question (or ends the interview) in one transaction and queues grading of a finished topic.
func (h *Handlers) apply(c *gin.Context, iv gen.Interview, topics []Topic, enabled []int, last gen.InterviewTurn, res TurnResult) (gen.InterviewTurn, bool, error) {
	ctx := c.Request.Context()
	if res.Action == "wrap_up" {
		_ = h.Q.EventAdd(ctx, gen.EventAddParams{InterviewID: iv.ID, Type: "closing", Data: mustJSON(gin.H{"say": res.Say})})
		h.finish(ctx, iv, "completed")
		return gen.InterviewTurn{}, true, nil
	}
	tx, err := h.Pool.Begin(ctx)
	if err != nil {
		return gen.InterviewTurn{}, false, err
	}
	defer tx.Rollback(ctx)
	q := h.Q.WithTx(tx)
	topic, kind := last.TopicIdx, "follow_up"
	switch res.Action {
	case "clarify":
		kind = "clarify"
	case "next_topic":
		topic, kind = int32(enabled[res.TargetIdx]), "question"
	}
	ins, err := q.TurnInsert(ctx, gen.TurnInsertParams{InterviewID: iv.ID, Seq: last.Seq + 1, TopicIdx: topic, Kind: kind, Question: res.Say, Flags: mustJSON(res.Flags)})
	if err != nil {
		return gen.InterviewTurn{}, false, err
	}
	if res.Action == "next_topic" {
		if err := q.InterviewSetCurrent(ctx, gen.InterviewSetCurrentParams{ID: iv.ID, CurIdx: topic}); err != nil {
			return gen.InterviewTurn{}, false, err
		}
		if int(last.TopicIdx) < len(topics) && topics[last.TopicIdx].Kind != "closing" {
			h.queueEval(ctx, q, iv.ID, int(last.TopicIdx))
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return gen.InterviewTurn{}, false, err
	}
	return gen.InterviewTurn{ID: ins.ID, InterviewID: iv.ID, Seq: last.Seq + 1, TopicIdx: topic, Kind: kind, Question: res.Say, AskedAt: ins.AskedAt}, false, nil
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}

// nonNil makes sure an empty list is sent as [] and not null, which the brain rejects.
func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}
