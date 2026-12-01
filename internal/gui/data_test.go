package gui

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"algox/internal/catalog"
	"algox/internal/source/codeforces"
	"algox/internal/source/luogu"
	"algox/internal/store"
)

// dataHandler is a browser's handler on a new database in a temp folder.
func dataHandler(t *testing.T) *Handler {
	dir := home(t)
	s, err := store.Open(filepath.Join(dir, store.FileName))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return NewHandler("t", true, nil, Data{Store: s})
}

func call(t *testing.T, h http.Handler, method, path, body string, out any) int {
	t.Helper()
	var r *http.Request
	if body == "" {
		r = httptest.NewRequest(method, path, nil)
	} else {
		r = httptest.NewRequest(method, path, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if out != nil && w.Code == 200 {
		if err := json.Unmarshal(w.Body.Bytes(), out); err != nil {
			t.Fatalf("%s %s: %v", method, path, err)
		}
	}
	return w.Code
}

func TestDataRoutes(t *testing.T) {
	h := dataHandler(t)

	var p store.Platform
	if c := call(t, h, "POST", "/api/platforms", `{"name":"XX OJ"}`, &p); c != 200 || p.ID != "custom-1" {
		t.Fatalf("add platform: %d %+v", c, p)
	}
	var res store.ImportResult
	paste := `{"platform":"custom-1","rows":[{"pid":"1003","title":"最短路计数","verdict":"WA","submitted_at":100},
		{"pid":"1003","verdict":"AC","submitted_at":200}]}`
	if c := call(t, h, "POST", "/api/import/paste", paste, &res); c != 200 || res.Run.Added != 2 || res.AddedProblems != 1 {
		t.Fatalf("paste: %d %+v", c, res)
	}
	// A row with no time fails the whole paste and says which row.
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("POST", "/api/import/paste", strings.NewReader(`{"platform":"custom-1","rows":[{"pid":"1","verdict":"AC"}]}`)))
	if w.Code != 400 || !strings.Contains(w.Body.String(), "submission 1") {
		t.Fatalf("paste with no time: %d %s", w.Code, w.Body)
	}

	var added struct{ ID int64 }
	if c := call(t, h, "POST", "/api/import/manual", `{"platform":"luogu","pid":"P1001","title":"A+B","verdict":"AC"}`, &added); c != 200 || added.ID == 0 {
		t.Fatalf("manual: %d %+v", c, added)
	}

	var rows []store.Row
	if c := call(t, h, "GET", "/api/problems?platform=custom-1&status=ac", "", &rows); c != 200 || len(rows) != 1 || rows[0].Title != "最短路计数" {
		t.Fatalf("problems: %d %+v", c, rows)
	}
	// The difficulty filter is a set: one level= per level switched on. Both
	// problems here have no difficulty, so level 0 is both of them, level 3 is
	// neither, and anything outside 0-8 is refused.
	if c := call(t, h, "GET", "/api/problems?level=0", "", &rows); c != 200 || len(rows) != 2 {
		t.Errorf("level 0: %d %d rows", c, len(rows))
	}
	if c := call(t, h, "GET", "/api/problems?level=0&level=0&level=3", "", &rows); c != 200 || len(rows) != 2 {
		t.Errorf("levels 0 and 3: %d %d rows", c, len(rows))
	}
	if c := call(t, h, "GET", "/api/problems?level=3", "", &rows); c != 200 || len(rows) != 0 {
		t.Errorf("level 3: %d %d rows", c, len(rows))
	}
	for _, q := range []string{"level=9", "level=-1", "level=x", "level="} {
		if c := call(t, h, "GET", "/api/problems?"+q, "", nil); c != 400 {
			t.Errorf("%s: %d, want 400", q, c)
		}
	}

	var d store.Detail
	review := `{"status":null,"used_editorial":true,"minutes":30,"notes":"n","code":"","causes":["edge_case"]}`
	if c := call(t, h, "POST", "/api/problems/1/review", review, &d); c != 200 || d.Status != "ac_editorial" || d.Review.Notes != "n" {
		t.Fatalf("review: %d %+v", c, d)
	}
	if c := call(t, h, "POST", "/api/problems/1/review", `{"causes":["tired"]}`, nil); c != 400 {
		t.Errorf("bad cause: %d", c)
	}
	if c := call(t, h, "GET", "/api/problems/99", "", nil); c != 404 {
		t.Errorf("missing problem: %d", c)
	}
	if c := call(t, h, "GET", "/api/problems/x", "", nil); c != 400 {
		t.Errorf("bad id: %d", c)
	}

	var accts []store.Account
	if c := call(t, h, "POST", "/api/accounts", `{"platform":"codeforces","handle":"alice"}`, &accts); c != 200 || len(accts) != 1 {
		t.Fatalf("account: %d %+v", c, accts)
	}
	var o store.Overview
	if c := call(t, h, "GET", "/api/overview", "", &o); c != 200 || o.Total != 2 || len(o.Accounts) != 1 {
		t.Fatalf("overview: %d %+v", c, o)
	}
	var im []store.ImportRun
	if c := call(t, h, "GET", "/api/imports", "", &im); c != 200 || len(im) != 3 {
		t.Fatalf("imports: %d %d", c, len(im))
	}
}

func TestNoDatabaseLeavesSettingsWorking(t *testing.T) {
	home(t)
	h := NewHandler("t", true, nil, Data{Problem: "schema version 9 is newer"})
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "/api/problems", nil))
	if w.Code != http.StatusServiceUnavailable || !strings.Contains(w.Body.String(), "newer") {
		t.Errorf("problems: %d %s", w.Code, w.Body)
	}
	var st stateJSON
	if c := call(t, h, "GET", "/api/state", "", &st); c != 200 || st.DataProblem == "" {
		t.Errorf("state: %d %+v", c, st)
	}
}

// fakeCF answers user.info for alice (as "Alice") and user.status with one
// accepted submission, after release is closed.
func fakeCF(t *testing.T, release chan struct{}) *codeforces.Client {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/user.info":
			if strings.EqualFold(r.URL.Query().Get("handles"), "alice") {
				w.Write([]byte(`{"status":"OK","result":[{"handle":"Alice"}]}`))
			} else {
				w.Write([]byte(`{"status":"FAILED","comment":"handles: User with handle nobody not found"}`))
			}
		case "/api/user.status":
			<-release
			w.Write([]byte(`{"status":"OK","result":[{"id":7,"creationTimeSeconds":100,"problem":{"contestId":4,"index":"A","name":"Watermelon","rating":800,"tags":["math"]},
				"author":{"participantType":"PRACTICE"},"verdict":"OK","programmingLanguage":"C++17","timeConsumedMillis":15,"memoryConsumedBytes":0}]}`))
		case "/api/contest.list":
			w.Write([]byte(`{"status":"OK","result":[{"id":4,"name":"Codeforces Beta Round 4"}]}`))
		}
	}))
	t.Cleanup(srv.Close)
	return &codeforces.Client{Base: srv.URL + "/api", HTTP: srv.Client(), Gap: time.Millisecond, Retry: time.Millisecond}
}

func TestSyncRoute(t *testing.T) {
	h := dataHandler(t)
	release := make(chan struct{})
	h.Data.Sync = NewSyncer(fakeCF(t, release), nil, nil)

	var accts []store.Account
	if c := call(t, h, "POST", "/api/accounts", `{"platform":"codeforces","handle":" alice "}`, &accts); c != 200 || accts[0].Handle != "Alice" {
		t.Fatalf("account: %d %+v", c, accts)
	}
	if c := call(t, h, "POST", "/api/accounts", `{"platform":"codeforces","handle":"nobody"}`, nil); c != 400 {
		t.Errorf("unknown user: %d", c)
	}

	var started struct{ Run int64 }
	if c := call(t, h, "POST", "/api/accounts/1/sync", "", &started); c != 200 || started.Run == 0 {
		t.Fatalf("sync: %d %+v", c, started)
	}
	if c := call(t, h, "POST", "/api/accounts/1/sync", "", nil); c != http.StatusConflict {
		t.Errorf("second sync while running: %d", c)
	}
	var im []store.ImportRun
	call(t, h, "GET", "/api/imports", "", &im)
	if im[0].Result != "running" {
		t.Errorf("run while fetching: %+v", im[0])
	}
	close(release)
	deadline := time.Now().Add(5 * time.Second)
	for im[0].Result == "running" && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
		call(t, h, "GET", "/api/imports", "", &im)
	}
	if im[0].Result != "ok" || im[0].Added != 1 {
		t.Fatalf("run after fetching: %+v", im[0])
	}
	// The account is free again once its sync ends.
	deadline = time.Now().Add(5 * time.Second)
	for {
		c := call(t, h, "POST", "/api/accounts/1/sync", "", nil)
		if c == 200 || time.Now().After(deadline) {
			if c != 200 {
				t.Errorf("sync after the first ended: %d", c)
			}
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// fakeLuogu answers a practice page for one uid and rejects anything else.
func fakeLuogu(t *testing.T) *luogu.Client {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.Contains(r.Header.Get("Cookie"), "__client_id=right") {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/user/1382799/") {
			w.Write([]byte(`{"status":200,"data":{"user":{"uid":1382799,"name":"zhangjingshuo","passedProblemCount":67}}}`))
			return
		}
		w.Write([]byte(`{"status":200,"data":{"errorCode":404}}`))
	}))
	t.Cleanup(srv.Close)
	return &luogu.Client{Base: srv.URL, HTTP: srv.Client(), Gap: time.Millisecond, Retry: time.Millisecond}
}

func TestLuoguCookieRoute(t *testing.T) {
	home(t)
	h := NewHandler("t", true, nil, Data{Problem: "database unavailable", Sync: NewSyncer(nil, nil, fakeLuogu(t))})

	var got map[string]any
	if c := call(t, h, "GET", "/api/luogu/cookie", "", &got); c != 200 || got["saved"] != false {
		t.Fatalf("no cookie yet: %d %+v", c, got)
	}
	// A cookie that doesn't work is refused and not saved.
	if c := call(t, h, "POST", "/api/luogu/cookie", `{"cookie":"_uid=1382799; __client_id=wrong"}`, nil); c != 400 {
		t.Errorf("bad cookie: %d", c)
	}
	if _, err := luogu.LoadCookie(); err != luogu.ErrNoCookie {
		t.Errorf("a refused cookie was saved: %v", err)
	}
	if c := call(t, h, "POST", "/api/luogu/cookie", `{"cookie":"_uid=1382799; __client_id=right; C3VK=x"}`, &got); c != 200 || got["uid"] != "1382799" {
		t.Fatalf("good cookie: %d %+v", c, got)
	}
	if c := call(t, h, "GET", "/api/luogu/cookie", "", &got); c != 200 || got["saved"] != true || got["uid"] != "1382799" {
		t.Errorf("after saving: %+v", got)
	}
	// The cookie route works though the database can't be opened.
	if c := call(t, h, "DELETE", "/api/luogu/cookie", "", &got); c != 200 || got["saved"] != false {
		t.Errorf("clear: %d %+v", c, got)
	}
	if _, err := luogu.LoadCookie(); err != luogu.ErrNoCookie {
		t.Errorf("cookie survived: %v", err)
	}
}

func TestReviewRoutes(t *testing.T) {
	h := dataHandler(t)
	// A problem that was passed and explained is in the queue, due tomorrow:
	// the cause is the ticket (docs/product/p1.md, 谁进队列).
	var res store.ImportResult
	if c := call(t, h, "POST", "/api/import/manual", `{"platform":"luogu","pid":"P1001","title":"A+B","verdict":"AC"}`, &res); c != 200 {
		t.Fatalf("manual import: %d", c)
	}
	if c := call(t, h, "POST", "/api/problems/1/review", `{"causes":["impl_bug"]}`, nil); c != 200 {
		t.Fatalf("save review: %d", c)
	}
	var due []store.DueItem
	if c := call(t, h, "GET", "/api/review", "", &due); c != 200 || len(due) != 0 {
		t.Fatalf("today's queue: %d %+v", c, due)
	}
	var o store.Overview
	if c := call(t, h, "GET", "/api/overview", "", &o); c != 200 || o.DueCount != 0 || o.Total != 1 {
		t.Errorf("overview: %d %+v", c, o)
	}
	task, err := h.Data.Store.Task(1)
	if err != nil || task.IntervalD != 1 || task.Mastered() {
		t.Fatalf("task: %+v %v", task, err)
	}

	var graded struct {
		Task     store.ReviewTask `json:"task"`
		Mastered bool             `json:"mastered"`
		DueCount int              `json:"dueCount"`
	}
	if c := call(t, h, "POST", "/api/review/1/grade", `{"grade":"hard"}`, &graded); c != 200 || graded.Task.IntervalD != 2 {
		t.Fatalf("grade: %d %+v", c, graded)
	}
	if c := call(t, h, "POST", "/api/review/1/grade", `{"grade":"maybe"}`, nil); c != 400 {
		t.Errorf("unknown grade: %d", c)
	}
	if c := call(t, h, "POST", "/api/review/99/grade", `{"grade":"forgot"}`, nil); c != 404 {
		t.Errorf("grading a problem with no task: %d", c)
	}
	// Answering remembered enough times masters it and empties the queue.
	for i := 0; i < 10; i++ {
		if c := call(t, h, "POST", "/api/review/1/grade", `{"grade":"remembered"}`, &graded); c != 200 {
			t.Fatalf("grade %d: %d", i, c)
		}
		if graded.Mastered {
			break
		}
	}
	if !graded.Mastered || graded.DueCount != 0 {
		t.Errorf("after mastering: %+v", graded)
	}
}

func TestStatsRoute(t *testing.T) {
	h := dataHandler(t)
	call(t, h, "POST", "/api/import/manual", `{"platform":"luogu","pid":"P1001","title":"A+B","verdict":"AC"}`, nil)
	var st store.Stats
	if c := call(t, h, "GET", "/api/stats", "", &st); c != 200 || st.Problems != 1 || st.Accepted != 1 || len(st.Heatmap) != store.HeatWeeks*7 {
		t.Fatalf("stats: %d %+v", c, st)
	}
	today := 0
	for _, d := range st.Heatmap {
		today += d.Count
	}
	if st.Submissions != 1 || today != 1 || len(st.ByVerdict) != 1 || st.ByVerdict[0].Verdict != "AC" {
		t.Errorf("stats %+v", st)
	}
}

func TestLinkRoute(t *testing.T) {
	h := dataHandler(t)
	var p store.Platform
	call(t, h, "POST", "/api/platforms", `{"name":"XX OJ","base_url":"https://oj.example.com"}`, &p)

	// got is the route's answer as "platform pid", empty when it knows no
	// such link.
	got := func(link string) string {
		var l *store.Link
		if c := call(t, h, "GET", "/api/link?url="+url.QueryEscape(link), "", &l); c != 200 {
			t.Fatalf("%s: %d", link, c)
		}
		if l == nil {
			return ""
		}
		return l.Platform + " " + l.PID
	}
	cases := map[string]string{
		"https://codeforces.com/problemset/problem/1999/c":  "codeforces 1999C",
		"https://atcoder.jp/contests/abc350/tasks/abc350_d": "atcoder abc350_d",
		"https://www.luogu.com.cn/problem/P3372":            "luogu P3372",
		"https://oj.example.com/problem/1003":               p.ID + " 1003",
		"https://example.com/nothing":                       "",
	}
	for link, want := range cases {
		if g := got(link); g != want {
			t.Errorf("%s: %q, want %q", link, g, want)
		}
	}
}

func TestPlanRoutes(t *testing.T) {
	h := dataHandler(t)
	// A catalogue of two problems, so nothing here reaches the network.
	h.Catalog = &catalog.Resolver{
		Dir: t.TempDir(),
		Now: func() time.Time { return time.Unix(1000, 0) },
		Atcoder: func(context.Context) (map[string]catalog.Entry, error) {
			return map[string]catalog.Entry{
				"abc350_d": {Title: "New Friends", URL: "https://atcoder.jp/contests/abc350/tasks/abc350_d",
					DiffRaw: "735", DiffLevel: 3, Contest: &catalog.Contest{RemoteID: "abc350", Title: "ABC 350"}},
			}, nil
		},
		Codeforces: func(context.Context) (map[string]catalog.Entry, error) {
			return map[string]catalog.Entry{
				"1999C": {Title: "Showering", URL: "https://codeforces.com/problemset/problem/1999/C", DiffRaw: "800", DiffLevel: 1,
					Tags: []string{"greedy"}},
			}, nil
		},
	}
	links := `{"links":["https://atcoder.jp/contests/abc350/tasks/abc350_d","codeforces 1999C","https://example.com/nothing",""]}`

	var prev struct {
		Items []struct {
			Platform  string `json:"platform"`
			PID       string `json:"pid"`
			Title     string `json:"title"`
			DiffLevel int    `json:"diff_level"`
		} `json:"items"`
		Failed []struct {
			Line string `json:"line"`
			Why  string `json:"why"`
		} `json:"failed"`
	}
	if c := call(t, h, "POST", "/api/plan/preview", links, &prev); c != 200 {
		t.Fatalf("preview: %d", c)
	}
	if len(prev.Items) != 2 || len(prev.Failed) != 1 {
		t.Fatalf("preview: %d items, %d failed", len(prev.Items), len(prev.Failed))
	}
	if prev.Items[0].Title != "New Friends" || prev.Items[0].DiffLevel != 3 || prev.Items[1].Title != "Showering" {
		t.Errorf("preview items: %+v", prev.Items)
	}
	// A preview writes nothing.
	var rows []store.Row
	if c := call(t, h, "GET", "/api/problems?level=0&level=1&level=2&level=3", "", &rows); c != 200 || len(rows) != 0 {
		t.Fatalf("preview stored %d problems", len(rows))
	}

	var add struct {
		Items []struct {
			ID    int64  `json:"id"`
			PID   string `json:"pid"`
			Title string `json:"title"`
		} `json:"items"`
		Added   int `json:"added"`
		Already int `json:"already"`
	}
	if c := call(t, h, "POST", "/api/plan/add", links, &add); c != 200 || add.Added != 2 || add.Already != 0 {
		t.Fatalf("add: %d %+v", c, add)
	}
	// Adding them again is a no-op that says so.
	if c := call(t, h, "POST", "/api/plan/add", links, &add); c != 200 || add.Added != 0 || add.Already != 2 {
		t.Fatalf("add again: %d %+v", c, add)
	}

	// They are in the list as planned, and out of everything else.
	if c := call(t, h, "GET", "/api/problems?status=planned", "", &rows); c != 200 || len(rows) != 2 {
		t.Fatalf("planned problems: %d, %d rows", c, len(rows))
	}
	if rows[0].Status != store.Planned || rows[0].Pending {
		t.Errorf("row: %q pending %v", rows[0].Status, rows[0].Pending)
	}
	var o store.Overview
	if c := call(t, h, "GET", "/api/overview", "", &o); c != 200 || o.Planned != 2 || o.Total != 0 || o.PendingCount != 0 {
		t.Errorf("overview: %d planned %d total %d pending %d", c, o.Planned, o.Total, o.PendingCount)
	}

	// Taking one back out deletes it: nothing else pointed at it.
	id := add.Items[0].ID
	if c := call(t, h, "POST", "/api/plan/"+strconv.FormatInt(id, 10)+"/remove", "{}", nil); c != 200 {
		t.Fatalf("remove: %d", c)
	}
	if c := call(t, h, "GET", "/api/problems/"+strconv.FormatInt(id, 10), "", nil); c != 404 {
		t.Errorf("the removed problem is still there: %d", c)
	}
	if c := call(t, h, "POST", "/api/plan/999/remove", "{}", nil); c != 404 {
		t.Errorf("removing a problem that isn't there: %d", c)
	}
	if c := call(t, h, "POST", "/api/plan/add", `{"links":[]}`, nil); c != 400 {
		t.Errorf("an empty list: %d, want 400", c)
	}
}

func TestRefreshAndGapsRoutes(t *testing.T) {
	h := dataHandler(t)
	// A catalogue of two problems; everything else it does not know.
	h.Catalog = &catalog.Resolver{
		Dir: t.TempDir(),
		Now: func() time.Time { return time.Unix(1000, 0) },
		Atcoder: func(context.Context) (map[string]catalog.Entry, error) {
			return map[string]catalog.Entry{
				"abc350_d": {Title: "New Friends", DiffRaw: "735", DiffLevel: 3,
					Contest: &catalog.Contest{RemoteID: "abc350", Title: "ABC 350"}},
				"abc350_b": {Title: "B. Vertical Reading", DiffRaw: "300", DiffLevel: 1},
			}, nil
		},
	}
	planAdd := func(link string) int64 {
		var added struct {
			Items []struct {
				ID int64 `json:"id"`
			} `json:"items"`
		}
		if c := call(t, h, "POST", "/api/plan/add", `{"links":["`+link+`"]}`, &added); c != 200 || len(added.Items) != 1 {
			t.Fatalf("plan add %s: %d %+v", link, c, added)
		}
		return added.Items[0].ID
	}
	var gaps struct {
		Items []store.Gap `json:"items"`
	}
	gapsNow := func() []store.Gap {
		if c := call(t, h, "GET", "/api/plan/gaps", "", &gaps); c != 200 {
			t.Fatalf("gaps: %d", c)
		}
		return gaps.Items
	}

	// Planned with its catalogue read: not a gap.
	known := planAdd("atcoder abc350_d")
	if g := gapsNow(); len(g) != 0 {
		t.Fatalf("gaps after a read catalogue: %+v", g)
	}

	// Planned under its id, because the catalogue does not know it: a gap, and
	// a refresh says why and writes nothing.
	unknown := planAdd("atcoder abc350_z")
	if g := gapsNow(); len(g) != 1 || g[0].ID != unknown || g[0].PID != "abc350_z" {
		t.Fatalf("gaps: %+v", g)
	}
	var silent struct {
		Problem store.Detail `json:"problem"`
		Note    string       `json:"note"`
	}
	if c := call(t, h, "POST", "/api/problems/"+strconv.FormatInt(unknown, 10)+"/refresh", "{}", &silent); c != 200 || silent.Note == "" {
		t.Fatalf("refresh of an unknown problem: %d %+v", c, silent)
	}
	if silent.Problem.Title != "abc350_z" || len(gapsNow()) != 1 {
		t.Errorf("a refresh that learned nothing changed something: %q, %d gaps", silent.Problem.Title, len(gapsNow()))
	}

	// A problem written by hand with no title is no gap of the plan's (it isn't
	// planned), but a refresh still fills it in place.
	var manual struct{ ID int64 }
	if c := call(t, h, "POST", "/api/import/manual", `{"platform":"atcoder","pid":"abc350_b","verdict":"AC"}`, &manual); c != 200 {
		t.Fatalf("manual: %d", c)
	}
	if len(gapsNow()) != 1 {
		t.Errorf("a hand-added problem joined the plan's gaps")
	}
	var refreshed struct {
		Problem store.Detail `json:"problem"`
		Note    string       `json:"note"`
	}
	if c := call(t, h, "POST", "/api/problems/"+strconv.FormatInt(manual.ID, 10)+"/refresh", "{}", &refreshed); c != 200 || refreshed.Note != "" {
		t.Fatalf("refresh: %d %+v", c, refreshed)
	}
	if refreshed.Problem.Title != "B. Vertical Reading" || refreshed.Problem.DiffLevel != 1 || refreshed.Problem.Status != "ac" {
		t.Errorf("refreshed: %+v", refreshed.Problem.Row)
	}
	// The problem it was planned under is untouched by all this.
	var d store.Detail
	if c := call(t, h, "GET", "/api/problems/"+strconv.FormatInt(known, 10), "", &d); c != 200 || d.Title != "New Friends" || d.DiffLevel != 3 || d.Contest == nil {
		t.Errorf("the planned problem: %d %+v", c, d.Row)
	}
	if c := call(t, h, "POST", "/api/problems/999/refresh", "{}", nil); c != 404 {
		t.Errorf("refreshing a problem that isn't there: %d, want 404", c)
	}
}

func TestSavingTheReviewFloorDecidesWhatWaits(t *testing.T) {
	h := dataHandler(t)
	s := h.Data.Store
	// A 普及− problem that failed: at a floor of 1 it waits for a review.
	run, err := s.BeginImport("paste", "codeforces", nil, 1)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.FinishImport(run, store.Batch{
		Problems:    []store.ProblemIn{{PID: "1A", Title: "Theatre Square", DiffLevel: 2}},
		Submissions: []store.SubmissionIn{{PID: "1A", SubmittedAt: 100, Verdict: "WA", Source: "paste"}},
	}, 2); err != nil {
		t.Fatal(err)
	}
	save := func(floor int) {
		t.Helper()
		body := fmt.Sprintf(`{"theme":"auto","lang":"auto","review_floor":%d}`, floor)
		if code := call(t, h, "POST", "/api/settings", body, nil); code != 200 {
			t.Fatalf("review_floor %d: %d", floor, code)
		}
	}
	// waiting asks the list, as 待复盘 does.
	waiting := func() bool {
		t.Helper()
		var rows []store.Row
		if code := call(t, h, "GET", "/api/problems?status=pending", "", &rows); code != 200 {
			t.Fatalf("pending list: %d", code)
		}
		return len(rows) == 1
	}
	// The handler's database starts with no floor: the problem waits.
	if !waiting() {
		t.Fatal("the problem isn't waiting to begin with")
	}
	// A floor of 1 leaves 普及− alone; a floor of 2 stops asking about it.
	save(1)
	if !waiting() {
		t.Error("a floor of 1 dropped a 普及− problem")
	}
	save(2)
	if waiting() {
		t.Error("a floor of 2 still asks about a 普及− problem")
	}
	// Turning the floor off brings it back.
	save(0)
	if !waiting() {
		t.Error("the problem did not come back with the floor off")
	}
	// The queue never follows the floor: a pass and a cause put a problem
	// there, and the floor doesn't take it away.
	run, err = s.BeginImport("manual", "codeforces", nil, 3)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.FinishImport(run, store.Batch{
		Submissions: []store.SubmissionIn{{PID: "1A", SubmittedAt: 3, Verdict: "AC", Source: "manual"}},
	}, 4); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SaveReview(1, store.ReviewInput{Causes: []string{"impl_bug"}}, 5); err != nil {
		t.Fatal(err)
	}
	save(8)
	if _, err := s.Task(1); err != nil {
		t.Errorf("raising the floor took an explained problem out of the queue: %v", err)
	}
}

func TestSkipRouteTakesAProblemOutOfTheReviewWork(t *testing.T) {
	h := dataHandler(t)
	s := h.Data.Store
	run, err := s.BeginImport("paste", "codeforces", nil, 1)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.FinishImport(run, store.Batch{
		Problems:    []store.ProblemIn{{PID: "1A", Title: "Theatre Square", DiffLevel: 2}},
		Submissions: []store.SubmissionIn{{PID: "1A", SubmittedAt: 100, Verdict: "WA", Source: "paste"}},
	}, 2); err != nil {
		t.Fatal(err)
	}
	rows, err := s.Problems(store.Filter{Status: store.FilterPending})
	if err != nil || len(rows) != 1 {
		t.Fatalf("pending: %v %v", rows, err)
	}
	id := strconv.FormatInt(rows[0].ID, 10)
	list := func(query string) []store.Row {
		t.Helper()
		var got []store.Row
		if code := call(t, h, "GET", "/api/problems?"+query, "", &got); code != 200 {
			t.Fatalf("%s: %d", query, code)
		}
		return got
	}
	var row store.Row
	if code := call(t, h, "POST", "/api/problems/"+id+"/skip", `{"skip":true}`, &row); code != 200 {
		t.Fatalf("skip: %d", code)
	}
	if !row.Skip || row.Pending {
		t.Errorf("answer: skip %v, pending %v", row.Skip, row.Pending)
	}
	if got := list("status=pending"); len(got) != 0 {
		t.Errorf("待复盘 still holds %v", got)
	}
	if got := list("status=skipped"); len(got) != 1 || got[0].ID != rows[0].ID {
		t.Errorf("skipped list %v", got)
	}
	// The detail page is where it is put back, so it has to show the mark.
	var d store.Detail
	if code := call(t, h, "GET", "/api/problems/"+id, "", &d); code != 200 || !d.Skip {
		t.Errorf("detail: %d, skip %v", code, d.Skip)
	}
	if code := call(t, h, "POST", "/api/problems/"+id+"/skip", `{"skip":false}`, &row); code != 200 || row.Skip {
		t.Errorf("put back: %d, skip %v", code, row.Skip)
	}
	if got := list("status=pending"); len(got) != 1 {
		t.Errorf("待复盘 after putting it back: %v", got)
	}
	// What the route refuses: no skip, a bad one, an id that isn't there.
	for _, c := range []struct {
		path, body string
		code       int
	}{
		{"/api/problems/" + id + "/skip", `{}`, 400},
		{"/api/problems/" + id + "/skip", `{"skip":"yes"}`, 400},
		{"/api/problems/9999/skip", `{"skip":true}`, 404},
	} {
		if got := call(t, h, "POST", c.path, c.body, nil); got != c.code {
			t.Errorf("%s %s: %d, want %d", c.path, c.body, got, c.code)
		}
	}
}

func TestProblemsRouteFiltersBySubmissionCount(t *testing.T) {
	h := dataHandler(t)
	s := h.Data.Store
	// One problem with a single submission, one that took three.
	for i, verdicts := range [][]string{{"AC"}, {"WA", "WA", "AC"}} {
		pid := []string{"P1000", "P1001"}[i]
		run, err := s.BeginImport("manual", "luogu", nil, int64(i+1))
		if err != nil {
			t.Fatal(err)
		}
		batch := store.Batch{Problems: []store.ProblemIn{{PID: pid, Title: pid, DiffLevel: 3}}}
		for j, v := range verdicts {
			batch.Submissions = append(batch.Submissions, store.SubmissionIn{
				PID: pid, SubmittedAt: int64(100 + 10*i + j), Verdict: v, Source: "manual"})
		}
		if _, err := s.FinishImport(run, batch, int64(i+2)); err != nil {
			t.Fatal(err)
		}
	}
	list := func(query string) []store.Row {
		t.Helper()
		var rows []store.Row
		if code := call(t, h, "GET", "/api/problems"+query, "", &rows); code != 200 {
			t.Fatalf("%s: %d", query, code)
		}
		return rows
	}
	if got := list(""); len(got) != 2 {
		t.Fatalf("%d problems with no filter", len(got))
	}
	if got := list("?min_attempts=2"); len(got) != 1 || got[0].PID != "P1001" {
		t.Errorf("≥2: %v", got)
	}
	// It combines with the other filters, and a value it can't mean is refused:
	// a single submission is the whole list, so 1 is not a filter.
	if got := list("?min_attempts=2&status=failed"); len(got) != 0 {
		t.Errorf("≥2 and failed: %v", got)
	}
	if code := call(t, h, "GET", "/api/problems?min_attempts=1", "", nil); code != 400 {
		t.Errorf("min_attempts=1: %d, want 400", code)
	}
	if code := call(t, h, "GET", "/api/problems?min_attempts=0", "", nil); code != 400 {
		t.Errorf("min_attempts=0: %d, want 400", code)
	}
	if code := call(t, h, "GET", "/api/problems?min_attempts=abc", "", nil); code != 400 {
		t.Errorf("min_attempts=abc: %d, want 400", code)
	}
}
