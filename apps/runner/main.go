// Command runner executes untrusted code in throwaway Docker containers.
//
// It is the only HireReady service with access to the Docker engine. The API
// calls it over an internal address; it is never exposed to the internet.
// Each request runs in a fresh container with no network, a read-only root,
// a non-root user and hard CPU, memory and process limits. Code and inputs go
// in over stdin, so nothing is mounted from the host.
package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/joho/godotenv"
)

// Request is what the API sends. Expected outputs are never part of it.
type Request struct {
	Mode        string            `json:"mode"` // "run" or "generate"
	Language    string            `json:"language"`
	Code        string            `json:"code"`
	Spec        json.RawMessage   `json:"spec,omitempty"`
	Inputs      []json.RawMessage `json:"inputs,omitempty"`
	TimeLimitMs int               `json:"time_limit_ms,omitempty"`
	Seed        int64             `json:"seed,omitempty"`
}

// Result is the harness's answer, plus the container-level status.
type Result struct {
	Status  string            `json:"status"` // ok | compile_error | timeout | memory | internal
	Error   string            `json:"error,omitempty"`
	Results []json.RawMessage `json:"results,omitempty"`
	Inputs  []json.RawMessage `json:"inputs,omitempty"`
	WallMs  int64             `json:"wall_ms"`
}

type server struct {
	image    string
	slots    chan struct{}
	maxCode  int
	maxQueue int          // how many requests may wait for a slot; more are refused at once with 503 "busy"
	waiting  atomic.Int32 // requests waiting for a slot right now
}

var errBusy = errors.New("runner busy")

// acquire takes a slot. If none is free it waits behind at most maxQueue others, so a long line of
// submissions answers "busy" in milliseconds instead of holding people for up to the client's 90 s timeout.
// The caller releases with <-s.slots.
func (s *server) acquire(ctx context.Context) error {
	select {
	case s.slots <- struct{}{}:
		return nil
	default:
	}
	if int(s.waiting.Add(1)) > s.maxQueue {
		s.waiting.Add(-1)
		return errBusy
	}
	defer s.waiting.Add(-1)
	select {
	case s.slots <- struct{}{}:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

const (
	startupBudget = 8 * time.Second  // container start on Docker Desktop, never counted as TLE
	hardCap       = 40 * time.Second // whole-container ceiling
	maxStdout     = 8 << 20
)

func main() {
	_ = godotenv.Load("../../.env")
	addr := env("RUNNER_ADDR", "127.0.0.1:8090")
	if strings.HasPrefix(addr, ":") {
		addr = "127.0.0.1" + addr // dev default: loopback only
	}
	// Default: one slot per 3 CPU threads, between 2 and 8. Each sandbox is limited to half a CPU, and the API and
	// database need room too. On the 12-thread dev laptop this is 4. Set RUNNER_WORKERS to choose.
	workers := min(8, max(2, runtime.NumCPU()/3))
	if v, err := strconv.Atoi(os.Getenv("RUNNER_WORKERS")); err == nil {
		workers = max(1, v)
	}
	queue := workers * 8 // about 7 s of waiting at 2 submissions a second; set RUNNER_QUEUE to change it
	if v, err := strconv.Atoi(os.Getenv("RUNNER_QUEUE")); err == nil {
		queue = max(0, v)
	}
	s := &server{image: env("RUNNER_IMAGE", "hireready-runner-python:3.12"), slots: make(chan struct{}, workers), maxCode: 64 << 10, maxQueue: queue}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) { writeJSON(w, 200, map[string]string{"status": "ok"}) })
	mux.HandleFunc("POST /execute", s.execute)
	log.Printf("runner listening on %s (image %s, %d workers, queue %d)", addr, s.image, workers, queue)
	srv := &http.Server{Addr: addr, Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	log.Fatal(srv.ListenAndServe())
}

func (s *server) execute(w http.ResponseWriter, r *http.Request) {
	var req Request
	if err := json.NewDecoder(io.LimitReader(r.Body, 4<<20)).Decode(&req); err != nil {
		writeJSON(w, 400, map[string]string{"error": "invalid JSON"})
		return
	}
	if req.Language != "" && req.Language != "python" {
		writeJSON(w, 400, map[string]string{"error": "only python is supported"})
		return
	}
	if req.Mode != "run" && req.Mode != "generate" {
		writeJSON(w, 400, map[string]string{"error": "mode must be run or generate"})
		return
	}
	if len(req.Code) > s.maxCode {
		writeJSON(w, 400, map[string]string{"error": "code too large"})
		return
	}
	if req.TimeLimitMs <= 0 {
		req.TimeLimitMs = 1000
	}

	switch err := s.acquire(r.Context()); {
	case errors.Is(err, errBusy):
		w.Header().Set("Retry-After", "5")
		writeJSON(w, 503, map[string]string{"error": "busy"})
		return
	case err != nil:
		return
	}
	defer func() { <-s.slots }()
	writeJSON(w, 200, s.run(r.Context(), req))
}

func (s *server) run(parent context.Context, req Request) Result {
	token := randHex(16)
	name := "hr-run-" + randHex(8)
	payload, _ := json.Marshal(map[string]any{
		"mode": req.Mode, "token": token, "code": req.Code, "spec": req.Spec,
		"inputs": req.Inputs, "time_limit_ms": req.TimeLimitMs, "seed": req.Seed,
	})

	budget := startupBudget + time.Duration(len(req.Inputs)*req.TimeLimitMs)*time.Millisecond + 2*time.Second
	if req.Mode == "generate" {
		budget = startupBudget + 10*time.Second
	}
	if budget > hardCap {
		budget = hardCap
	}
	ctx, cancel := context.WithTimeout(parent, budget)
	defer cancel()

	args := []string{"run", "--rm", "-i", "--name", name,
		"--network=none", "--memory=256m", "--memory-swap=256m", "--cpus=0.5", "--pids-limit=64",
		"--read-only", "--tmpfs", "/tmp:rw,noexec,nosuid,size=32m",
		"--user=1000:1000", "--cap-drop=ALL", "--security-opt=no-new-privileges",
		s.image}
	cmd := exec.CommandContext(ctx, "docker", args...)
	cmd.Stdin = bytes.NewReader(payload)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &limitedWriter{w: &stdout, n: maxStdout}
	cmd.Stderr = &limitedWriter{w: &stderr, n: 64 << 10}

	start := time.Now()
	err := cmd.Run()
	wall := time.Since(start).Milliseconds()

	if ctx.Err() != nil {
		// killing the docker CLI does not stop the container: remove it explicitly
		_ = exec.Command("docker", "rm", "-f", name).Run()
		return Result{Status: "timeout", Error: "the whole run took too long", WallMs: wall}
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) && exitErr.ExitCode() == 137 {
		return Result{Status: "memory", Error: "memory limit exceeded (256 MB)", WallMs: wall}
	}

	var res Result
	found := false
	for _, line := range strings.Split(stdout.String(), "\n") {
		if strings.HasPrefix(line, token) {
			if json.Unmarshal([]byte(line[len(token):]), &res) == nil {
				found = true
			}
		}
	}
	if !found {
		msg := strings.TrimSpace(stderr.String())
		if err != nil && msg == "" {
			msg = err.Error()
		}
		log.Printf("runner: no result from container (exit %v): %s", err, truncate(msg, 400))
		return Result{Status: "internal", Error: "the sandbox did not return a result", WallMs: wall}
	}
	res.WallMs = wall
	return res
}

type limitedWriter struct {
	w io.Writer
	n int
}

func (l *limitedWriter) Write(p []byte) (int, error) {
	if l.n <= 0 {
		return len(p), nil
	}
	k := len(p)
	if k > l.n {
		k = l.n
	}
	l.n -= k
	_, err := l.w.Write(p[:k])
	return len(p), err
}

func randHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func env(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func truncate(s string, n int) string {
	if len(s) > n {
		return s[:n]
	}
	return s
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		log.Printf("write: %v", fmt.Sprint(err))
	}
}
