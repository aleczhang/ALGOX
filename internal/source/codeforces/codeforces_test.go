package codeforces

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"algox/internal/store"
)

// fakeCF is a Codeforces API on a free port: user.status serves subs
// (newest first) by from and count, contest.list serves contests.
type fakeCF struct {
	mu       sync.Mutex
	subs     []map[string]any
	limitFor int // answer "Call limit exceeded" this many times first
	calls    []string
}

func (f *fakeCF) serve(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	method := strings.TrimPrefix(r.URL.Path, "/api/")
	f.calls = append(f.calls, method+"?"+r.URL.RawQuery)
	fail := func(c string) { json.NewEncoder(w).Encode(map[string]any{"status": "FAILED", "comment": c}) }
	ok := func(v any) { json.NewEncoder(w).Encode(map[string]any{"status": "OK", "result": v}) }
	if f.limitFor > 0 {
		f.limitFor--
		fail("Call limit exceeded")
		return
	}
	q := r.URL.Query()
	switch method {
	case "user.info":
		if strings.EqualFold(q.Get("handles"), "Alice") {
			ok([]map[string]any{{"handle": "Alice"}})
		} else {
			fail("handles: User with handle " + q.Get("handles") + " not found")
		}
	case "user.status":
		if !strings.EqualFold(q.Get("handle"), "Alice") {
			fail("handle: User with handle " + q.Get("handle") + " not found")
			return
		}
		from, _ := strconv.Atoi(q.Get("from"))
		count, _ := strconv.Atoi(q.Get("count"))
		lo, hi := min(from-1, len(f.subs)), min(from-1+count, len(f.subs))
		ok(f.subs[lo:hi])
	case "contest.list":
		ok([]map[string]any{{"id": 4, "name": "Codeforces Beta Round 4", "startTimeSeconds": 50, "durationSeconds": 7200}})
	default:
		http.NotFound(w, r)
	}
}

func sub(id, at int64, contest int64, index, verdict, who string, rating int) map[string]any {
	p := map[string]any{"contestId": contest, "index": index, "name": fmt.Sprintf("P%d%s", contest, index), "tags": []string{"math"}}
	if rating > 0 {
		p["rating"] = rating
	}
	s := map[string]any{"id": id, "contestId": contest, "creationTimeSeconds": at, "problem": p,
		"author": map[string]any{"participantType": who}, "programmingLanguage": "C++17",
		"timeConsumedMillis": 15, "memoryConsumedBytes": 2048}
	if verdict != "" {
		s["verdict"] = verdict
	}
	return s
}

func setup(t *testing.T) (*fakeCF, *Client, *store.Store) {
	f := &fakeCF{}
	srv := httptest.NewServer(http.HandlerFunc(f.serve)) // listens on 127.0.0.1:0
	t.Cleanup(srv.Close)
	c := &Client{Base: srv.URL + "/api", HTTP: srv.Client(), Gap: time.Millisecond, Retry: time.Millisecond}
	s, err := store.Open(filepath.Join(t.TempDir(), store.FileName))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return f, c, s
}

func clock(at int64) func() int64 { return func() int64 { return at } }

func TestLevelAndVerdict(t *testing.T) {
	for rating, want := range map[int]int{0: 0, -5: 0, 800: 1, 899: 1, 900: 2, 1199: 2, 1200: 3, 1699: 3,
		1700: 4, 2099: 4, 2100: 5, 2399: 5, 2400: 6, 2599: 6, 2600: 7, 3099: 7, 3100: 8, 3500: 8} {
		if got := Level(rating); got != want {
			t.Errorf("Level(%d) = %d, want %d", rating, got, want)
		}
	}
	for v, want := range map[string]string{"OK": "AC", "WRONG_ANSWER": "WA", "TIME_LIMIT_EXCEEDED": "TLE", "MEMORY_LIMIT_EXCEEDED": "MLE",
		"RUNTIME_ERROR": "RE", "COMPILATION_ERROR": "CE", "PARTIAL": "WA", "SKIPPED": "OTHER", "CHALLENGED": "OTHER"} {
		if got := Verdict(v); got != want {
			t.Errorf("Verdict(%s) = %s, want %s", v, got, want)
		}
	}
}

func TestFirstSyncReadsEveryPageAndKeepsWhatCounts(t *testing.T) {
	f, c, s := setup(t)
	// 1001 kept submissions (two pages), plus one being judged and one in Gym.
	f.subs = append(f.subs, sub(5000, 9000, 4, "B", "TESTING", "PRACTICE", 0), sub(4999, 8999, 100500, "A", "OK", "PRACTICE", 0))
	for i := int64(0); i < 1001; i++ {
		f.subs = append(f.subs, sub(4000-i, 8000-i, 4, "A", "WRONG_ANSWER", "PRACTICE", 0))
	}
	f.subs[2] = sub(4000, 8000, 4, "A", "OK", "CONTESTANT", 800)
	acct, _ := s.SetAccount(PlatformID, "Alice")

	var started int64
	res, err := Sync(context.Background(), c, s, acct, clock(10000), func(r int64) { started = r })
	if err != nil {
		t.Fatal(err)
	}
	if started == 0 || res.Run.ID != started || res.Run.Result != "ok" || res.Run.Added != 1001 || res.AddedProblems != 1 {
		t.Fatalf("result %+v", res)
	}
	d, _ := s.Problem(1)
	if d.PID != "4A" || d.DiffLevel != 1 || d.DiffRaw != "800" || d.Contest == nil || d.Contest.Title != "Codeforces Beta Round 4" ||
		d.URL != "https://codeforces.com/problemset/problem/4/A" || d.Status != "ac" {
		t.Errorf("problem %+v", d.Row)
	}
	top := d.Submissions[0]
	if *top.RemoteID != "4000" || top.InContest == nil || !*top.InContest || *top.MemoryKB != 2 || top.VerdictRaw != "OK" {
		t.Errorf("newest submission %+v", top)
	}
	as, _ := s.Accounts()
	if as[0].Cursor != "4000" {
		t.Errorf("cursor %q", as[0].Cursor)
	}
}

func TestIncrementalSyncStopsAfterOverlapAndTakesNewVerdicts(t *testing.T) {
	f, c, s := setup(t)
	day := int64(86400)
	now := 100 * day
	f.subs = []map[string]any{
		sub(30, now-1*day, 4, "A", "OK", "CONTESTANT", 0),
		sub(20, now-10*day, 4, "A", "WRONG_ANSWER", "PRACTICE", 0),
		sub(10, now-20*day, 4, "A", "WRONG_ANSWER", "PRACTICE", 0),
	}
	acct, _ := s.SetAccount(PlatformID, "Alice")
	if _, err := Sync(context.Background(), c, s, acct, clock(now), nil); err != nil {
		t.Fatal(err)
	}

	// Two new submissions; system tests turned 30 into a WA. 20 and 10 are
	// older than 3 days before 30, so the sync stops at 20.
	f.subs[0] = sub(30, now-1*day, 4, "A", "WRONG_ANSWER", "CONTESTANT", 0)
	f.subs = append([]map[string]any{sub(50, now, 4, "A", "OK", "PRACTICE", 0), sub(40, now-day/2, 4, "A", "OK", "PRACTICE", 0)}, f.subs...)
	f.calls = nil
	res, err := Sync(context.Background(), c, s, acct, clock(now+1), nil)
	if err != nil {
		t.Fatal(err)
	}
	if res.Run.Fetched != 3 || res.Run.Added != 2 || res.UpdatedSubmissions != 1 {
		t.Errorf("result %+v", res)
	}
	for _, call := range f.calls {
		if strings.HasPrefix(call, "contest.list") {
			t.Error("contest.list called though contest 4 is stored")
		}
	}
	d, _ := s.Problem(1)
	for _, x := range d.Submissions {
		if *x.RemoteID == "30" && x.Verdict != "WA" {
			t.Errorf("30 is still %s", x.Verdict)
		}
	}
}

func TestCallLimitRetriesOnceThenFails(t *testing.T) {
	f, c, s := setup(t)
	f.subs = []map[string]any{sub(1, 100, 4, "A", "OK", "PRACTICE", 0)}
	acct, _ := s.SetAccount(PlatformID, "Alice")
	f.limitFor = 1
	if _, err := Sync(context.Background(), c, s, acct, clock(1000), nil); err != nil {
		t.Fatalf("one limit should be retried: %v", err)
	}
	f.limitFor = 2
	if _, err := Sync(context.Background(), c, s, acct, clock(2000), nil); err == nil || !strings.Contains(err.Error(), "Call limit") {
		t.Fatalf("two limits: %v", err)
	}
	im, _ := s.Imports()
	if im[0].Result != "failed" || !strings.Contains(im[0].Error, "Call limit exceeded") {
		t.Errorf("run %+v", im[0])
	}
	as, _ := s.Accounts()
	if as[0].Cursor != "1" {
		t.Errorf("a failed sync moved the cursor to %q", as[0].Cursor)
	}
}

func TestHandle(t *testing.T) {
	_, c, _ := setup(t)
	if h, err := c.Handle(context.Background(), "alice"); err != nil || h != "Alice" {
		t.Errorf("alice: %q %v", h, err)
	}
	if _, err := c.Handle(context.Background(), "nobody"); err == nil || !strings.Contains(err.Error(), "not found") {
		t.Errorf("nobody: %v", err)
	}
}

func TestGapBetweenCalls(t *testing.T) {
	_, c, _ := setup(t)
	c.Gap = 150 * time.Millisecond
	start := time.Now()
	for i := 0; i < 3; i++ {
		c.Handle(context.Background(), "alice")
	}
	if d := time.Since(start); d < 300*time.Millisecond {
		t.Errorf("3 calls in %v; want at least 2 gaps", d)
	}
}

func TestPartialIsAScoredWA(t *testing.T) {
	f, c, s := setup(t)
	p := sub(2, 200, 4, "B", "PARTIAL", "CONTESTANT", 0)
	p["points"] = 7.5
	f.subs = []map[string]any{p}
	acct, _ := s.SetAccount(PlatformID, "Alice")
	if _, err := Sync(context.Background(), c, s, acct, clock(1000), nil); err != nil {
		t.Fatal(err)
	}
	d, _ := s.Problem(1)
	x := d.Submissions[0]
	if x.Verdict != "WA" || x.VerdictRaw != "PARTIAL" || x.Score == nil || *x.Score != 7.5 || d.Status != "partial" {
		t.Errorf("submission %+v, status %s", x, d.Status)
	}
}
