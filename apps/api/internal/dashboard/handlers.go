// Package dashboard aggregates a student's progress across modules.
//
// Only the DSA module exists so far. Modules without data are reported as
// not started and are left out of the readiness score, so an unbuilt module
// never drags the score toward zero.
package dashboard

import (
	"math"
	"sort"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"

	"hireready/api/internal/db/gen"
	"hireready/api/internal/dsa"
	"hireready/api/internal/httpx"
)

type Handlers struct{ Q *gen.Queries }

type day struct {
	Date   string `json:"date"`
	Active bool   `json:"active"`
	Count  int32  `json:"count"`
	Today  bool   `json:"today,omitempty"`
	Future bool   `json:"future,omitempty"`
}

type module struct {
	Key    string `json:"key"`
	Label  string `json:"label"`
	Status string `json:"status"` // active | not_started
	Value  string `json:"value,omitempty"`
	Sub    string `json:"sub,omitempty"`
	Href   string `json:"href"`
}

type weak struct {
	Topic   string `json:"topic"`
	Module  string `json:"module"`
	Pct     int    `json:"pct"`
	Display string `json:"display"`
	Meta    string `json:"meta"`
	Href    string `json:"href"`
}

func (h *Handlers) Get(c *gin.Context) {
	uid := httpx.UserID(c)
	u, err := h.Q.GetUser(c, uid)
	if err != nil {
		httpx.Fail(c, 401, "unauthenticated", "Sign in to continue")
		return
	}
	loc, err := time.LoadLocation(u.Timezone)
	if err != nil {
		loc = time.UTC
	}
	now := time.Now()
	today := dsa.DateIn(now, loc)

	totals, err := h.Q.DsaTotals(c, uid)
	if err != nil {
		httpx.Fail(c, 500, "internal", "Could not load the dashboard")
		return
	}

	// streak: a streak whose last day is before yesterday has lapsed
	streak := u.CurrentStreak
	if u.LastActiveDate == nil || u.LastActiveDate.Before(today.AddDate(0, 0, -1)) {
		streak = 0
	}

	// activity: 26 full weeks ending with this week, Monday first
	weekday := (int(today.Weekday()) + 6) % 7 // Monday = 0
	thisMonday := today.AddDate(0, 0, -weekday)
	start := thisMonday.AddDate(0, 0, -7*25)
	rows, err := h.Q.ActivitySince(c, gen.ActivitySinceParams{UserID: uid, ActivityDate: start})
	if err != nil {
		httpx.Fail(c, 500, "internal", "Could not load activity")
		return
	}
	counts := map[string]int32{}
	for _, r := range rows {
		counts[r.ActivityDate.Format("2006-01-02")] = r.ProblemsSolved + r.Submissions + r.McqsAnswered + r.ExamsTaken + r.MatchesPlayed + r.InterviewsCompleted
	}
	activity := make([]day, 0, 182)
	activeDays := 0
	for d := start; !d.After(thisMonday.AddDate(0, 0, 6)); d = d.AddDate(0, 0, 1) {
		k := d.Format("2006-01-02")
		n := counts[k]
		dd := day{Date: k, Count: n, Active: n > 0, Today: d.Equal(today), Future: d.After(today)}
		if dd.Active {
			activeDays++
		}
		activity = append(activity, dd)
	}
	week := activity[len(activity)-7:]

	// DSA module score and an 8-week trend rebuilt from solve dates
	dsaScore := 0
	if totals.Total > 0 {
		dsaScore = int(math.Round(100 * float64(totals.Solved) / float64(totals.Total)))
	}
	solvedAt, _ := h.Q.SolvedDates(c, uid)
	type point struct {
		Week  string `json:"week"`
		Score int    `json:"score"`
	}
	acc, _ := h.Q.AptRecentAccuracy(c, gen.AptRecentAccuracyParams{UserID: uid, Module: "aptitude"})
	csAcc, _ := h.Q.AptRecentAccuracy(c, gen.AptRecentAccuracyParams{UserID: uid, Module: "corecs"})
	aptActive := acc.Answered > 0
	csActive := csAcc.Answered > 0
	dsaTrendActive := totals.Solved > 0
	// one query per module for all eight weeks (it was one query per module per week)
	cutoffs := make([]time.Time, 0, 8)
	for i := 7; i >= 0; i-- {
		end := thisMonday.AddDate(0, 0, -7*i+7)
		cutoffs = append(cutoffs, time.Date(end.Year(), end.Month(), end.Day(), 0, 0, 0, 0, loc))
	}
	asOfRows := map[string][]gen.AptAccuracyAsOfManyRow{}
	for _, m := range []struct {
		active bool
		name   string
	}{{aptActive, "aptitude"}, {csActive, "corecs"}} {
		if m.active {
			asOfRows[m.name], _ = h.Q.AptAccuracyAsOfMany(c, gen.AptAccuracyAsOfManyParams{UserID: uid, Module: m.name, Column3: cutoffs})
		}
	}
	trend := make([]point, 0, 8)
	for i := 7; i >= 0; i-- {
		end := thisMonday.AddDate(0, 0, -7*i+7) // exclusive end of that week, in UTC dates
		n := 0
		for _, t := range solvedAt {
			if t != nil && dsa.DateIn(*t, loc).Before(end) {
				n++
			}
		}
		var parts []int
		if dsaTrendActive && totals.Total > 0 {
			parts = append(parts, int(math.Round(100*float64(n)/float64(totals.Total))))
		}
		for _, m := range []struct {
			active bool
			name   string
		}{{aptActive, "aptitude"}, {csActive, "corecs"}} {
			if !m.active {
				continue
			}
			for _, asOf := range asOfRows[m.name] {
				if int(asOf.Idx) == 8-i && asOf.Answered > 0 { // idx 1 is seven weeks ago, idx 8 is this week
					parts = append(parts, ModuleScore(int(asOf.Correct), int(asOf.Answered)))
				}
			}
		}
		trend = append(trend, point{Week: thisMonday.AddDate(0, 0, -7*i).Format("2006-01-02"), Score: Readiness(parts)})
	}

	recent, _ := h.Q.RecentSubmissions(c, gen.RecentSubmissionsParams{UserID: uid, Limit: 5})
	cont, _ := h.Q.ContinueProblems(c, uid)
	stats, _ := h.Q.TopicSubmitStats(c, uid)

	dsaActive := totals.Solved > 0 || len(recent) > 0
	aptScore := ModuleScore(int(acc.Correct), int(acc.Answered))
	// the latest resume check; an estimate for one job, so it stays out of the readiness average
	atsTile := module{Key: "ats", Label: "ATS score", Status: "not_started", Href: "/resume"}
	if checks, err := h.Q.CheckList(c, uid); err == nil && len(checks) > 0 {
		atsTile.Status, atsTile.Value = "active", itoa(int(checks[0].ScoreNow))+" of 100"
		atsTile.Sub, atsTile.Href = "Estimate, latest check", "/resume/"+checks[0].ID.String()
	}
	modules := []module{
		practiceModule("aptitude", "Aptitude", "/aptitude", acc.Answered, aptScore),
		practiceModule("core_cs", "Core CS", "/core-cs", csAcc.Answered, ModuleScore(int(csAcc.Correct), int(csAcc.Answered))),
		{Key: "dsa", Label: "DSA", Status: "active", Value: itoa(int(totals.Solved)) + " of " + itoa(int(totals.Total)), Sub: "Problems solved", Href: "/dsa"},
		{Key: "arena", Label: "Arena rating", Status: "not_started", Href: "/arena"},
		atsTile,
		{Key: "interview", Label: "Interviews", Status: "not_started", Href: "/interview"},
	}

	readiness := gin.H{"score": nil, "basis": []string{}, "change": nil}
	var parts []int
	basis := []string{}
	if dsaActive {
		parts = append(parts, dsaScore)
		basis = append(basis, "DSA")
	}
	if aptActive {
		parts = append(parts, aptScore)
		basis = append(basis, "Aptitude")
	}
	if csActive {
		parts = append(parts, ModuleScore(int(csAcc.Correct), int(csAcc.Answered)))
		basis = append(basis, "Core CS")
	}
	if len(parts) > 0 {
		readiness = gin.H{"score": Readiness(parts), "basis": basis, "change": trend[7].Score - trend[6].Score}
	}

	var weakAreas []weak
	for _, s := range stats {
		if s.Submissions < 2 {
			continue
		}
		rate := int(math.Round(100 * float64(s.Accepted) / float64(s.Submissions)))
		if rate >= 60 {
			continue
		}
		weakAreas = append(weakAreas, weak{
			Topic: s.Name, Module: "DSA", Pct: rate, Display: itoa(rate) + "%",
			Meta: "DSA. " + itoa(int(s.Accepted)) + " of " + itoa(int(s.Submissions)) + " submissions accepted",
			Href: "/dsa?topic=" + s.Slug,
		})
	}
	for _, m := range []struct{ key, label, path string }{{"aptitude", "Aptitude", "/aptitude"}, {"corecs", "Core CS", "/core-cs"}} {
		weakRows, _ := h.Q.AptWeakTopics(c, gen.AptWeakTopicsParams{UserID: uid, Module: m.key})
		for _, w := range weakRows {
			rate := ModuleScore(int(w.Correct), int(w.Answered))
			weakAreas = append(weakAreas, weak{
				Topic: w.Name, Module: m.label, Pct: rate, Display: itoa(rate) + "%",
				Meta: m.label + ". " + itoa(int(w.Correct)) + " of " + itoa(int(w.Answered)) + " answers correct",
				Href: m.path + "/practice/" + w.Slug,
			})
		}
	}
	sort.Slice(weakAreas, func(i, j int) bool { return weakAreas[i].Pct < weakAreas[j].Pct })
	if len(weakAreas) > 4 {
		weakAreas = weakAreas[:4]
	}
	if weakAreas == nil {
		weakAreas = []weak{}
	}

	c.JSON(200, gin.H{
		"user":        gin.H{"name": u.Name, "timezone": u.Timezone},
		"today":       today.Format("2006-01-02"),
		"streak":      gin.H{"current": streak, "longest": u.LongestStreak, "week": week},
		"readiness":   readiness,
		"trend":       trend,
		"modules":     modules,
		"weak_areas":  weakAreas,
		"continue":    cont,
		"recent":      recent,
		"activity":    activity,
		"active_days": activeDays,
	})
}

func itoa(n int) string { return strconv.Itoa(n) }

// ModuleScore is a percentage rounded to a whole number; zero when nothing was answered.
func ModuleScore(correct, answered int) int {
	if answered <= 0 {
		return 0
	}
	return int(math.Round(100 * float64(correct) / float64(answered)))
}

// Readiness averages the scores of the modules the student has started, equal weight.
// Modules not started are left out, so an unbuilt or unused module never drags the score down.
func Readiness(scores []int) int {
	if len(scores) == 0 {
		return 0
	}
	sum := 0
	for _, s := range scores {
		sum += s
	}
	return int(math.Round(float64(sum) / float64(len(scores))))
}

func practiceModule(key, label, href string, answered int32, score int) module {
	if answered == 0 {
		return module{Key: key, Label: label, Status: "not_started", Href: href}
	}
	return module{Key: key, Label: label, Status: "active", Value: itoa(score) + "%", Sub: "Accuracy, last " + itoa(int(answered)) + " answers", Href: href}
}
