package resume

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"time"

	"github.com/jackc/pgx/v5"

	"hireready/api/internal/db/gen"
)

// Waits before the second and third try of one part.
var retryDelays = []int32{3, 10}

// Run writes suggestions in the background, one part of one resume at a time, so a live interview can cut in between.
func (h *Handlers) Run(ctx context.Context) {
	for ctx.Err() == nil {
		if !h.RunOnce(ctx) {
			sleep(ctx, 700*time.Millisecond)
		}
	}
}

func sleep(ctx context.Context, d time.Duration) {
	select {
	case <-ctx.Done():
	case <-time.After(d):
	}
}

// RunOnce writes one due part and reports whether there was one.
func (h *Handlers) RunOnce(ctx context.Context) bool {
	if h.Busy != nil {
		if wait := h.Busy(ctx); wait > 0 {
			sleep(ctx, wait)
			return true
		}
	}
	job, err := h.Q.CheckClaim(ctx)
	if err != nil {
		if !errors.Is(err, pgx.ErrNoRows) {
			sleep(ctx, 2*time.Second)
		}
		return false
	}
	row, err := h.Q.CheckGet(ctx, gen.CheckGetParams{ID: job.ID, UserID: job.UserID})
	if err != nil {
		return true // deleted meanwhile; a lock left behind expires on its own
	}
	h.write(ctx, row)
	return true
}

type written struct {
	Suggestions []json.RawMessage `json:"suggestions"`
	Failed      bool              `json:"failed"`
}

func (h *Handlers) write(ctx context.Context, row gen.CheckGetRow) {
	k := row.ResumeCheck
	pending, failed := []string{}, []string{}
	_ = json.Unmarshal(k.Pending, &pending)
	_ = json.Unmarshal(k.Failed, &failed)
	out := gen.CheckProgressParams{ID: k.ID, Suggestions: k.Suggestions, Status: "writing"}

	if len(pending) > 0 {
		var got written
		err := h.Brain.PostJSON(ctx, "/resume/write", map[string]any{"doc": row.Doc, "keywords": k.Keywords, "role": k.RoleTitle, "unit": pending[0]}, &got, 3*time.Minute)
		if err != nil {
			log.Printf("resume check %s part %s attempt %d: %v", k.ID, pending[0], k.Attempts+1, err)
		}
		switch {
		case (err != nil || got.Failed) && int(k.Attempts) < len(retryDelays):
			out.Attempts, out.DelaySeconds = k.Attempts+1, retryDelays[k.Attempts]
		default:
			if err != nil || got.Failed {
				failed = append(failed, pending[0]) // kept, so the person can ask again
			}
			out.Suggestions = merge(k.Suggestions, got.Suggestions)
			pending = pending[1:]
		}
	}
	if len(pending) == 0 {
		out.Status = "done"
		if len(failed) > 0 {
			out.Status = "offline"
		}
	}
	out.Pending, out.Failed = mustJSON(pending), mustJSON(failed)
	if err := h.Q.CheckProgress(ctx, out); err != nil && ctx.Err() == nil {
		log.Printf("resume check %s: saving suggestions: %v", k.ID, err)
	}
}

// merge adds suggestions not already there, so a part written twice is harmless.
func merge(have json.RawMessage, more []json.RawMessage) json.RawMessage {
	var list []json.RawMessage
	_ = json.Unmarshal(have, &list)
	id := func(m json.RawMessage) string {
		var s struct {
			ID string `json:"id"`
		}
		_ = json.Unmarshal(m, &s)
		return s.ID
	}
	seen := map[string]bool{}
	for _, m := range list {
		seen[id(m)] = true
	}
	for _, m := range more {
		if !seen[id(m)] {
			list = append(list, m)
			seen[id(m)] = true
		}
	}
	if list == nil {
		return json.RawMessage("[]")
	}
	return mustJSON(list)
}
