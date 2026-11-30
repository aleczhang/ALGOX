package gui

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"algox/internal/catalog"
	"algox/internal/source/luogu"
	"algox/internal/store"
)

// The plan (docs/product/p0.md, 计划): problems the student means to do, before
// any submission exists. One takes a list of pasted links — one per line, or
// "platform pid" — reads what the platform's catalogue says about each, and
// adds them. A line that can't be read is reported; a line whose catalogue
// lookup failed is still planned, with the pid as its title.

// planLine is one pasted line, read or refused.
type planLine struct {
	Line      string `json:"line"`
	Platform  string `json:"platform"`
	PID       string `json:"pid"`
	Title     string `json:"title"`
	URL       string `json:"url"`
	DiffRaw   string `json:"diff_raw"`
	DiffLevel int    `json:"diff_level"`
	// Why says why a line could not be read; Note says what was missing while
	// reading it (no catalogue entry, the network, no Luogu cookie).
	Why  string `json:"why,omitempty"`
	Note string `json:"note,omitempty"`
	ID   int64  `json:"id,omitempty"` // once added

	contest *catalog.Contest // the catalogue's contest, for the write, not the page
	tags    []string
}

// planResult is a preview's or an add's answer.
type planResult struct {
	Items   []planLine `json:"items"`
	Failed  []planLine `json:"failed"`
	Added   int        `json:"added"`
	Already int        `json:"already"`
}

// plan routes: POST /api/plan/preview reads the lines and answers what they
// would add; POST /api/plan/add does it; POST /api/plan/{id}/remove takes a
// problem back out.
func (h *Handler) planRoutes(post func(string, func(*store.Store, *http.Request) (any, error))) {
	post("/api/plan/preview", h.planPreview)
	post("/api/plan/add", h.planAdd)
	// A problem whose catalogue was never read — planned without a title, or
	// synced under its id — is read again on an explicit refresh.
	post("/api/problems/{id}/refresh", h.refreshProblem)
	post("/api/plan/{id}/remove", func(s *store.Store, r *http.Request) (any, error) {
		id, err := pathID(r)
		if err != nil {
			return nil, err
		}
		return map[string]bool{"removed": true}, s.RemovePlan(id)
	})
}

// planInput is what both plan routes take: the lines as the page split them.
type planInput struct {
	Links []string `json:"links"`
}

// readPlan reads every line into what the plan would hold, without writing.
func (h *Handler) readPlan(r *http.Request) (*planResult, error) {
	var in planInput
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	s := h.Data.Store
	platforms, err := s.Platforms()
	if err != nil {
		return nil, err
	}
	known := map[string]bool{}
	for _, p := range platforms {
		known[p.ID] = true
	}
	ctx := r.Context()
	res := &planResult{Items: []planLine{}, Failed: []planLine{}}
	for _, raw := range in.Links {
		line := strings.TrimSpace(raw)
		if line == "" {
			continue
		}
		platform, pid, ok := readLine(s, known, line)
		if !ok {
			res.Failed = append(res.Failed, planLine{Line: line, Why: "not a problem link or a platform and a problem id"})
			continue
		}
		item := planLine{Line: line, Platform: platform, PID: pid}
		// A problem already stored knows its own title and difficulty: ask the
		// database before the network.
		if id, err := s.ProblemID(platform, pid); err == nil && id > 0 {
			if d, err := s.Problem(id); err == nil && d.Title != "" && d.Title != pid {
				item.Title, item.URL = d.Title, d.URL
				item.DiffRaw, item.DiffLevel = d.DiffRaw, d.DiffLevel
				res.Items = append(res.Items, item)
				continue
			}
		}
		r := h.resolver()
		e, found, err := r.Lookup(ctx, platform, pid)
		switch {
		case errors.Is(err, luogu.ErrNoCookie):
			item.Note = "a Luogu cookie is needed to read a problem's title and difficulty"
		case err != nil:
			item.Note = "the catalogue could not be read: " + err.Error()
		case !found && platform == "luogu" && r.Luogu == nil:
			item.Note = "a Luogu cookie is needed to read a problem's title and difficulty"
		case !found:
			item.Note = "the catalogue does not know this problem"
		default:
			item.Title, item.URL, item.DiffRaw, item.DiffLevel = e.Title, e.URL, e.DiffRaw, e.DiffLevel
			item.contest, item.tags = e.Contest, e.Tags
		}
		if item.Title == "" || item.Title == pid {
			item.Title = ""
			item.Note = join(item.Note, "it is planned under its id")
		}
		if item.URL == "" {
			item.URL = catalog.URL(platform, pid)
		}
		res.Items = append(res.Items, item)
	}
	if len(res.Items) == 0 && len(res.Failed) == 0 {
		return nil, badRequest{errors.New("paste at least one problem link")}
	}
	return res, nil
}

// planPreview answers what the lines would add, writing nothing.
func (h *Handler) planPreview(_ *store.Store, r *http.Request) (any, error) {
	return h.readPlan(r)
}

// planAdd reads the lines and puts their problems in the plan.
func (h *Handler) planAdd(s *store.Store, r *http.Request) (any, error) {
	res, err := h.readPlan(r)
	if err != nil {
		return nil, err
	}
	now := time.Now().Unix()
	byPlatform := map[string][]store.PlanIn{}
	var order []string
	for _, it := range res.Items {
		if _, ok := byPlatform[it.Platform]; !ok {
			order = append(order, it.Platform)
		}
		byPlatform[it.Platform] = append(byPlatform[it.Platform], store.PlanIn{
			PID: it.PID, Title: it.Title, URL: it.URL, DiffRaw: it.DiffRaw, DiffLevel: it.DiffLevel,
			Contest: contestIn(it.contest), Tags: it.tags,
		})
	}
	for _, platform := range order {
		plans, err := s.SetPlan(platform, byPlatform[platform], now)
		if err != nil {
			return nil, err
		}
		for i, p := range plans {
			for j := range res.Items {
				if res.Items[j].Platform == platform && res.Items[j].PID == byPlatform[platform][i].PID {
					res.Items[j].ID = p.ID
				}
			}
			if p.Already {
				res.Already++
			} else {
				res.Added++
			}
		}
	}
	return res, nil
}

// join adds a note's clause, with the sentence break the notes lack.
func join(note, clause string) string {
	if note == "" {
		return clause
	}
	return note + "; " + clause
}

// readLine reads one pasted line into a platform and a problem id: a problem
// address ALGOX knows, else "platform pid" (atcoder abc350_d).
func readLine(s *store.Store, platforms map[string]bool, line string) (string, string, bool) {
	if l, err := s.ParseLink(line); err == nil && l != nil {
		return l.Platform, l.PID, true
	}
	fields := strings.Fields(line)
	if len(fields) == 2 && platforms[fields[0]] && fields[1] != "" {
		return fields[0], fields[1], true
	}
	return "", "", false
}

// resolver is the catalogue resolver, made once: it keeps what it read in
// memory for the rest of the run.
func (h *Handler) resolver() *catalog.Resolver {
	if h.Catalog != nil {
		return h.Catalog
	}
	h.plan.Do(func() { h.cat = catalog.New(h.luoguReader()) })
	return h.cat
}

// luoguReader reads one Luogu problem page. luogu.New() reads the saved cookie
// on every call, so a cookie pasted after a first lookup takes effect at once,
// and one client keeps the site's one-second pace across a whole refresh.
func (h *Handler) luoguReader() func(context.Context, string) (catalog.Entry, bool, error) {
	return catalog.LuoguReader(luogu.New())
}

// refreshAnswer is a refresh's answer: the problem as it now is, and what the
// catalogue had to say about it.
type refreshAnswer struct {
	Problem *store.Detail `json:"problem"`
	Note    string        `json:"note"`
}

// refreshProblem reads one problem's catalogue entry again and writes it.
func (h *Handler) refreshProblem(s *store.Store, r *http.Request) (any, error) {
	id, err := pathID(r)
	if err != nil {
		return nil, err
	}
	d, err := s.Problem(id)
	if err != nil {
		return nil, err
	}
	ctx := r.Context()
	res := h.resolver()
	e, found, err := res.Lookup(ctx, d.Platform.ID, d.PID)
	note := ""
	switch {
	case errors.Is(err, luogu.ErrNoCookie):
		note = "a Luogu cookie is needed to read a problem's title and difficulty"
		found = false
		err = nil
	case err != nil:
		note = "the catalogue could not be read: " + err.Error()
	case !found && d.Platform.ID == "luogu" && res.Luogu == nil:
		note = "a Luogu cookie is needed to read a problem's title and difficulty"
	case !found:
		note = "the catalogue does not know this problem"
	}
	if err != nil || !found {
		// Nothing is written: a refresh that learned nothing leaves the row be.
		return refreshAnswer{Problem: d, Note: note}, nil
	}
	fresh, err := s.RefreshProblem(id, store.PlanIn{
		PID: d.PID, Title: e.Title, URL: e.URL, DiffRaw: e.DiffRaw, DiffLevel: e.DiffLevel,
		Contest: contestIn(e.Contest), Tags: e.Tags,
	})
	if err != nil {
		return nil, err
	}
	return refreshAnswer{Problem: fresh, Note: note}, nil
}

// gaps answers the planned problems whose catalogue has not been read yet, for
// the page to refresh one at a time.
func (h *Handler) gaps(s *store.Store, _ *http.Request) (any, error) {
	items, err := s.PlanGaps()
	if err != nil {
		return nil, err
	}
	return map[string]any{"items": items}, nil
}

// contestIn is the catalogue's contest as a plan and a refresh both want it.
func contestIn(e *catalog.Contest) *store.ContestIn {
	if e == nil {
		return nil
	}
	c := &store.ContestIn{RemoteID: e.RemoteID, Title: e.Title, StartAt: &e.Start}
	if e.Duration > 0 {
		d := e.Duration
		c.DurationS = &d
	}
	return c
}
