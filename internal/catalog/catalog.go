// Package catalog answers what a problem is before anyone has submitted it:
// its title, difficulty, contest and tags, taken from the platform's own list
// of problems. A problem in the plan needs this — a row reading only
// "abc350_d" tells the student nothing.
//
// AtCoder Problems and Codeforces each publish a whole catalogue in one
// response, so each is downloaded once and kept for a week (a stale copy is
// better than nothing when the network is out). Luogu publishes no such list:
// one problem is one page, so those are read one at a time.
package catalog

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"algox/internal/appdir"
	"algox/internal/source/atcoder"
	"algox/internal/source/codeforces"
	"algox/internal/source/luogu"
)

// Entry is what a catalogue knows about one problem.
type Entry struct {
	Title     string   `json:"title"`
	URL       string   `json:"url"`
	DiffRaw   string   `json:"diff_raw"`
	DiffLevel int      `json:"diff_level"`
	Tags      []string `json:"tags"`
	Contest   *Contest `json:"contest"`
}

// Contest is the contest a problem is from, when the catalogue says.
type Contest struct {
	RemoteID string `json:"remote_id"`
	Title    string `json:"title"`
	Start    int64  `json:"start"`
	Duration int64  `json:"duration"`
}

// TTL is how long a downloaded catalogue is used before another fetch.
const TTL = 7 * 24 * time.Hour

// Resolver reads the three platforms' catalogues. The two whole-catalogue
// fetches are fields so a test can stand in for the network; New fills them
// with the real clients.
type Resolver struct {
	Dir        string           // where the catalogues are kept
	Now        func() time.Time // for the age of a kept copy
	Atcoder    func(context.Context) (map[string]Entry, error)
	Codeforces func(context.Context) (map[string]Entry, error)
	Luogu      func(context.Context, string) (Entry, bool, error)

	mu   sync.Mutex
	held map[string]map[string]Entry // read once per run, then kept in memory
}

// New is a resolver of the real platforms, keeping its catalogues in algox's
// data folder. luoguReader may be nil, in which case a Luogu problem is
// planned without its title and difficulty.
func New(luoguReader func(context.Context, string) (Entry, bool, error)) *Resolver {
	dir, err := appdir.Dir()
	if err != nil {
		dir = os.TempDir() // no place to keep it: fetch every time
	}
	return &Resolver{
		Dir:        dir,
		Now:        time.Now,
		Atcoder:    atcoderCatalog,
		Codeforces: codeforcesCatalog,
		Luogu:      luoguReader,
	}
}

// Lookup answers one problem's entry. found is false when the platform's
// catalogue has no such problem — a mistyped id, or a platform that lists
// nothing — which the caller reports rather than treating as an error. err is
// only for something that went wrong while asking.
func (r *Resolver) Lookup(ctx context.Context, platform, pid string) (Entry, bool, error) {
	switch platform {
	case "atcoder", "codeforces":
		all, err := r.whole(ctx, platform, false)
		if err != nil {
			return Entry{}, false, err
		}
		e, ok := all[pid]
		return e, ok, nil
	case "luogu":
		if r.Luogu == nil {
			return Entry{}, false, nil
		}
		return r.Luogu(ctx, pid)
	}
	return Entry{}, false, nil
}

// whole is a platform's catalogue, from the kept copy when it is younger than
// TTL, else fetched and kept.
func (r *Resolver) whole(ctx context.Context, platform string, force bool) (map[string]Entry, error) {
	fetch := r.Atcoder
	if platform == "codeforces" {
		fetch = r.Codeforces
	}
	if fetch == nil {
		return nil, fmt.Errorf("no %s catalogue reader", platform)
	}
	r.mu.Lock()
	if m := r.held[platform]; m != nil && !force {
		r.mu.Unlock()
		return m, nil
	}
	r.mu.Unlock()
	path := filepath.Join(r.Dir, "catalog-"+platform+".json")
	kept, age, err := read(path)
	if err == nil && platform == "atcoder" {
		// A copy kept before titles lost their contest index still says
		// "H. Pac-Takahashi": repair it on the way out, so a refresh never
		// writes one back.
		for id, e := range kept {
			e.Title = atcoder.PlainTitle(e.Title)
			kept[id] = e
		}
	}
	now := r.now()
	if err == nil && now.Sub(age) < TTL && !force {
		r.hold(platform, kept)
		return kept, nil
	}
	fresh, ferr := fetch(ctx)
	if ferr != nil {
		if err == nil {
			r.hold(platform, kept)
			return kept, nil // a stale catalogue beats no answer
		}
		return nil, ferr
	}
	if werr := write(path, fresh, now); werr != nil && err != nil {
		return nil, werr // nothing kept it and nothing had it before
	}
	r.hold(platform, fresh)
	return fresh, nil
}

// hold keeps a catalogue in memory for the rest of the run: a pasted list of
// ten problems is ten lookups, and the file is megabytes.
func (r *Resolver) hold(platform string, entries map[string]Entry) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.held == nil {
		r.held = map[string]map[string]Entry{}
	}
	r.held[platform] = entries
}

func (r *Resolver) now() time.Time {
	if r.Now != nil {
		return r.Now()
	}
	return time.Now()
}

// kept is a catalogue on disk with the time it was fetched.
type kept struct {
	Fetched int64            `json:"fetched"`
	Entries map[string]Entry `json:"entries"`
}

func read(path string) (map[string]Entry, time.Time, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, time.Time{}, err
	}
	var k kept
	if err := json.Unmarshal(b, &k); err != nil {
		return nil, time.Time{}, err
	}
	return k.Entries, time.Unix(k.Fetched, 0), nil
}

func write(path string, entries map[string]Entry, now time.Time) error {
	b, err := json.Marshal(kept{Fetched: now.Unix(), Entries: entries})
	if err != nil {
		return err
	}
	return appdir.WriteFile(path, b, 0o600)
}

// atcoderCatalog reads AtCoder Problems' three files, once.
func atcoderCatalog(ctx context.Context) (map[string]Entry, error) {
	res, err := atcoder.New().Load(ctx)
	if err != nil {
		return nil, err
	}
	out := make(map[string]Entry, len(res.Problems()))
	for id, p := range res.Problems() {
		// The contest is the problem id's own prefix, not the fixture problems.json
		// groups it under: that can be a practice contest that reused the problem,
		// and the address would point there.
		contest, _, ok := strings.Cut(id, "_")
		if !ok {
			contest = p.Contest
		}
		e := Entry{Title: p.Title}
		if contest != "" {
			e.URL = "https://atcoder.jp/contests/" + contest + "/tasks/" + id
		}
		if c, ok := res.Contests()[contest]; ok {
			e.Contest = &Contest{RemoteID: contest, Title: c.Title, Start: c.Start, Duration: c.Duration}
		}
		if m, ok := res.Models()[id]; ok && m.Difficulty != nil {
			e.DiffRaw = strconv.FormatFloat(*m.Difficulty, 'f', -1, 64)
			e.DiffLevel = atcoder.Level(*m.Difficulty)
		}
		out[id] = e
	}
	return out, nil
}

// codeforcesCatalog reads the problemset, once.
func codeforcesCatalog(ctx context.Context) (map[string]Entry, error) {
	ps, err := codeforces.New().Problemset(ctx)
	if err != nil {
		return nil, err
	}
	out := make(map[string]Entry, len(ps))
	for id, p := range ps {
		e := Entry{
			Title:     p.Name,
			URL:       fmt.Sprintf("https://codeforces.com/problemset/problem/%d/%s", p.ContestID, p.Index),
			Tags:      p.Tags,
			Contest:   &Contest{RemoteID: strconv.FormatInt(p.ContestID, 10)},
			DiffLevel: codeforces.Level(p.Rating),
		}
		if p.Rating > 0 {
			e.DiffRaw = strconv.Itoa(p.Rating)
		}
		out[id] = e
	}
	return out, nil
}

// LuoguReader reads one Luogu problem's page. It answers found false for a pid
// the site has no problem for.
func LuoguReader(c *luogu.Client) func(context.Context, string) (Entry, bool, error) {
	return func(ctx context.Context, pid string) (Entry, bool, error) {
		p, err := c.Problem(ctx, pid)
		if err != nil {
			return Entry{}, false, err
		}
		// Luogu keeps no numeric difficulty of its own in the row: its level
		// is the site's own label, as the sync stores it.
		e := Entry{
			Title:     p.Name,
			URL:       "https://www.luogu.com.cn/problem/" + pid,
			DiffLevel: luogu.Level(p.Difficulty),
		}
		if len(p.Tags) > 0 {
			if names, err := c.Tags(ctx); err == nil {
				for _, id := range p.Tags {
					if n := names[id]; n != "" {
						e.Tags = append(e.Tags, n)
					}
				}
			}
		}
		return e, true, nil
	}
}

// URL is a problem's own address, built from its id, for when the catalogue
// knew nothing: the plan still links to it.
func URL(platform, pid string) string {
	switch platform {
	case "atcoder":
		if contest, _, ok := strings.Cut(pid, "_"); ok {
			return "https://atcoder.jp/contests/" + contest + "/tasks/" + pid
		}
	case "codeforces":
		i := 0
		for i < len(pid) && pid[i] >= '0' && pid[i] <= '9' {
			i++
		}
		if i > 0 && i < len(pid) {
			return "https://codeforces.com/problemset/problem/" + pid[:i] + "/" + pid[i:]
		}
	case "luogu":
		return "https://www.luogu.com.cn/problem/" + pid
	}
	return ""
}

// AtcoderResources is an atcoder.Loader: the catalogue copy this resolver keeps,
// as AtCoder's own resources, for a sync that has a new problem or contest to
// name. A copy that lacks what the sync needs is replaced by a fresh read —
// which is the point of asking for the ids — and so is a copy older than TTL.
func (r *Resolver) AtcoderResources(ctx context.Context, problems, contests []string) (*atcoder.Resources, error) {
	entries, err := r.whole(ctx, "atcoder", false)
	if err == nil && !covers(entries, problems, contests) {
		entries, err = r.whole(ctx, "atcoder", true)
	}
	if err != nil {
		return nil, err
	}
	// A fresh read can still be missing an id (a contest AtCoder Problems has
	// not caught up with). That is not a reason to fail the sync: atcoder.Batch
	// falls back to the problem's id, exactly as it does when Load has nothing.
	names := make(map[string]atcoder.Problem, len(entries))
	cs := make(map[string]atcoder.Contest)
	models := make(map[string]atcoder.Model)
	for id, e := range entries {
		contest := ""
		if e.Contest != nil {
			contest = e.Contest.RemoteID
			cs[contest] = atcoder.Contest{ID: contest, Title: e.Contest.Title, Start: e.Contest.Start, Duration: e.Contest.Duration}
		}
		names[id] = atcoder.Problem{ID: id, Contest: contest, Title: e.Title}
		if e.DiffRaw != "" {
			if d, err := strconv.ParseFloat(e.DiffRaw, 64); err == nil {
				models[id] = atcoder.Model{Difficulty: &d}
			}
		}
	}
	return atcoder.NewResources(names, cs, models), nil
}

// covers says whether the catalogue knows every id a sync asked for: the
// problems as keys, the contests as the contests those entries name.
func covers(entries map[string]Entry, problems, contests []string) bool {
	have := map[string]bool{}
	for _, e := range entries {
		if e.Contest != nil {
			have[e.Contest.RemoteID] = true
		}
	}
	for _, id := range problems {
		if _, ok := entries[id]; !ok {
			return false
		}
	}
	for _, id := range contests {
		if id != "" && !have[id] {
			return false
		}
	}
	return true
}
