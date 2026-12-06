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
	aptH := &aptitude.Handlers{Pool: pool, Q: q}
	examH := &exam.Handlers{Pool: pool, Q: q}
	go examH.RunSweeper(ctx)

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
	api.GET("/aptitude", aptH.Overview)
	api.GET("/aptitude/topics/:slug/next", aptH.NextQuestion)
	api.POST("/aptitude/questions/:id/answer", answerLimit, aptH.Answer)
	api.POST("/aptitude/questions/:id/report", httpx.PerUser(httpx.NewLimiter(20, time.Hour), "Too many reports. Thank you, we will look at them."), aptH.Report)
	api.GET("/aptitude/exams", examH.List)
	api.POST("/aptitude/exams", httpx.PerUser(httpx.NewLimiter(10, time.Minute), "Too many exams started. Wait a moment."), examH.Start)
	api.GET("/aptitude/exams/:id", examH.Get)
	api.PUT("/aptitude/exams/:id/answers/:qid", answerLimit, examH.SaveAnswer)
	api.POST("/aptitude/exams/:id/submit", examH.Submit)
	api.GET("/aptitude/exams/:id/result", examH.Result)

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
