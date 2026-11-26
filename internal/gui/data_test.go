package gui

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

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
