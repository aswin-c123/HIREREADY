// Command loadtool drives HireReady's API with many virtual users and reports latency and errors.
//
// It signs its own tokens with the perf-only secret, so it needs no web app. Run it through perf/run.sh, which sets
// the environment. Standard library only.
//
//	loadtool -scenario mix     -stages 10,50,100,200 -stagedur 60s -think 5s
//	loadtool -scenario login   -stages 1,5,20,50,100
//	loadtool -scenario spike   -n 200
//	loadtool -scenario runner  -stages 1,5,10,25 -per 3 -tle 0
package main

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"math/rand"
	"net"
	"net/http"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

type world struct {
	Users []struct {
		ID    string `json:"id"`
		Email string `json:"email"`
	} `json:"users"`
	Problems []struct {
		Slug     string `json:"slug"`
		Name     string `json:"name"`
		Solution string `json:"solution"`
	} `json:"problems"`
	AptTopics []string `json:"apt_topics"`
	CsTopics  []string `json:"cs_topics"`
}

// error kinds
const (
	kOK = iota
	k429
	k4xx
	k5xx
	kNet
	kWrong // a code submission whose verdict was not accepted
)

type sample struct {
	name string
	ms   float64
	kind int
}

type collector struct {
	mu    sync.Mutex
	s     []sample
	start time.Time
	warm  time.Duration
}

var slowLog *os.File

func (c *collector) add(name string, d time.Duration, kind int) {
	if slowLog != nil && d > 500*time.Millisecond {
		fmt.Fprintf(slowLog, "%s %s %d\n", time.Now().Format("15:04:05.000"), name, d.Milliseconds())
	}
	if time.Since(c.start) < c.warm {
		return
	}
	c.mu.Lock()
	c.s = append(c.s, sample{name, float64(d.Microseconds()) / 1000, kind})
	c.mu.Unlock()
}

var (
	w      world
	secret []byte
	base   string
	client *http.Client
	cur    atomic.Pointer[collector]
	out    *os.File
	tokMu  sync.Mutex
	toks   = map[string]string{}
)

func b64(b []byte) string { return base64.RawURLEncoding.EncodeToString(b) }

func mint(uid string) string {
	tokMu.Lock()
	defer tokMu.Unlock()
	if t, ok := toks[uid]; ok {
		return t
	}
	now := time.Now().Unix()
	h := b64([]byte(`{"alg":"HS256","typ":"JWT"}`))
	p := b64([]byte(fmt.Sprintf(`{"iss":"hireready-web","aud":"hireready-api","sub":"%s","iat":%d,"exp":%d}`, uid, now, now+7200)))
	m := hmac.New(sha256.New, secret)
	m.Write([]byte(h + "." + p))
	t := h + "." + p + "." + b64(m.Sum(nil))
	toks[uid] = t
	return t
}

// do sends one request, records it under name, and returns the status and body.
func do(name, method, path, uid string, body any, hdr map[string]string) (int, []byte) {
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(method, base+path, rd)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if uid != "" {
		req.Header.Set("Authorization", "Bearer "+mint(uid))
	}
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	t0 := time.Now()
	resp, err := client.Do(req)
	if err != nil {
		cur.Load().add(name, time.Since(t0), kNet)
		return 0, nil
	}
	data, rerr := io.ReadAll(resp.Body)
	resp.Body.Close()
	d := time.Since(t0)
	kind := kOK
	switch {
	case rerr != nil:
		kind = kNet
	case resp.StatusCode == 429:
		kind = k429
	case resp.StatusCode >= 500:
		kind = k5xx
	case resp.StatusCode >= 400:
		kind = k4xx
	}
	cur.Load().add(name, d, kind)
	return resp.StatusCode, data
}

func pct(sorted []float64, p float64) float64 {
	if len(sorted) == 0 {
		return 0
	}
	i := int(float64(len(sorted)-1) * p)
	return sorted[i]
}

type row struct {
	Name                           string
	N                              int
	RPS, P50, P95, P99, Max        float64
	E429, E4xx, E5xx, ENet, EWrong int
	ErrPct                         float64
}

func summarize(s []sample, secs float64) []row {
	by := map[string][]sample{}
	for _, x := range s {
		by[x.name] = append(by[x.name], x)
		by["ALL"] = append(by["ALL"], x)
	}
	var rows []row
	for name, xs := range by {
		ms := make([]float64, len(xs))
		r := row{Name: name, N: len(xs)}
		for i, x := range xs {
			ms[i] = x.ms
			switch x.kind {
			case k429:
				r.E429++
			case k4xx:
				r.E4xx++
			case k5xx:
				r.E5xx++
			case kNet:
				r.ENet++
			case kWrong:
				r.EWrong++
			}
		}
		sort.Float64s(ms)
		r.RPS = float64(len(xs)) / secs
		r.P50, r.P95, r.P99, r.Max = pct(ms, .5), pct(ms, .95), pct(ms, .99), ms[len(ms)-1]
		r.ErrPct = 100 * float64(r.E429+r.E4xx+r.E5xx+r.ENet+r.EWrong) / float64(r.N)
		rows = append(rows, r)
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].Name == "ALL" || rows[j].Name == "ALL" {
			return rows[i].Name == "ALL"
		}
		return rows[i].Name < rows[j].Name
	})
	return rows
}

func report(label string, rows []row, extra map[string]any) {
	fmt.Printf("\n== %s\n%-34s %7s %8s %8s %8s %8s %8s %5s %5s %5s %5s %5s\n", label, "request", "count", "req/s", "p50 ms", "p95 ms", "p99 ms", "max ms", "429", "4xx", "5xx", "net", "wrong")
	for _, r := range rows {
		fmt.Printf("%-34s %7d %8.1f %8.1f %8.1f %8.1f %8.1f %5d %5d %5d %5d %5d\n", r.Name, r.N, r.RPS, r.P50, r.P95, r.P99, r.Max, r.E429, r.E4xx, r.E5xx, r.ENet, r.EWrong)
	}
	rec := map[string]any{"label": label, "rows": rows, "at": time.Now().Format(time.RFC3339)}
	for k, v := range extra {
		rec[k] = v
	}
	b, _ := json.Marshal(rec)
	fmt.Fprintln(out, string(b))
}

// ---- virtual user actions --------------------------------------------------------------------

type vu struct {
	uid string
	rng *rand.Rand
}

func (v *vu) pick(xs []string) string { return xs[v.rng.Intn(len(xs))] }

func (v *vu) practice(prefix string, topics []string) {
	t := v.pick(topics)
	code, body := do("GET "+prefix+" next question", "GET", prefix+"/topics/"+t+"/next", v.uid, nil, nil)
	if code != 200 {
		return
	}
	var q struct {
		ID      string `json:"id"`
		Options []struct {
			Index int `json:"index"`
		} `json:"options"`
	}
	if json.Unmarshal(body, &q) != nil || len(q.Options) == 0 {
		return
	}
	time.Sleep(time.Duration(2+v.rng.Intn(4)) * time.Second / 2) // reading the question
	do("POST "+prefix+" answer", "POST", prefix+"/questions/"+q.ID+"/answer", v.uid,
		map[string]any{"chosen": q.Options[v.rng.Intn(len(q.Options))].Index, "time_ms": 4000}, nil)
}

type action struct {
	weight int
	run    func(*vu)
}

func actions() []action {
	return []action{
		{20, func(v *vu) { do("GET /dashboard", "GET", "/dashboard", v.uid, nil, nil) }},
		{10, func(v *vu) { do("GET /dsa/roadmap", "GET", "/dsa/roadmap", v.uid, nil, nil) }},
		{12, func(v *vu) {
			do("GET /problems/:slug", "GET", "/problems/"+w.Problems[v.rng.Intn(len(w.Problems))].Slug, v.uid, nil, nil)
		}},
		{8, func(v *vu) { do("GET /aptitude (overview)", "GET", "/aptitude", v.uid, nil, nil) }},
		{5, func(v *vu) { do("GET /core-cs (overview)", "GET", "/core-cs", v.uid, nil, nil) }},
		{5, func(v *vu) { do("GET /aptitude/exams", "GET", "/aptitude/exams", v.uid, nil, nil) }},
		{25, func(v *vu) { v.practice("/aptitude", w.AptTopics) }},
		{15, func(v *vu) { v.practice("/core-cs", w.CsTopics) }},
	}
}

func (v *vu) step(acts []action, total int) {
	n := v.rng.Intn(total)
	for _, a := range acts {
		if n < a.weight {
			a.run(v)
			return
		}
		n -= a.weight
	}
}

// ---- scenarios ----------------------------------------------------------------------------------

func stagesOf(s string) []int {
	var out []int
	for _, p := range strings.Split(s, ",") {
		n, _ := strconv.Atoi(strings.TrimSpace(p))
		if n > 0 {
			out = append(out, n)
		}
	}
	return out
}

func runMix(stages []int, dur, warm, think, interval time.Duration, stopFail bool, p95Limit float64) {
	acts := actions()
	total := 0
	for _, a := range acts {
		total += a.weight
	}
	for _, n := range stages {
		c := &collector{start: time.Now(), warm: warm}
		cur.Store(c)
		deadline := time.Now().Add(dur)
		var wg sync.WaitGroup
		for i := 0; i < n; i++ {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				v := &vu{uid: w.Users[i%len(w.Users)].ID, rng: rand.New(rand.NewSource(int64(i)*7919 + time.Now().UnixNano()))}
				time.Sleep(time.Duration(v.rng.Int63n(int64(think)))) // spread the first requests
				for time.Now().Before(deadline) {
					v.step(acts, total)
					time.Sleep(think/2 + time.Duration(v.rng.Int63n(int64(think))))
				}
			}(i)
		}
		if interval > 0 {
			go func() {
				last := 0
				for t := time.NewTicker(interval); time.Now().Before(deadline); <-t.C {
					c.mu.Lock()
					chunk := append([]sample(nil), c.s[last:]...)
					last = len(c.s)
					c.mu.Unlock()
					if len(chunk) > 0 {
						rows := summarize(chunk, interval.Seconds())
						report(fmt.Sprintf("interval %s of stage %d users", time.Now().Format("15:04:05"), n), rows[:1], map[string]any{"kind": "interval", "users": n})
					}
				}
			}()
		}
		wg.Wait()
		c.mu.Lock()
		s := append([]sample(nil), c.s...)
		c.mu.Unlock()
		secs := (dur - warm).Seconds()
		rows := summarize(s, secs)
		report(fmt.Sprintf("mix: %d users, think %s, %s measured", n, think, dur-warm), rows, map[string]any{"kind": "mix", "users": n})
		if len(rows) > 0 && stopFail && (rows[0].P95 > p95Limit || rows[0].ErrPct > 1) {
			fmt.Printf("\nSTOP: %d users broke the limit (p95 > %.0f ms or errors > 1%%)\n", n, p95Limit)
			return
		}
		time.Sleep(3 * time.Second)
	}
}

func runLogin(stages []int) {
	idx := int64(0)
	for _, conc := range stages {
		c := &collector{start: time.Now()}
		cur.Store(c)
		total := conc * 4
		if total < 100 {
			total = 100
		}
		var wg sync.WaitGroup
		t0 := time.Now()
		jobs := make(chan int, total)
		for i := 0; i < total; i++ {
			jobs <- i
		}
		close(jobs)
		for i := 0; i < conc; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for range jobs {
					u := w.Users[int(atomic.AddInt64(&idx, 1)-1)%len(w.Users)]
					do("POST /auth/login", "POST", "/auth/login", "", map[string]string{"email": u.Email, "password": "PerfTest-12345"},
						map[string]string{"X-Internal-Auth": string(secret)})
				}
			}()
		}
		wg.Wait()
		c.mu.Lock()
		s := c.s
		c.mu.Unlock()
		report(fmt.Sprintf("login: %d at once, %d logins", conc, total), summarize(s, time.Since(t0).Seconds()), map[string]any{"kind": "login", "conc": conc})
	}
}

func runSpike(n, offset int) {
	c := &collector{start: time.Now()}
	cur.Store(c)
	var ready, wg sync.WaitGroup
	gate := make(chan struct{})
	ready.Add(n)
	var flowMu sync.Mutex
	var flows []float64
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			u := w.Users[(offset+i)%len(w.Users)]
			ready.Done()
			<-gate
			t0 := time.Now()
			do("spike: GET /dashboard", "GET", "/dashboard", u.ID, nil, nil)
			code, body := do("spike: POST start exam", "POST", "/aptitude/exams", u.ID, map[string]string{"template": "quant-mini"}, nil)
			if code == 201 {
				var st struct{ ID string }
				_ = json.Unmarshal(body, &st)
				_, eb := do("spike: GET exam", "GET", "/aptitude/exams/"+st.ID, u.ID, nil, nil)
				var ex struct {
					Questions []struct {
						ID string `json:"id"`
					} `json:"questions"`
				}
				_ = json.Unmarshal(eb, &ex)
				for j, q := range ex.Questions {
					if j >= 8 {
						break
					}
					do("spike: PUT answer", "PUT", "/aptitude/exams/"+st.ID+"/answers/"+q.ID, u.ID, map[string]any{"chosen": j % 4, "time_ms": 3000}, nil)
				}
				do("spike: POST submit", "POST", "/aptitude/exams/"+st.ID+"/submit", u.ID, nil, nil)
				do("spike: GET result", "GET", "/aptitude/exams/"+st.ID+"/result", u.ID, nil, nil)
			}
			flowMu.Lock()
			flows = append(flows, float64(time.Since(t0).Milliseconds()))
			flowMu.Unlock()
		}(i)
	}
	ready.Wait()
	t0 := time.Now()
	close(gate)
	wg.Wait()
	secs := time.Since(t0).Seconds()
	c.mu.Lock()
	s := c.s
	c.mu.Unlock()
	sort.Float64s(flows)
	report(fmt.Sprintf("spike: %d users start an exam in the same instant", n), summarize(s, secs),
		map[string]any{"kind": "spike", "n": n, "whole_flow_p50": pct(flows, .5), "whole_flow_p95": pct(flows, .95), "whole_flow_max": pct(flows, 1), "seconds": secs})
	fmt.Printf("whole flow per user (dashboard, start, 8 answers, submit, result): p50 %.0f ms, p95 %.0f ms, max %.0f ms; all done in %.1f s\n", pct(flows, .5), pct(flows, .95), pct(flows, 1), secs)
}

func runRunner(stages []int, per, tle int, userOffset int) {
	var good []int
	for i, p := range w.Problems {
		if p.Name != "" {
			good = append(good, i)
		}
	}
	for _, conc := range stages {
		c := &collector{start: time.Now()}
		cur.Store(c)
		var wg sync.WaitGroup
		t0 := time.Now()
		for i := 0; i < conc; i++ {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				u := w.Users[(userOffset+i)%len(w.Users)]
				p := w.Problems[good[(i*7)%len(good)]]
				slow := i < tle
				code := p.Solution
				name := "POST submit (correct code)"
				if slow {
					code = "def " + p.Name + "(*a, **k):\n    while True:\n        pass\n"
					name = "POST submit (infinite loop)"
				}
				for j := 0; j < per; j++ {
					st, body := do(name, "POST", "/problems/"+p.Slug+"/submit", u.ID, map[string]string{"code": code}, nil)
					if st == 200 && !slow {
						var r struct {
							Verdict struct {
								Status string `json:"status"`
							} `json:"verdict"`
						}
						_ = json.Unmarshal(body, &r)
						if r.Verdict.Status != "accepted" {
							fmt.Printf("  note: %s answered %q\n", p.Slug, r.Verdict.Status)
						}
					}
				}
			}(i)
		}
		wg.Wait()
		secs := time.Since(t0).Seconds()
		c.mu.Lock()
		s := c.s
		c.mu.Unlock()
		report(fmt.Sprintf("code runner: %d at once x %d each, %d of them infinite loops", conc, per, tle), summarize(s, secs),
			map[string]any{"kind": "runner", "conc": conc, "per": per, "tle": tle, "seconds": secs, "submissions": len(s)})
		fmt.Printf("%d submissions in %.1f s = %.2f submissions/s\n", len(s), secs, float64(len(s))/secs)
	}
}

func main() {
	scenario := flag.String("scenario", "mix", "mix | login | spike | runner")
	stages := flag.String("stages", "10,50", "user counts, one stage each")
	stagedur := flag.Duration("stagedur", 60*time.Second, "length of each stage")
	warm := flag.Duration("warm", 10*time.Second, "warm-up that is not measured")
	think := flag.Duration("think", 5*time.Second, "average pause between a user's actions")
	interval := flag.Duration("interval", 0, "print a line this often (soak)")
	stopFail := flag.Bool("stopfail", false, "stop at the first stage whose p95 or error rate breaks the limit")
	p95lim := flag.Float64("p95", 1000, "p95 limit in ms for -stopfail")
	n := flag.Int("n", 200, "users for spike")
	per := flag.Int("per", 3, "submissions per user, runner")
	tle := flag.Int("tle", 0, "how many runner users submit an infinite loop")
	offset := flag.Int("useroffset", 0, "first user index (users are shared across runs; use different offsets for spike and runner)")
	worldPath := flag.String("world", "perf/results/world.json", "exported users, problems and topics")
	outPath := flag.String("out", "perf/results/run.jsonl", "append results here")
	slowPath := flag.String("slowlog", "", "write every request slower than 500 ms here, with its clock time")
	flag.Parse()

	secret = []byte(os.Getenv("API_JWT_SECRET"))
	base = os.Getenv("PERF_API") + "/api/v1"
	if len(secret) < 32 || os.Getenv("PERF_API") == "" {
		fmt.Println("source perf/env.sh first")
		os.Exit(2)
	}
	if !strings.Contains(base, ":8081") {
		fmt.Println("refusing to run: PERF_API must be the perf API on port 8081")
		os.Exit(2)
	}
	raw, err := os.ReadFile(*worldPath)
	if err != nil || json.Unmarshal(raw, &w) != nil || len(w.Users) == 0 {
		fmt.Println("cannot read the world file; run perf/export.sh")
		os.Exit(2)
	}
	if *slowPath != "" {
		slowLog, _ = os.OpenFile(*slowPath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	}
	out, _ = os.OpenFile(*outPath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	client = &http.Client{Timeout: 120 * time.Second, Transport: &http.Transport{
		MaxIdleConns: 2000, MaxIdleConnsPerHost: 2000, IdleConnTimeout: 90 * time.Second,
		DialContext: (&net.Dialer{Timeout: 10 * time.Second}).DialContext,
	}}
	switch *scenario {
	case "mix":
		runMix(stagesOf(*stages), *stagedur, *warm, *think, *interval, *stopFail, *p95lim)
	case "login":
		runLogin(stagesOf(*stages))
	case "spike":
		runSpike(*n, *offset)
	case "runner":
		runRunner(stagesOf(*stages), *per, *tle, *offset)
	default:
		fmt.Println("unknown scenario")
		os.Exit(2)
	}
}
