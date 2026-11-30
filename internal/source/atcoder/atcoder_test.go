package atcoder

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"algox/internal/store"
)

// fakeAC serves AtCoder Problems and the user pages from one server.
type fakeAC struct {
	mu       sync.Mutex
	subs     []Submission
	busyFor  int
	calls    []string
	users    map[string]bool
	contests []Contest
	problems []Problem
	models   map[string]Model
}

func (f *fakeAC) serve(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, r.URL.Path+"?"+r.URL.RawQuery)
	if strings.HasPrefix(r.URL.Path, "/users/") {
		if f.users[r.URL.Path[len("/users/"):]] {
			w.Write([]byte("<html>user</html>"))
			return
		}
		http.NotFound(w, r)
		return
	}
	if f.busyFor > 0 {
		f.busyFor--
		w.WriteHeader(http.StatusTooManyRequests)
		return
	}
	switch r.URL.Path {
	case "/atcoder-api/v3/user/submissions":
		from := int64(0)
		fmt.Sscan(r.URL.Query().Get("from_second"), &from)
		out := []Submission{}
		for _, s := range f.subs {
			if s.Epoch >= from && len(out) < PageLimit {
				out = append(out, s)
			}
		}
		json.NewEncoder(w).Encode(out)
	case "/resources/contests.json":
		json.NewEncoder(w).Encode(f.contests)
	case "/resources/problems.json":
		json.NewEncoder(w).Encode(f.problems)
	case "/resources/problem-models.json":
		json.NewEncoder(w).Encode(f.models)
	default:
		http.NotFound(w, r)
	}
}

func setup(t *testing.T) (*fakeAC, *Client, *store.Store, *httptest.Server) {
	f := &fakeAC{users: map[string]bool{"chokudai": true}, models: map[string]Model{}}
	srv := httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(srv.Close)
	c := &Client{Data: srv.URL, Site: srv.URL, HTTP: srv.Client(), Gap: time.Millisecond, Retry: time.Millisecond}
	s, err := store.Open(filepath.Join(t.TempDir(), store.FileName))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return f, c, s, srv
}

func clock(at int64) func() int64 { return func() int64 { return at } }

func diff(d float64) *float64 { return &d }

func TestLevelAndVerdict(t *testing.T) {
	for d, want := range map[float64]int{-848: 1, 0: 1, 249: 1, 250: 2, 699: 2, 700: 3, 1299: 3,
		1300: 4, 1899: 4, 1900: 5, 2399: 5, 2400: 6, 2499: 6, 2500: 7, 3099: 7, 3100: 8, 4383: 8} {
		if got := Level(d); got != want {
			t.Errorf("Level(%v) = %d, want %d", d, got, want)
		}
	}
	for r, want := range map[string]string{"AC": "AC", "WA": "WA", "TLE": "TLE", "MLE": "MLE", "RE": "RE", "CE": "CE", "OLE": "OTHER", "IE": "OTHER"} {
		if got := Verdict(r); got != want {
			t.Errorf("Verdict(%s) = %s, want %s", r, got, want)
		}
	}
}

func TestFirstSyncFillsNamesAndContests(t *testing.T) {
	f, c, s, _ := setup(t)
	f.contests = []Contest{{ID: "abc350", Title: "AtCoder Beginner Contest 350", Start: 1000, Duration: 6000}}
	f.problems = []Problem{{ID: "abc350_d", Contest: "abc350", Title: "New Friends"}, {ID: "dp_a", Contest: "dp", Title: "Frog 1"}}
	f.models = map[string]Model{"abc350_d": {Difficulty: diff(735)}, "dp_a": {Difficulty: diff(-500)}}
	f.subs = []Submission{
		{ID: 1, Epoch: 1100, Problem: "abc350_d", Contest: "abc350", User: "chokudai", Language: "C++ (GCC)", Point: 400, Result: "WA", TimeMS: 80},
		{ID: 2, Epoch: 1200, Problem: "abc350_d", Contest: "abc350", User: "chokudai", Language: "C++ (GCC)", Point: 400, Result: "AC", TimeMS: 60},
		{ID: 3, Epoch: 5000, Problem: "dp_a", Contest: "dp", User: "chokudai", Point: 100, Result: "AC", TimeMS: 12},
		{ID: 4, Epoch: 5100, Problem: "abc350_d", Contest: "abc350", User: "chokudai", Result: "WJ"}, // still judging
	}
	acct, _ := s.SetAccount(PlatformID, "chokudai")

	var started int64
	res, err := Sync(context.Background(), c, s, acct, clock(9000), func(r int64) { started = r })
	if err != nil {
		t.Fatal(err)
	}
	if started == 0 || res.Run.ID != started || res.Run.Added != 3 || res.AddedProblems != 2 {
		t.Fatalf("result %+v", res)
	}
	d, _ := s.Problem(1)
	if d.PID != "abc350_d" || d.Title != "New Friends" || d.DiffRaw != "735" || d.DiffLevel != 3 ||
		d.URL != "https://atcoder.jp/contests/abc350/tasks/abc350_d" || d.Contest == nil || *d.Contest.DurationS != 6000 || d.Contest.Title != "AtCoder Beginner Contest 350" {
		t.Errorf("problem %+v, contest %+v", d.Row, d.Contest)
	}
	newest := d.Submissions[0]
	if *newest.RemoteID != "2" || newest.Verdict != "AC" || newest.InContest == nil || !*newest.InContest ||
		newest.Score == nil || *newest.Score != 400 || newest.Language != "C++ (GCC)" || *newest.TimeMS != 60 {
		t.Errorf("newest submission %+v", newest)
	}
	as, _ := s.Accounts()
	if as[0].Cursor != "5000" {
		t.Errorf("cursor %q", as[0].Cursor)
	}
}

func TestIncrementalSyncSkipsResourcesAndStopsAtOverlap(t *testing.T) {
	f, c, s, _ := setup(t)
	now := int64(100 * 86400)
	f.contests = []Contest{{ID: "abc350", Start: 1000, Duration: 6000}}
	f.problems = []Problem{{ID: "abc350_d", Contest: "abc350", Title: "New Friends"}}
	f.subs = []Submission{{ID: 1, Epoch: now - 10*86400, Problem: "abc350_d", Contest: "abc350", User: "chokudai", Result: "AC"}}
	acct, _ := s.SetAccount(PlatformID, "chokudai")
	if _, err := Sync(context.Background(), c, s, acct, clock(now), nil); err != nil {
		t.Fatal(err)
	}

	// One new submission; the stored one is read again (it is the window's
	// edge) and skipped by its id.
	f.subs = append(f.subs, Submission{ID: 2, Epoch: now - 100, Problem: "abc350_d", Contest: "abc350", User: "chokudai", Result: "WA"})
	f.calls = nil
	res, err := Sync(context.Background(), c, s, acct, clock(now+1), nil)
	if err != nil {
		t.Fatal(err)
	}
	if res.Run.Fetched != 2 || res.Run.Added != 1 || res.AddedProblems != 0 {
		t.Errorf("result %+v", res)
	}
	for _, call := range f.calls {
		if strings.Contains(call, "resources/") {
			t.Errorf("fetched %s though nothing is new", call)
		}
	}
}

func TestBusyRetriesOnceThenFails(t *testing.T) {
	f, c, s, _ := setup(t)
	f.subs = []Submission{{ID: 1, Epoch: 100, Problem: "abc350_d", Contest: "abc350", User: "chokudai", Result: "AC"}}
	acct, _ := s.SetAccount(PlatformID, "chokudai")
	f.busyFor = 1
	if _, err := Sync(context.Background(), c, s, acct, clock(1000), nil); err != nil {
		t.Fatalf("one 429 should be retried: %v", err)
	}
	f.busyFor = 2
	if _, err := Sync(context.Background(), c, s, acct, clock(2000), nil); err == nil || !strings.Contains(err.Error(), "slow down") {
		t.Fatalf("two 429s: %v", err)
	}
	im, _ := s.Imports()
	if im[0].Result != "failed" {
		t.Errorf("run %+v", im[0])
	}
}

func TestHandle(t *testing.T) {
	_, c, _, _ := setup(t)
	if h, err := c.Handle(context.Background(), "chokudai"); err != nil || h != "chokudai" {
		t.Errorf("chokudai: %q %v", h, err)
	}
	if _, err := c.Handle(context.Background(), "nobody"); err == nil || !strings.Contains(err.Error(), "no user") {
		t.Errorf("nobody: %v", err)
	}
}

func TestPacesCalls(t *testing.T) {
	f, c, _, _ := setup(t)
	c.Gap = 100 * time.Millisecond
	start := time.Now()
	for i := 0; i < 3; i++ {
		c.Submissions(context.Background(), "chokudai", 0)
	}
	if d := time.Since(start); d < 200*time.Millisecond {
		t.Errorf("3 calls in %v; want two gaps", d)
	}
	f.mu.Lock()
	n := len(f.calls)
	f.mu.Unlock()
	if n != 3 {
		t.Errorf("%d calls", n)
	}
}

func TestSyncReadsThroughTheLoaderItIsGiven(t *testing.T) {
	f, c, s, _ := setup(t)
	now := int64(100 * 86400)
	f.subs = []Submission{{ID: 1, Epoch: now - 10, Problem: "abc350_d", Contest: "abc350", User: "chokudai", Result: "AC"}}
	acct, _ := s.SetAccount(PlatformID, "chokudai")

	asked := [][2]int{} // problems, contests asked for
	d := 735.0
	load := func(_ context.Context, problems, contests []string) (*Resources, error) {
		asked = append(asked, [2]int{len(problems), len(contests)})
		return NewResources(
			map[string]Problem{"abc350_d": {ID: "abc350_d", Contest: "abc350", Title: "From the loader"}},
			map[string]Contest{"abc350": {ID: "abc350", Title: "ABC 350", Start: 1000, Duration: 6000}},
			map[string]Model{"abc350_d": {Difficulty: &d}},
		), nil
	}
	if _, err := SyncWith(context.Background(), c, s, acct, clock(now), nil, load); err != nil {
		t.Fatal(err)
	}
	// The loader was asked for the one problem and the one contest, and the
	// resources' three files were never fetched.
	if len(asked) != 1 || asked[0] != [2]int{1, 1} {
		t.Errorf("loader asked for %v", asked)
	}
	for _, call := range f.calls {
		if strings.Contains(call, "resources/") {
			t.Errorf("fetched %s though the loader had it", call)
		}
	}
	p, _ := s.Problem(1)
	if p.Title != "From the loader" || p.DiffLevel != 3 || p.Contest == nil || p.Contest.Title != "ABC 350" {
		t.Errorf("problem %+v, contest %+v", p.Row, p.Contest)
	}
	// A loader that cannot read the catalogue fails the run rather than
	// writing submissions with ids for titles.
	f.subs = append(f.subs, Submission{ID: 2, Epoch: now, Problem: "abc350_e", Contest: "abc350", User: "chokudai", Result: "AC"})
	bad := func(context.Context, []string, []string) (*Resources, error) { return nil, errors.New("offline") }
	run, err := SyncWith(context.Background(), c, s, acct, clock(now+1), nil, bad)
	if err == nil || run != nil {
		t.Errorf("a failing loader: %v", err)
	}
}

func TestTitlesLoseTheIndexInFrontOfThem(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		// A practice contest's own letter, which is not the problem's.
		{"H. Pac-Takahashi ", "Pac-Takahashi"},
		{"Ex. Difference of Distance", "Difference of Distance"},
		{"C.  Fill the Gaps", "Fill the Gaps"},
		{"A2. Something", "Something"},
		// Nothing to take off.
		{"New Friends", "New Friends"},
		{"1.02. A Practice Problem", "1.02. A Practice Problem"},
		{"A.", "A."},
		{"", ""},
	} {
		if got := PlainTitle(c.in); got != c.want {
			t.Errorf("PlainTitle(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestLoadReadsTheProblemsOwnTitle(t *testing.T) {
	f, c, _, _ := setup(t)
	f.problems = []Problem{
		// What problems.json really says: the name is the title, and the title
		// carries the index of the contest this entry is filed under.
		{ID: "abc301_e", Contest: "adt_all_20261013_2", Name: "Pac-Takahashi ", Title: "H. Pac-Takahashi "},
		// A file with no name: the title, less its index.
		{ID: "abc301_b", Contest: "abc301", Title: "B. Fill the Gaps"},
	}
	res, err := c.Load(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for id, want := range map[string]string{"abc301_e": "Pac-Takahashi", "abc301_b": "Fill the Gaps"} {
		if got := res.Problems()[id].Title; got != want {
			t.Errorf("%s is %q, want %q", id, got, want)
		}
	}
}
