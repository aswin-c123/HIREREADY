// Command api is HireReady's REST API.
package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"

	"hireready/api/internal/aptitude"
	"hireready/api/internal/auth"
	"hireready/api/internal/config"
	"hireready/api/internal/dashboard"
	"hireready/api/internal/db"
	"hireready/api/internal/db/gen"
	"hireready/api/internal/dsa"
	"hireready/api/internal/exam"
	"hireready/api/internal/httpx"
	"hireready/api/internal/interview"
	"hireready/api/internal/resume"
	"hireready/api/internal/runnerclient"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatal(err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := db.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Fatal(err)
	}
	defer pool.Close()
	if err := db.Migrate(ctx, pool); err != nil {
		log.Fatal(err)
	}

	q := gen.New(pool)
	runner := runnerclient.New(cfg.RunnerURL)
	authH := auth.NewHandlers(q)
	dsaH := &dsa.Handlers{Pool: pool, Q: q, Runner: runner}
	dashH := &dashboard.Handlers{Q: q}
	// One practice and exam engine serves several modules; each gets its own handlers and routes.
	modules := []struct {
		prefix string
		apt    *aptitude.Handlers
		exam   *exam.Handlers
	}{
		{"/aptitude", &aptitude.Handlers{Pool: pool, Q: q, Module: "aptitude"}, &exam.Handlers{Pool: pool, Q: q, Module: "aptitude"}},
		{"/core-cs", &aptitude.Handlers{Pool: pool, Q: q, Module: "corecs"}, &exam.Handlers{Pool: pool, Q: q, Module: "corecs"}},
	}
	go modules[0].exam.RunSweeper(ctx) // expiry is module independent

	// Mock interview: the API is the conductor, the brain (apps/brain) does the AI work. Background jobs run one at a time.
	ivH := &interview.Handlers{Pool: pool, Q: q, Brain: interview.NewBrain(cfg.BrainURL, string(cfg.JWTSecret)), MaxActive: cfg.MaxInterviews,
		VoiceAvailable: interview.VoiceChecker(cfg.VoiceURL)}
	go (&interview.Worker{H: ivH}).Run(ctx)
	go ivH.RunSweeper(ctx)

	// Resume review shares the brain, and its writing waits while someone is being interviewed.
	rsH := &resume.Handlers{Q: q, Brain: ivH.Brain, Busy: ivH.BusyFor}
	go rsH.Run(ctx)

	if os.Getenv("GIN_MODE") == "" {
		gin.SetMode(gin.ReleaseMode)
	}
	r := gin.New()
	r.Use(gin.Logger(), gin.Recovery())
	_ = r.SetTrustedProxies([]string{"127.0.0.1", "::1"})
	r.MaxMultipartMemory = 4 << 20

	v1 := r.Group("/api/v1")
	v1.GET("/health", func(c *gin.Context) {
		dbOK := pool.Ping(c) == nil
		c.JSON(200, gin.H{"status": "ok", "db": dbOK})
	})

	internal := v1.Group("/auth", auth.Internal(cfg.InternalAuth))
	internal.POST("/register", authH.Register)
	internal.POST("/login", authH.Login)

	api := v1.Group("", auth.Required(cfg.JWTSecret))
	api.GET("/me", authH.Me)
	api.PATCH("/me", authH.UpdateMe)
	api.GET("/dashboard", dashH.Get)
	api.GET("/dsa/roadmap", dsaH.Roadmap)
	api.GET("/dsa/topics/:slug/problems", dsaH.TopicProblems)
	api.GET("/problems/:slug", dsaH.Problem)
	api.POST("/problems/:slug/hint", dsaH.RevealHint)
	api.PUT("/problems/:slug/draft", dsaH.SaveDraft)
	// Run and Submit start sandbox containers, so they share one per-user budget.
	execLimit := httpx.PerUser(httpx.NewLimiter(15, time.Minute), "That is a lot of runs in one minute. Wait a moment and try again.")
	api.POST("/problems/:slug/run", execLimit, dsaH.Run)
	api.POST("/problems/:slug/submit", execLimit, dsaH.Submit)
	api.GET("/problems/:slug/submissions", dsaH.Submissions)
	api.GET("/submissions/:id", dsaH.SubmissionCode)

	// Aptitude. Answers are cheap writes, but each one still costs a transaction, so they get a budget too.
	answerLimit := httpx.PerUser(httpx.NewLimiter(120, time.Minute), "You are answering very fast. Slow down a little.")
	startLimit := httpx.PerUser(httpx.NewLimiter(10, time.Minute), "Too many exams started. Wait a moment.")
	reportLimit := httpx.PerUser(httpx.NewLimiter(20, time.Hour), "Too many reports. Thank you, we will look at them.")
	for _, m := range modules {
		p := m.prefix
		api.GET(p, m.apt.Overview)
		api.GET(p+"/topics/:slug/next", m.apt.NextQuestion)
		api.POST(p+"/questions/:id/answer", answerLimit, m.apt.Answer)
		api.POST(p+"/questions/:id/report", reportLimit, m.apt.Report)
		api.GET(p+"/exams", m.exam.List)
		api.POST(p+"/exams", startLimit, m.exam.Start)
		api.GET(p+"/exams/:id", m.exam.Get)
		api.PUT(p+"/exams/:id/answers/:qid", answerLimit, m.exam.SaveAnswer)
		api.POST(p+"/exams/:id/submit", m.exam.Submit)
		api.GET(p+"/exams/:id/result", m.exam.Result)
	}

	// Mock interview. A turn streams for up to ~40 s, so its write timeout is not the server default.
	ivStart := httpx.PerUser(httpx.NewLimiter(6, time.Hour), "Too many interviews started. Please wait a while.")
	ivTurn := httpx.PerUser(httpx.NewLimiter(60, time.Minute), "You are answering very fast. Slow down a little.")
	ivResume := httpx.PerUser(httpx.NewLimiter(10, 10*time.Minute), "Too many resume uploads. Wait a few minutes.")
	api.GET("/interviews", ivH.List)
	api.GET("/interviews/status", ivH.Status)
	api.POST("/interviews/resume", ivResume, ivH.Resume)
	api.POST("/interviews", ivStart, ivH.Create)
	api.GET("/interviews/:id", ivH.Get)
	api.PATCH("/interviews/:id/plan", ivH.SetPlan)
	api.POST("/interviews/:id/start", ivH.Start)
	api.POST("/interviews/:id/turn", ivTurn, ivH.Turn)
	api.POST("/interviews/:id/end", ivH.End)
	api.GET("/interviews/:id/report", ivH.Report)
	api.DELETE("/interviews/:id", ivH.Delete)

	rsH.Register(api)

	srv := &http.Server{Addr: cfg.Addr, Handler: r, ReadHeaderTimeout: 5 * time.Second}
	go func() {
		log.Printf("api listening on %s", cfg.Addr)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatal(err)
		}
	}()
	<-ctx.Done()
	shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = srv.Shutdown(shutdown)
}
