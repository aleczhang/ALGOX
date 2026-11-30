package luogu

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"algox/internal/store"
)

// fakeLG serves Luogu's JSON: pages under {"status":200,"data":…} and the
// _lfe resources bare.
type fakeLG struct {
	mu       sync.Mutex
	records  []map[string]any
	perPage  int
	pages    []int // pages asked for
	problems map[string]map[string]any
	tags     []map[string]any
	users    map[string]string // uid → name
	cookie   string            // the cookie header every request must carry
	forbid   map[string]bool   // pids whose problem page answers 403
}

func (f *fakeLG) serve(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.cookie != "" && r.Header.Get("Cookie") != f.cookie {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	if r.Header.Get("x-requested-with") != "XMLHttpRequest" || r.Header.Get("x-lentille-request") != "content-only" {
		http.Redirect(w, r, "/", http.StatusFound)
		return
	}
	write := func(v any) { json.NewEncoder(w).Encode(v) }
	page := func(data any) { write(map[string]any{"status": 200, "data": data}) }
	switch {
	case strings.HasPrefix(r.URL.Path, "/record/list"):
		p, _ := strconv.Atoi(r.URL.Query().Get("page"))
		f.pages = append(f.pages, p)
		lo, hi := min((p-1)*f.perPage, len(f.records)), min(p*f.perPage, len(f.records))
		page(map[string]any{"records": map[string]any{"perPage": f.perPage, "count": len(f.records), "result": f.records[lo:hi]}})
	case strings.HasPrefix(r.URL.Path, "/problem/"):
		pid := strings.TrimPrefix(r.URL.Path, "/problem/")
		if f.forbid[pid] {
			write(map[string]any{"status": 200, "data": map[string]any{"errorCode": 403}})
			return
		}
		page(map[string]any{"problem": f.problems[pid]})
	case r.URL.Path == "/_lfe/config":
		write(map[string]any{
			"RecordStatus": map[string]any{"12": map[string]any{"name": "Accepted"}, "14": map[string]any{"name": "Unaccepted"}},
			"CodeLanguage": map[string]any{"28": map[string]any{"name": "C++14 (GCC 9)"}},
		})
	case r.URL.Path == "/_lfe/tags":
		write(map[string]any{"tags": f.tags})
	case strings.HasPrefix(r.URL.Path, "/user/"):
		uid := strings.Split(strings.TrimPrefix(r.URL.Path, "/user/"), "/")[0]
		name, ok := f.users[uid]
		if !ok {
			write(map[string]any{"status": 200, "data": map[string]any{"errorCode": 404}})
			return
		}
		page(map[string]any{"user": map[string]any{"uid": 1382799, "name": name, "passedProblemCount": 67}})
	default:
		http.NotFound(w, r)
	}
}

func rec(id, at int64, pid string, status int, score *int64, contest map[string]any) map[string]any {
	r := map[string]any{"id": id, "status": status, "submitTime": at, "language": 28, "time": 15, "memory": 1024,
		"problem": map[string]any{"pid": pid, "name": "name of " + pid, "difficulty": 3}}
	if score != nil {
		r["score"] = *score
	}
	if contest != nil {
		r["contest"] = contest
	}
	return r
}

func setup(t *testing.T, cookie string) (*fakeLG, *Client, *store.Store) {
	f := &fakeLG{perPage: 20, problems: map[string]map[string]any{}, forbid: map[string]bool{},
		users: map[string]string{"1382799": "zhangjingshuo"}, cookie: cookie,
		tags: []map[string]any{{"id": 1, "name": "模拟"}, {"id": 7, "name": "贪心"}}}
	srv := httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(srv.Close)
	ck := Cookie{UID: "1382799", ClientID: "secret"}
	c := &Client{Base: srv.URL, HTTP: srv.Client(), Gap: time.Millisecond, Retry: time.Millisecond,
		Cookie: func() (Cookie, error) { return ck, nil }}
	s, err := store.Open(filepath.Join(t.TempDir(), store.FileName))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return f, c, s
}

func clock(at int64) func() int64 { return func() int64 { return at } }

func TestParseCookie(t *testing.T) {
	c, err := ParseCookie("_uid=1382799; __client_id=abc123; C3VK=064892")
	if err != nil || c.UID != "1382799" || c.ClientID != "abc123" || c.String() != "_uid=1382799; __client_id=abc123" {
		t.Errorf("got %+v %v", c, err)
	}
	for _, bad := range []string{"", "_uid=1", "__client_id=abc", "_uid=x; __client_id=abc"} {
		if _, err := ParseCookie(bad); err == nil {
			t.Errorf("%q was accepted", bad)
		}
	}
}

func TestLevelIsLuogusOwn(t *testing.T) {
	for d, want := range map[int]int{-1: 0, 0: 0, 1: 1, 4: 4, 8: 8, 9: 0} {
		if got := Level(d); got != want {
			t.Errorf("Level(%d) = %d, want %d", d, got, want)
		}
	}
}

func TestFirstSyncReadsPagesAndKeepsWhatCounts(t *testing.T) {
	f, c, s := setup(t, "")
	score100, score40 := int64(100), int64(40)
	contest := map[string]any{"id": 367828, "name": "jx x&c round 1", "startTime": 1000, "endTime": 8800}
	// 25 records over two pages, newest first.
	for i := 0; i < 25; i++ {
		id, at := int64(500-i), int64(1000-i*10)
		var r map[string]any
		switch i {
		case 0:
			r = rec(id, at, "P1001", 12, &score100, nil) // AC
		case 1:
			r = rec(id, at, "P1001", 6, nil, nil) // a failure type Luogu doesn't name here
		case 2:
			r = rec(id, at, "P1002", 2, nil, nil) // CE
		case 3:
			r = rec(id, at, "P1003", 14, &score40, contest) // partial, in a contest
		case 4:
			r = rec(id, at, "P1004", 0, nil, nil) // still waiting
		default:
			r = rec(id, at, "P1001", 12, &score100, nil)
		}
		f.records = append(f.records, r)
	}
	f.problems["P1001"] = map[string]any{"pid": "P1001", "name": "A+B Problem", "difficulty": 1, "tags": []int{1, 7}}
	f.problems["P1002"] = map[string]any{"pid": "P1002", "name": "A+B", "difficulty": 2, "tags": []int{1}}
	f.problems["P1003"] = map[string]any{"pid": "P1003", "name": "C", "difficulty": 4, "tags": []int{}}
	f.problems["P1004"] = map[string]any{"pid": "P1004", "name": "D", "difficulty": 3, "tags": []int{}}

	acct, _ := s.SetAccount(PlatformID, "1382799")
	res, err := Sync(context.Background(), c, s, acct, clock(9000), nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(f.pages) != 2 || res.Run.Result != "ok" || res.Run.Fetched != 24 || res.AddedProblems != 3 {
		t.Fatalf("pages %v, result %+v", f.pages, res)
	}
	d, err := s.Problem(1) // P1001
	if err != nil {
		t.Fatal(err)
	}
	if d.Title != "A+B Problem" || d.DiffLevel != 1 || !strings.Contains(strings.Join(d.Tags, ","), "贪心") {
		t.Errorf("problem %+v tags %v", d.Row, d.Tags)
	}
	top := d.Submissions[0]
	if top.Verdict != "AC" || top.Language != "C++14 (GCC 9)" || top.VerdictRaw != "Accepted" || *top.Score != 100 {
		t.Errorf("accepted record %+v", top)
	}
	// The failure type Luogu only numbers becomes a plain WA.
	for _, x := range d.Submissions {
		if *x.RemoteID == "499" && x.Verdict != "WA" {
			t.Errorf("unnamed failure %s", x.Verdict)
		}
	}
	p3, _ := s.Problem(3)
	if p3.Status != "partial" || p3.Contest == nil || *p3.Contest.DurationS != 7800 || *p3.Submissions[0].InContest != true {
		t.Errorf("partial in a contest: %+v %+v", p3.Row, p3.Submissions[0])
	}
	as, _ := s.Accounts()
	if as[0].Cursor != "500" {
		t.Errorf("cursor %q", as[0].Cursor)
	}
}

func TestIncrementalSyncStopsAtOldPage(t *testing.T) {
	f, c, s := setup(t, "")
	score := int64(100)
	for i := 0; i < 25; i++ {
		f.records = append(f.records, rec(int64(100-i), int64(3000-i*100), "P1001", 12, &score, nil))
	}
	f.problems["P1001"] = map[string]any{"pid": "P1001", "name": "A+B Problem", "difficulty": 1, "tags": []int{}}
	acct, _ := s.SetAccount(PlatformID, "1382799")
	if _, err := Sync(context.Background(), c, s, acct, clock(4000), nil); err != nil {
		t.Fatal(err)
	}
	// One new record; the second page is entirely older than the stored newest.
	f.records = append([]map[string]any{rec(200, 3100, "P1001", 12, &score, nil)}, f.records...)
	f.pages = nil
	res, err := Sync(context.Background(), c, s, acct, clock(4001), nil)
	if err != nil {
		t.Fatal(err)
	}
	// Page 2 is entirely older than the stored newest, which is where it stops.
	if len(f.pages) != 2 || res.Run.Added != 1 || res.AddedProblems != 0 {
		t.Errorf("pages %v, result %+v", f.pages, res)
	}
}

func TestUnreadableProblemKeepsItsRecord(t *testing.T) {
	f, c, s := setup(t, "")
	f.records = []map[string]any{rec(1, 1000, "T547968", 12, nil, nil)}
	f.forbid["T547968"] = true
	acct, _ := s.SetAccount(PlatformID, "1382799")
	res, err := Sync(context.Background(), c, s, acct, clock(2000), nil)
	if err != nil {
		t.Fatal(err)
	}
	d, _ := s.Problem(1)
	if res.Run.Added != 1 || d.Title != "name of T547968" || d.DiffLevel != 3 || len(d.Tags) != 0 {
		t.Errorf("result %+v, problem %+v", res.Run, d.Row)
	}
}

func TestBadCookieSaysSo(t *testing.T) {
	f, c, s := setup(t, "_uid=1; __client_id=right")
	f.records = []map[string]any{rec(1, 1000, "P1001", 12, nil, nil)}
	c.Cookie = func() (Cookie, error) { return Cookie{UID: "1", ClientID: "wrong"}, nil }
	acct, _ := s.SetAccount(PlatformID, "1")
	_, err := Sync(context.Background(), c, s, acct, clock(2000), nil)
	if err == nil || !strings.Contains(err.Error(), "not signed in") {
		t.Fatalf("err %v", err)
	}
	im, _ := s.Imports()
	if im[0].Result != "failed" || !strings.Contains(im[0].Error, "cookie") {
		t.Errorf("run %+v", im[0])
	}
}

func TestUser(t *testing.T) {
	_, c, _ := setup(t, "")
	u, err := c.User(context.Background(), "1382799")
	if err != nil || u.Name != "zhangjingshuo" || u.UID != 1382799 {
		t.Errorf("user %+v %v", u, err)
	}
	if _, err := c.User(context.Background(), "42"); err == nil {
		t.Error("a missing user was accepted")
	}
}

func TestCookieFile(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("ALGOX_HOME", dir)
	if _, err := LoadCookie(); err != ErrNoCookie {
		t.Fatalf("no cookie expected, got %v", err)
	}
	if err := SaveCookie(Cookie{UID: "1", ClientID: "abc"}); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, CookieFile)
	if fi, err := os.Stat(path); err != nil || fi.Mode().Perm() != 0o600 {
		t.Fatalf("cookie file: %v %v", fi, err)
	}
	ck, err := LoadCookie()
	if err != nil || ck.ClientID != "abc" {
		t.Fatalf("%+v %v", ck, err)
	}
	if err := ClearCookie(); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadCookie(); err != ErrNoCookie {
		t.Errorf("cookie survived ClearCookie: %v", err)
	}
	if err := ClearCookie(); err != nil {
		t.Errorf("clearing twice: %v", err)
	}
}

var _ = fmt.Sprint

func TestRecordsFollowTheSitesPerPage(t *testing.T) {
	f, c, s := setup(t, "")
	// A page of 7 against the 20 the code used to assume: stopping at
	// page*20 would have read three pages of 20 records as if it were done.
	f.perPage = 7
	score := int64(100)
	for i := 0; i < 20; i++ {
		f.records = append(f.records, rec(int64(1000-i), int64(5000-i*10), "P1001", 12, &score, nil))
	}
	f.problems["P1001"] = map[string]any{"pid": "P1001", "name": "A+B Problem", "difficulty": 1, "tags": []int{}}
	acct, _ := s.SetAccount(PlatformID, "1382799")
	res, err := Sync(context.Background(), c, s, acct, clock(6000), nil)
	if err != nil {
		t.Fatal(err)
	}
	if res.Run.Fetched != 20 || len(f.pages) != 3 {
		t.Errorf("fetched %d over %d pages, want 20 over 3", res.Run.Fetched, len(f.pages))
	}
}
