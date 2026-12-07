package interview

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"time"

	"github.com/jackc/pgx/v5"

	"hireready/api/internal/db/gen"
)

// Worker runs the background jobs (plan, grade, report) one at a time. One at a time because the GPU serves one
// request well, and because it keeps grading out of the way of a turn that is being spoken.
type Worker struct {
	H *Handlers
}

var retryDelays = []int32{5, 20, 60}

func (w *Worker) Run(ctx context.Context) {
	for ctx.Err() == nil {
		if !w.RunOnce(ctx) {
			sleep(ctx, 700*time.Millisecond)
		}
	}
}

// RunOnce runs one due job and reports whether there was one. A turn being generated has priority on the GPU,
// so while one is in flight nothing is started.
func (w *Worker) RunOnce(ctx context.Context) bool {
	if wait := w.H.BusyFor(ctx); wait > 0 {
		sleep(ctx, wait)
		return true
	}
	job, err := w.H.Q.JobClaim(ctx)
	if err != nil {
		if !errors.Is(err, pgx.ErrNoRows) {
			sleep(ctx, 2*time.Second)
		}
		return false
	}
	w.handle(ctx, job)
	return true
}

// BusyFor says how long background work should hold back for a live interview, or 0 when the model is free.
// Other modules that use the same model ask this too.
func (h *Handlers) BusyFor(ctx context.Context) time.Duration {
	if h.inflight.Load() > 0 {
		return 250 * time.Millisecond
	}
	// While someone is being interviewed, the model stays free for about 15 seconds after each reply. That is when the
	// next answer is most likely to arrive, and a job started then would make the interviewer wait.
	if since := time.Since(time.Unix(0, h.lastTurn.Load())); since < 15*time.Second {
		if n, err := h.Q.InterviewCountActive(ctx); err == nil && n > 0 {
			return 500 * time.Millisecond
		}
	}
	return 0
}

func sleep(ctx context.Context, d time.Duration) {
	select {
	case <-ctx.Done():
	case <-time.After(d):
	}
}

func (w *Worker) handle(ctx context.Context, job gen.InterviewJob) {
	jctx, cancel := context.WithTimeout(ctx, 4*time.Minute)
	defer cancel()
	var err error
	switch job.Kind {
	case "plan":
		err = w.plan(jctx, job)
	case "evaluate":
		err = w.evaluate(jctx, job)
	case "report":
		err = w.report(jctx, job)
	}
	if err == nil {
		_ = w.H.Q.JobDone(ctx, job.ID)
		return
	}
	var wait waitError
	if errors.As(err, &wait) {
		_ = w.H.Q.JobRetry(ctx, gen.JobRetryParams{ID: job.ID, LastError: "waiting", DelaySeconds: int32(wait)})
		return
	}
	log.Printf("interview job %d (%s) attempt %d: %v", job.ID, job.Kind, job.Attempts, err)
	if int(job.Attempts) < len(retryDelays)+1 {
		_ = w.H.Q.JobRetry(ctx, gen.JobRetryParams{ID: job.ID, LastError: err.Error(), DelaySeconds: retryDelays[min(int(job.Attempts)-1, len(retryDelays)-1)]})
		return
	}
	w.giveUp(ctx, job, err)
}

type waitError int32

func (waitError) Error() string { return "waiting for other work" }

// giveUp leaves the interview in a state the page can explain, never in limbo.
func (w *Worker) giveUp(ctx context.Context, job gen.InterviewJob, cause error) {
	_ = w.H.Q.JobFail(ctx, gen.JobFailParams{ID: job.ID, LastError: cause.Error()})
	q := w.H.Q
	switch job.Kind {
	case "plan":
		_ = q.InterviewFail(ctx, gen.InterviewFailParams{ID: job.InterviewID, Error: "The interviewer could not prepare your plan. Please try again."})
	case "evaluate":
		_ = q.EvalUpsert(ctx, gen.EvalUpsertParams{InterviewID: job.InterviewID, TopicIdx: job.TopicIdx.Int32, Status: "failed", Data: mustJSON(map[string]any{"error": "grading failed"})})
	case "report":
		_ = q.InterviewSetReport(ctx, gen.InterviewSetReportParams{ID: job.InterviewID, Report: mustJSON(map[string]any{"overall": nil, "fit": []any{}, "by_topic": []any{}, "next_steps": []any{}, "error": "The summary could not be prepared. Your answers are saved below."})})
	}
	_ = q.EventAdd(ctx, gen.EventAddParams{InterviewID: job.InterviewID, Type: "job_failed", Data: mustJSON(map[string]any{"kind": job.Kind, "error": cause.Error()})})
}

// ---- jobs -------------------------------------------------------------------------------------

func (w *Worker) plan(ctx context.Context, job gen.InterviewJob) error {
	q := w.H.Q
	iv, err := q.InterviewGetAny(ctx, job.InterviewID)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && iv.Status != "planning") {
		return nil
	}
	if err != nil {
		return err
	}
	asked, _ := q.InterviewAsked(ctx, gen.InterviewAskedParams{UserID: iv.UserID, ID: iv.ID})
	began := time.Now()
	resp, err := w.H.Brain.Plan(ctx, PlanReq{JDText: iv.JdText, ResumeText: iv.ResumeText, Kind: iv.Kind, Questions: int(iv.QuestionCount), Level: iv.Level, Avoid: nonNil(asked)})
	if err != nil {
		return err
	}
	if len(resp.Topics) < 4 {
		return fmt.Errorf("plan has only %d topics", len(resp.Topics))
	}
	for i := range resp.Topics {
		resp.Topics[i].Enabled = true
		resp.Topics[i].ID = i
	}
	if resp.Warnings == nil {
		resp.Warnings = []string{}
	}
	if err := q.InterviewSetPlan(ctx, gen.InterviewSetPlanParams{ID: iv.ID, Analysis: resp.Analysis, Topics: mustJSON(resp.Topics), Warnings: mustJSON(resp.Warnings), RoleTitle: roleOf(resp.Analysis)}); err != nil {
		return err
	}
	_ = q.EventAdd(ctx, gen.EventAddParams{InterviewID: iv.ID, Type: "plan_ready", Data: mustJSON(map[string]any{"ms": time.Since(began).Milliseconds(), "trace": resp.Trace, "warnings": resp.Warnings})})
	return nil
}

func (w *Worker) evaluate(ctx context.Context, job gen.InterviewJob) error {
	q := w.H.Q
	idx := int(job.TopicIdx.Int32)
	iv, err := q.InterviewGetAny(ctx, job.InterviewID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	topics := parseTopics(iv.Topics)
	if idx >= len(topics) {
		return nil
	}
	t := topics[idx]
	turns, err := q.TurnsForTopic(ctx, gen.TurnsForTopicParams{InterviewID: iv.ID, TopicIdx: int32(idx)})
	if err != nil {
		return err
	}
	answered, ms := false, 0
	var said []string
	for _, tr := range turns {
		if tr.Answer != nil {
			answered = true
			ms += int(tr.AnswerMs)
			if *tr.Answer != "" {
				said = append(said, *tr.Answer)
			}
		}
	}
	if !answered || t.Grading == "none" || len(t.KeyPoints) == 0 {
		reason := "not_answered"
		if answered {
			reason = "not_graded"
		}
		return q.EvalUpsert(ctx, gen.EvalUpsertParams{InterviewID: iv.ID, TopicIdx: int32(idx), Status: "skipped", Data: mustJSON(map[string]any{"reason": reason})})
	}
	req := EvalReq{Question: t.Question, Answer: joinWords(said), KeyPoints: t.KeyPoints, Kind: t.Kind, AnswerMs: ms}
	if t.Grading == "reference" && len(t.Reference) > 2 && string(t.Reference) != "null" {
		req.Reference = t.Reference
	}
	out, err := w.H.Brain.Evaluate(ctx, req)
	if err != nil {
		return err
	}
	var st struct {
		Status string `json:"status"`
	}
	_ = json.Unmarshal(out, &st)
	if st.Status == "failed" {
		return errors.New("the model could not grade this answer")
	}
	if st.Status != "graded" && st.Status != "skipped" {
		st.Status = "graded"
	}
	_ = q.EventAdd(ctx, gen.EventAddParams{InterviewID: iv.ID, Type: "graded", Data: mustJSON(map[string]any{"topic": idx, "status": st.Status})})
	return q.EvalUpsert(ctx, gen.EvalUpsertParams{InterviewID: iv.ID, TopicIdx: int32(idx), Status: st.Status, Data: out})
}

func joinWords(parts []string) string {
	out := ""
	for i, p := range parts {
		if i > 0 {
			out += " "
		}
		out += p
	}
	return out
}

func (w *Worker) report(ctx context.Context, job gen.InterviewJob) error {
	q := w.H.Q
	iv, err := q.InterviewGetAny(ctx, job.InterviewID)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && iv.Status != "finishing") {
		return nil
	}
	if err != nil {
		return err
	}
	// wait for the grading to catch up, but never longer than 5 minutes
	if n, _ := q.JobPendingEvals(ctx, iv.ID); n > 0 && time.Since(job.CreatedAt) < 5*time.Minute {
		return waitError(3)
	}
	topics := parseTopics(iv.Topics)
	evals, _ := q.EvalsForInterview(ctx, iv.ID)
	ev := map[int]gen.EvalsForInterviewRow{}
	for _, e := range evals {
		ev[int(e.TopicIdx)] = e
	}
	turns, _ := q.TurnsForInterview(ctx, iv.ID)
	answered := map[int]bool{}
	asked := map[int]bool{}
	for _, t := range turns {
		asked[int(t.TopicIdx)] = true
		if t.Answer != nil {
			answered[int(t.TopicIdx)] = true
		}
	}
	rt := []map[string]any{}
	for i, t := range topics {
		if !asked[i] || t.Kind == "closing" {
			continue
		}
		row := map[string]any{"topic_id": i, "kind": t.Kind, "answered": answered[i], "eval": nil}
		if e, ok := ev[i]; ok && e.Status == "graded" {
			var d any
			if json.Unmarshal(e.Data, &d) == nil {
				row["eval"] = d
			}
		}
		rt = append(rt, row)
	}
	minutes := 0.0
	if iv.StartedAt != nil && iv.EndedAt != nil {
		minutes = iv.EndedAt.Sub(*iv.StartedAt).Minutes()
	}
	out, err := w.H.Brain.Report(ctx, ReportReq{Topics: topics, Turns: rt, Requirements: requirementsOf(iv.Analysis), Claims: claimsOf(iv.Analysis),
		Minutes: minutes, PlannedMinutes: float64(iv.PlannedSeconds) / 60})
	if err != nil {
		return err
	}
	if err := q.InterviewSetReport(ctx, gen.InterviewSetReportParams{ID: iv.ID, Report: out}); err != nil {
		return err
	}
	_ = q.EventAdd(ctx, gen.EventAddParams{InterviewID: iv.ID, Type: "report_ready", Data: mustJSON(map[string]any{})})
	return nil
}

// RunSweeper ends interviews nobody has touched for 10 minutes (the connection was lost and not resumed) and
// grades what was answered.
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

func (h *Handlers) SweepOnce(ctx context.Context) {
	ids, err := h.Q.InterviewStale(ctx)
	if err != nil {
		return
	}
	for _, id := range ids {
		if iv, err := h.Q.InterviewGetAny(ctx, id); err == nil {
			h.finish(ctx, iv, "idle_timeout")
		}
	}
}
