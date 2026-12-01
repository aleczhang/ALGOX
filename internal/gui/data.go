package gui

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"algox/internal/appdir"
	"algox/internal/settings"
	"algox/internal/source/atcoder"
	"algox/internal/source/codeforces"
	"algox/internal/source/luogu"
	"algox/internal/store"
)

// Data is algox.db for the page's data routes. Store is nil when the file
// couldn't be opened; Problem then says why, the page shows it, and the
// data routes answer 503 while Settings keeps working.
type Data struct {
	Store   *store.Store
	Problem string
	// Sync runs account syncs; nil means none can run.
	Sync *Syncer
}

// OpenData opens algox.db in algox's data folder.
func OpenData() Data {
	path, err := appdir.File(store.FileName)
	if err != nil {
		return Data{Problem: err.Error()}
	}
	s, err := store.Open(path)
	if err != nil {
		return Data{Problem: err.Error()}
	}
	// The queue the database just seeded was the one a floor of 0 gives; apply
	// the saved floor so the first look at 复习 is already the user's choice.
	if st, err := settings.Load(); err == nil {
		_ = s.SetReviewFloor(st.ReviewFloor)
	}
	return Data{Store: s, Sync: NewSyncer(codeforces.New(), atcoder.New(), luogu.New())}
}

// Close closes the database, if it is open.
func (d Data) Close() {
	if d.Store != nil {
		d.Store.Close()
	}
}

// dataRoutes are the routes of assets/store.js, on the window's handler
// and a browser's alike.
func (h *Handler) dataRoutes() {
	get := func(path string, fn func(*store.Store, *http.Request) (any, error)) {
		h.mux.HandleFunc("GET "+path, h.withStore(http.StatusInternalServerError, fn))
	}
	post := func(path string, fn func(*store.Store, *http.Request) (any, error)) {
		h.mux.HandleFunc("POST "+path, h.withStore(http.StatusBadRequest, fn))
	}
	get("/api/platforms", func(s *store.Store, _ *http.Request) (any, error) { return s.Platforms() })
	post("/api/platforms", addPlatform)
	get("/api/problems", problems)
	get("/api/problems/{id}", func(s *store.Store, r *http.Request) (any, error) {
		id, err := pathID(r)
		if err != nil {
			return nil, err
		}
		return s.Problem(id)
	})
	post("/api/problems/{id}/review", saveReview)
	post("/api/problems/{id}/skip", setSkip)
	h.planRoutes(post)
	get("/api/plan/gaps", h.gaps)
	get("/api/overview", overview)
	get("/api/review", func(s *store.Store, _ *http.Request) (any, error) { return s.Due(time.Now()) })
	get("/api/stats", func(s *store.Store, _ *http.Request) (any, error) { return s.Stats(time.Now()) })
	post("/api/review/{id}/grade", gradeReview)
	get("/api/accounts", func(s *store.Store, _ *http.Request) (any, error) { return s.Accounts() })
	post("/api/accounts", h.setAccount)
	post("/api/accounts/{id}/sync", h.sync)
	get("/api/imports", func(s *store.Store, _ *http.Request) (any, error) { return s.Imports() })
	// The cookie routes need no database: a cookie can be pasted while the
	// data can't be opened, and it isn't stored there.
	h.mux.HandleFunc("GET /api/luogu/cookie", h.plain(0, h.luoguCookie))
	h.mux.HandleFunc("POST /api/luogu/cookie", h.plain(http.StatusBadRequest, h.setLuoguCookie))
	h.mux.HandleFunc("DELETE /api/luogu/cookie", h.plain(0, h.clearLuoguCookie))
	// A pasted problem link is read here, where the platforms are.
	get("/api/link", func(s *store.Store, r *http.Request) (any, error) {
		return s.ParseLink(r.URL.Query().Get("url"))
	})
	post("/api/import/paste", importPaste)
	post("/api/import/manual", addManual)
}

// badRequest marks an error in what the page sent.
type badRequest struct{ error }

func (e badRequest) Unwrap() error { return e.error }

// withStore answers fn's value as JSON. An error is 404 for a missing id,
// 400 for a bad request, else code; with no database every route is 503.
func (h *Handler) withStore(code int, fn func(*store.Store, *http.Request) (any, error)) http.HandlerFunc {
	return h.answer(code, func(r *http.Request) (any, error) { return fn(h.Data.Store, r) }, nil)
}

// answer runs a route, answering its value as JSON or its error as a code.
func (h *Handler) answer(code int, withStore func(*http.Request) (any, error), fn func(*http.Request) (any, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if withStore != nil && h.Data.Store == nil {
			http.Error(w, "the data can't be used: "+h.Data.Problem, http.StatusServiceUnavailable)
			return
		}
		run := fn
		if withStore != nil {
			run = withStore
		}
		v, err := run(r)
		switch {
		case errors.Is(err, errBusy):
			http.Error(w, err.Error(), http.StatusConflict)
		case errors.Is(err, store.ErrNotFound):
			http.Error(w, err.Error(), http.StatusNotFound)
		case errors.As(err, new(badRequest)):
			http.Error(w, err.Error(), http.StatusBadRequest)
		case err != nil:
			http.Error(w, err.Error(), code)
		default:
			writeJSON(w, v)
		}
	}
}

// plain answers a route that needs no database.
func (h *Handler) plain(code int, fn func(*http.Request) (any, error)) http.HandlerFunc {
	return h.answer(code, nil, fn)
}

// decode reads a POST's JSON body into v.
func decode(r *http.Request, v any) error {
	dec := json.NewDecoder(http.MaxBytesReader(nil, r.Body, 8<<20))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return badRequest{err}
	}
	return nil
}

func pathID(r *http.Request) (int64, error) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		return 0, badRequest{errors.New("bad id")}
	}
	return id, nil
}

func problems(s *store.Store, r *http.Request) (any, error) {
	q := r.URL.Query()
	levels, err := levels(q["level"])
	if err != nil {
		return nil, err
	}
	least, err := minAttempts(q.Get("min_attempts"))
	if err != nil {
		return nil, err
	}
	return s.Problems(store.Filter{Q: q.Get("q"), Platform: q.Get("platform"), Status: q.Get("status"),
		Pending: q.Get("pending") == "1", Skipped: q.Get("skipped") == "1", Levels: levels,
		MinAttempts: least})
}

// minAttempts reads min_attempts: the smallest number of submissions to keep.
// Empty is every count; anything else is 2 to 99, since a single submission is
// the whole list.
func minAttempts(v string) (int, error) {
	if v == "" {
		return 0, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 2 || n > 99 {
		return 0, badRequest{fmt.Errorf("bad min_attempts %q: 2 to 99", v)}
	}
	return n, nil
}

// levels reads the repeated level= parameter into the levels to keep: the
// difficulty chips send one per level they have on, and none is every level.
func levels(vs []string) ([]int, error) {
	var out []int
	seen := map[int]bool{}
	for _, v := range vs {
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 || n > 8 {
			return nil, badRequest{fmt.Errorf("bad level %q: 0 to 8", v)}
		}
		if !seen[n] {
			seen[n] = true
			out = append(out, n)
		}
	}
	return out, nil
}

// setSkip takes a problem out of the review work, or puts it back: the body is
// {"skip": true|false} and the answer is the problem as the list now shows it.
func setSkip(s *store.Store, r *http.Request) (any, error) {
	id, err := pathID(r)
	if err != nil {
		return nil, err
	}
	var in struct {
		Skip *bool `json:"skip"`
	}
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	if in.Skip == nil {
		return nil, badRequest{errors.New("skip must be true or false")}
	}
	return s.SetSkip(id, *in.Skip, time.Now())
}

func saveReview(s *store.Store, r *http.Request) (any, error) {
	id, err := pathID(r)
	if err != nil {
		return nil, err
	}
	var in store.ReviewInput
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	return s.SaveReview(id, in, time.Now().Unix())
}

func addPlatform(s *store.Store, r *http.Request) (any, error) {
	var in struct {
		Name    string `json:"name"`
		Engine  string `json:"engine"`
		BaseURL string `json:"base_url"`
	}
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	return s.AddPlatform(in.Name, in.Engine, in.BaseURL)
}

// setAccount adds an account; a Codeforces or AtCoder handle is checked on
// its site first, and a Codeforces one is stored as Codeforces writes it.
func (h *Handler) setAccount(s *store.Store, r *http.Request) (any, error) {
	var in struct {
		Platform string `json:"platform"`
		Handle   string `json:"handle"`
	}
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	in.Handle = strings.TrimSpace(in.Handle)
	if in.Handle == "" {
		return nil, badRequest{errors.New("enter a handle")}
	}
	handle, err := h.Data.Sync.handle(r, in.Platform, in.Handle)
	if err != nil {
		return nil, err
	}
	if _, err := s.SetAccount(in.Platform, handle); err != nil {
		return nil, err
	}
	return s.Accounts()
}

// sync starts an account's sync and answers its import's id; the page
// follows it in /api/imports.
func (h *Handler) sync(s *store.Store, r *http.Request) (any, error) {
	id, err := pathID(r)
	if err != nil {
		return nil, err
	}
	if h.Data.Sync == nil {
		return nil, errors.New("syncing is off")
	}
	run, err := h.Data.Sync.Start(s, id)
	if err != nil {
		return nil, err
	}
	return map[string]int64{"run": run}, nil
}

func overview(s *store.Store, _ *http.Request) (any, error) {
	now := time.Now()
	o, err := s.Overview(now.Unix())
	if err != nil {
		return nil, err
	}
	if o.DueCount, err = s.DueCount(now); err != nil {
		return nil, err
	}
	return o, nil
}

// gradeReview records how a problem went and answers it as it is now.
func gradeReview(s *store.Store, r *http.Request) (any, error) {
	id, err := pathID(r)
	if err != nil {
		return nil, err
	}
	var in struct {
		Grade store.Grade `json:"grade"`
	}
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	now := time.Now()
	task, err := s.Grade(id, in.Grade, now)
	if err != nil {
		if strings.Contains(err.Error(), "unknown grade") {
			return nil, badRequest{err}
		}
		return nil, err
	}
	d, err := s.Problem(id)
	if err != nil {
		return nil, err
	}
	left, err := s.DueCount(now)
	if err != nil {
		return nil, err
	}
	return map[string]any{"task": task, "problem": d, "dueCount": left, "mastered": task.Mastered()}, nil
}

// runImport records one quick import: begun and finished at once.
func runImport(s *store.Store, kind, platform string, b store.Batch) (*store.ImportResult, error) {
	now := time.Now().Unix()
	run, err := s.BeginImport(kind, platform, nil, now)
	if err != nil {
		return nil, err
	}
	return s.FinishImport(run, b, now)
}

// pasteRow is one row the page parsed from a pasted table.
type pasteRow struct {
	PID         string   `json:"pid"`
	Title       string   `json:"title"`
	Verdict     string   `json:"verdict"`
	VerdictRaw  string   `json:"verdict_raw"`
	SubmittedAt int64    `json:"submitted_at"`
	Score       *float64 `json:"score"`
}

func importPaste(s *store.Store, r *http.Request) (any, error) {
	var in struct {
		Platform string     `json:"platform"`
		Rows     []pasteRow `json:"rows"`
	}
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	var b store.Batch
	seen := map[string]bool{}
	for _, row := range in.Rows {
		if !seen[row.PID] {
			seen[row.PID] = true
			b.Problems = append(b.Problems, store.ProblemIn{PID: row.PID, Title: row.Title})
		}
		b.Submissions = append(b.Submissions, store.SubmissionIn{PID: row.PID, SubmittedAt: row.SubmittedAt,
			Verdict: row.Verdict, VerdictRaw: row.VerdictRaw, Score: row.Score, Source: "paste"})
	}
	return runImport(s, "paste", in.Platform, b)
}

// addManual adds one problem, or one submission to a problem already
// there, and answers the problem's id.
func addManual(s *store.Store, r *http.Request) (any, error) {
	var in struct {
		Platform string   `json:"platform"`
		PID      string   `json:"pid"`
		Title    string   `json:"title"`
		URL      string   `json:"url"`
		Verdict  string   `json:"verdict"`
		Score    *float64 `json:"score"`
	}
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	if in.Platform == "" || in.PID == "" {
		return nil, badRequest{errors.New("platform and problem id are needed")}
	}
	b := store.Batch{
		Problems:    []store.ProblemIn{{PID: in.PID, Title: in.Title, URL: in.URL}},
		Submissions: []store.SubmissionIn{{PID: in.PID, SubmittedAt: time.Now().Unix(), Verdict: in.Verdict, Score: in.Score, Source: "manual"}},
	}
	if _, err := runImport(s, "manual", in.Platform, b); err != nil {
		return nil, err
	}
	id, err := s.ProblemID(in.Platform, in.PID)
	return map[string]int64{"id": id}, err
}
