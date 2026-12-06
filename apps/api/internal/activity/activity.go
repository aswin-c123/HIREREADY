// Package activity records "the user did something today" for the streak and the activity grid.
package activity

import (
	"context"
	"time"

	"github.com/google/uuid"

	"hireready/api/internal/db/gen"
	"hireready/api/internal/dsa"
)

// Touch runs bump with today's date in the user's timezone, then extends the streak.
func Touch(ctx context.Context, q *gen.Queries, uid uuid.UUID, bump func(day time.Time) error) error {
	u, err := q.GetUser(ctx, uid)
	if err != nil {
		return err
	}
	loc, err := time.LoadLocation(u.Timezone)
	if err != nil {
		loc = time.UTC
	}
	today := dsa.DateIn(time.Now(), loc)
	if err := bump(today); err != nil {
		return err
	}
	streak := dsa.NextStreak(u.LastActiveDate, u.CurrentStreak, today)
	return q.SetStreak(ctx, gen.SetStreakParams{ID: uid, CurrentStreak: streak, LastActiveDate: &today})
}
