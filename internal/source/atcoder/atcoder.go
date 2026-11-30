// Package atcoder syncs an AtCoder account. AtCoder has no public API for
// submissions, so this reads AtCoder Problems (kenkoooo.com/atcoder), a
// community project that mirrors them; its author asks for at least a
// second between calls. Only problems the account submitted to come in.
package atcoder

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"algox/internal/store"
)

// PlatformID is AtCoder's id in algox.db.
const PlatformID = "atcoder"

// PageLimit is the most submissions one call returns.
const PageLimit = 500

// Overlap is how far before an account's newest stored submission a sync
// still reads, so a changed result is picked up.
const Overlap = 3 * 24 * 3600

// Client calls AtCoder Problems, no faster than one call per Gap.
type Client struct {
	Data  string // resources and API's root, "https://kenkoooo.com/atcoder"
	Site  string // "https://atcoder.jp", for the handle check
	HTTP  *http.Client
	Gap   time.Duration
	Retry time.Duration

	mu   sync.Mutex
	last time.Time
}

// New is a client of the real service.
func New() *Client {
	return &Client{
		Data:  "https://kenkoooo.com/atcoder",
		Site:  "https://atcoder.jp",
		HTTP:  &http.Client{Timeout: 120 * time.Second},
		Gap:   time.Second,
		Retry: 5 * time.Second,
	}
}

// Handle checks the user exists on AtCoder and keeps the spelling given:
// AtCoder's user pages answer either case, and its submissions carry the
// spelling the account actually uses.
func (c *Client) Handle(ctx context.Context, handle string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", c.Site+"/users/"+url.PathEscape(handle), nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "algox")
	res, err := c.HTTP.Do(req)
	if err != nil {
		return "", fmt.Errorf("AtCoder: %w", err)
	}
	io.Copy(io.Discard, res.Body)
	res.Body.Close()
	switch res.StatusCode {
	case http.StatusOK:
		return handle, nil
	case http.StatusNotFound:
		return "", fmt.Errorf("AtCoder has no user %s", handle)
	default:
		return "", fmt.Errorf("AtCoder answered %s for user %s", res.Status, handle)
	}
}

// busyError is a refusal for calling too often.
type busyError struct{ status string }

func (e busyError) Error() string { return "AtCoder Problems: " + e.status + " (slow down)" }

// call waits its turn and does one GET, retrying once after Retry when the
// service says to slow down.
func (c *Client) call(ctx context.Context, u string, out any) error {
	err := c.once(ctx, u, out)
	var b busyError
	if errors.As(err, &b) {
		if werr := sleep(ctx, c.Retry); werr != nil {
			return werr
		}
		err = c.once(ctx, u, out)
	}
	return err
}

func (c *Client) once(ctx context.Context, u string, out any) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if wait := c.Gap - time.Since(c.last); wait > 0 {
		if err := sleep(ctx, wait); err != nil {
			return err
		}
	}
	defer func() { c.last = time.Now() }()

	req, err := http.NewRequestWithContext(ctx, "GET", u, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "algox")
	res, err := c.HTTP.Do(req)
	if err != nil {
		return fmt.Errorf("AtCoder Problems: %w", err)
	}
	defer res.Body.Close()
	switch res.StatusCode {
	case http.StatusOK:
	case http.StatusTooManyRequests, http.StatusServiceUnavailable:
		return busyError{res.Status}
	default:
		return fmt.Errorf("AtCoder Problems answered %s", res.Status)
	}
	body, err := io.ReadAll(io.LimitReader(res.Body, 64<<20))
	if err != nil {
		return err
	}
	if err := json.Unmarshal(body, out); err != nil {
		return fmt.Errorf("AtCoder Problems answered something that isn't its JSON: %w", err)
	}
	return nil
}

func sleep(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

// Submission is one submission as AtCoder Problems gives it.
type Submission struct {
	ID       int64   `json:"id"`
	Epoch    int64   `json:"epoch_second"`
	Problem  string  `json:"problem_id"`
	Contest  string  `json:"contest_id"`
	User     string  `json:"user_id"`
	Language string  `json:"language"`
	Point    float64 `json:"point"`
	Result   string  `json:"result"`
	TimeMS   int64   `json:"execution_time"`
}

// Problem is one entry of problems.json.
// Problem is one entry of problems.json. That file groups a problem under the
// contest the entry is for, which can be a practice contest that reused it (AtCoder
// Daily Training lists abc301_e as its H), and its title begins with that
// contest's index — "H. Pac-Takahashi". Name is the problem's own title, so it
// is the one ALGOX stores; Title is only a fallback for a file that has none.
type Problem struct {
	ID      string `json:"id"`
	Contest string `json:"contest_id"`
	Name    string `json:"name"`
	Title   string `json:"title"`
}

// Contest is one entry of contests.json.
type Contest struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	Start    int64  `json:"start_epoch_second"`
	Duration int64  `json:"duration_second"`
}

// Model is one entry of problem-models.json: the estimated difficulty.
type Model struct {
	Difficulty *float64 `json:"difficulty"`
}

// Submissions reads the user's submissions from fromSecond, oldest first,
// page by page.
func (c *Client) Submissions(ctx context.Context, user string, fromSecond int64) ([]Submission, error) {
	var all []Submission
	from := fromSecond
	for {
		var page []Submission
		u := fmt.Sprintf("%s/atcoder-api/v3/user/submissions?user=%s&from_second=%d", c.Data, url.QueryEscape(user), from)
		if err := c.call(ctx, u, &page); err != nil {
			return nil, err
		}
		all = append(all, page...)
		if len(page) < PageLimit {
			return all, nil
		}
		from = page[len(page)-1].Epoch + 1
	}
}

// Resources are what a sync needs besides the submissions: names, contests
// and difficulty estimates, fetched only when something new appears.
type Resources struct {
	contests map[string]Contest
	problems map[string]Problem
	models   map[string]Model
}

// Load reads contests, problems and difficulty models, one call each.
func (c *Client) Load(ctx context.Context) (*Resources, error) {
	r := &Resources{}
	var contests []Contest
	if err := c.call(ctx, c.Data+"/resources/contests.json", &contests); err != nil {
		return nil, err
	}
	r.contests = map[string]Contest{}
	for _, x := range contests {
		r.contests[x.ID] = x
	}
	var problems []Problem
	if err := c.call(ctx, c.Data+"/resources/problems.json", &problems); err != nil {
		return nil, err
	}
	r.problems = map[string]Problem{}
	for _, x := range problems {
		x.Title = problemTitle(x)
		r.problems[x.ID] = x
	}
	if err := c.call(ctx, c.Data+"/resources/problem-models.json", &r.models); err != nil {
		return nil, err
	}
	return r, nil
}

// problemTitle is a problem's own title: problems.json's name, which has no
// index in front of it, else the title with its "<index>. " prefix taken off.
func problemTitle(p Problem) string {
	if n := strings.TrimSpace(p.Name); n != "" {
		return n
	}
	return PlainTitle(p.Title)
}

// PlainTitle takes a "<index>. " prefix off a title — problems.json's own
// titles begin with the index of the contest the entry is for, which for a
// problem reused by a practice contest is that contest's letter
// ("H. Pac-Takahashi" for abc301_e). Stray spaces go too. A title without such
// a prefix comes back unchanged.
func PlainTitle(title string) string {
	t := strings.TrimSpace(title)
	if i := strings.Index(t, ". "); i > 0 && i <= 5 && isIndex(t[:i]) {
		return strings.TrimSpace(t[i+2:])
	}
	return t
}

// isIndex says whether s looks like a problem index — "A", "Ex", "A2" — rather
// than the start of a title.
func isIndex(s string) bool {
	for _, r := range s {
		if !(r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z' || r >= '0' && r <= '9') {
			return false
		}
	}
	return s != ""
}

// NewResources is the three maps Load reads, for a caller whose catalogue came
// from somewhere else (the app keeps a copy for the plan's refreshes).
func NewResources(problems map[string]Problem, contests map[string]Contest, models map[string]Model) *Resources {
	if problems == nil {
		problems = map[string]Problem{}
	}
	if contests == nil {
		contests = map[string]Contest{}
	}
	if models == nil {
		models = map[string]Model{}
	}
	return &Resources{problems: problems, contests: contests, models: models}
}

// Problems, Contests and Models are what Load read: every problem's name and
// contest, every contest, and the difficulty estimates.
func (r *Resources) Problems() map[string]Problem { return r.problems }
func (r *Resources) Contests() map[string]Contest { return r.contests }
func (r *Resources) Models() map[string]Model     { return r.models }

// unfinished says whether a submission is still being judged.
func unfinished(result string) bool { return result == "" || result == "WJ" }

// verdicts maps AtCoder's results to ALGOX's (docs/product/p0.md).
var verdicts = map[string]string{
	"AC":  "AC",
	"WA":  "WA",
	"TLE": "TLE",
	"MLE": "MLE",
	"RE":  "RE",
	"CE":  "CE",
}

// Verdict is the ALGOX verdict of an AtCoder result; others are OTHER.
func Verdict(result string) string {
	if a, ok := verdicts[result]; ok {
		return a
	}
	return "OTHER"
}

// Level is the unified level 1–8 of an estimated difficulty, 0 when there
// is none (docs/product/p0.md, 统一难度档位: AtCoder's own estimates).
//
// The bands are fitted, not guessed: they are where Luogu's own label for
// the 4813 problems it mirrors from AtCoder changes, as migration 004
// applies to the rows already stored. Read the table in p0.md before
// moving a number here — it is the same one. tools/levelcal/ is the script
// that produced them; run it rather than editing a bound by hand.
func Level(d float64) int {
	switch {
	case d < 250:
		return 1
	case d < 700:
		return 2
	case d < 1300:
		return 3
	case d < 1900:
		return 4
	case d < 2400:
		return 5
	case d < 2500:
		return 6
	case d < 3100:
		return 7
	default:
		return 8
	}
}

// inContest says whether a submission was made while its contest ran; nil
// when its contest isn't known.
func inContest(s Submission, contests map[string]Contest) *bool {
	c, ok := contests[s.Contest]
	if !ok || c.Start <= 0 || c.Duration <= 0 {
		return nil
	}
	v := s.Epoch >= c.Start && s.Epoch < c.Start+c.Duration
	return &v
}

// Loader reads the resources a batch needs: the problems and contests it names
// that are not stored yet. It is how the app hands the sync the catalogue copy
// the plan already keeps, instead of four megabytes every time a new problem
// appears.
type Loader func(ctx context.Context, problems, contests []string) (*Resources, error)

// Missing is what a batch needs from the catalogue: the ids its submissions
// name that are not stored yet, problems and contests apart.
func Missing(subs []Submission, knownProblems, knownContests map[string]bool) (problems, contests []string) {
	seenP, seenC := map[string]bool{}, map[string]bool{}
	for _, s := range subs {
		if unfinished(s.Result) {
			continue
		}
		if !knownProblems[s.Problem] && !seenP[s.Problem] {
			seenP[s.Problem] = true
			problems = append(problems, s.Problem)
		}
		if s.Contest != "" && !knownContests[s.Contest] && !seenC[s.Contest] {
			seenC[s.Contest] = true
			contests = append(contests, s.Contest)
		}
	}
	return problems, contests
}

// NeedResources says whether the submissions name a problem or contest not
// stored yet, so Load is worth its three calls.
func NeedResources(subs []Submission, knownProblems, knownContests map[string]bool) bool {
	for _, s := range subs {
		if unfinished(s.Result) {
			continue
		}
		if !knownProblems[s.Problem] || !knownContests[s.Contest] {
			return true
		}
	}
	return false
}

// Batch turns the judged submissions into a store batch. res gives titles,
// contests and difficulties; without it a problem keeps its id as its
// title. The cursor is the newest submission's time.
func Batch(subs []Submission, res *Resources) store.Batch {
	var b store.Batch
	seen := map[string]bool{}
	var newest int64
	for _, s := range subs {
		if unfinished(s.Result) {
			continue
		}
		if !seen[s.Problem] {
			seen[s.Problem] = true
			in := store.ProblemIn{PID: s.Problem, Title: s.Problem,
				URL: "https://atcoder.jp/contests/" + s.Contest + "/tasks/" + s.Problem}
			if res != nil {
				if p, ok := res.problems[s.Problem]; ok && p.Title != "" {
					in.Title = p.Title
				}
				if m, ok := res.models[s.Problem]; ok && m.Difficulty != nil {
					in.DiffRaw = strconv.FormatFloat(*m.Difficulty, 'f', -1, 64)
					in.DiffLevel = Level(*m.Difficulty)
				}
			}
			if s.Contest != "" {
				c := &store.ContestIn{RemoteID: s.Contest, Title: s.Contest}
				if res != nil {
					if x, ok := res.contests[s.Contest]; ok {
						if x.Title != "" {
							c.Title = x.Title
						}
						if x.Start > 0 {
							c.StartAt = &x.Start
						}
						if x.Duration > 0 {
							c.DurationS = &x.Duration
						}
					}
				}
				in.Contest = c
			}
			b.Problems = append(b.Problems, in)
		}
		id := strconv.FormatInt(s.ID, 10)
		ms := s.TimeMS
		point := s.Point
		var contests map[string]Contest
		if res != nil {
			contests = res.contests
		}
		b.Submissions = append(b.Submissions, store.SubmissionIn{
			PID: s.Problem, RemoteID: &id, SubmittedAt: s.Epoch, Verdict: Verdict(s.Result), VerdictRaw: s.Result,
			Score: &point, Language: s.Language, TimeMS: &ms, InContest: inContest(s, contests), Source: "api",
		})
		if s.Epoch > newest {
			newest = s.Epoch
		}
	}
	if newest > 0 {
		cursor := strconv.FormatInt(newest, 10)
		b.Cursor = &cursor
	}
	return b
}

// Sync reads the account's new submissions and writes them as one import,
// reporting the run's id through started as soon as it is recorded.
func Sync(ctx context.Context, c *Client, s *store.Store, accountID int64, now func() int64, started func(run int64)) (*store.ImportResult, error) {
	return SyncWith(ctx, c, s, accountID, now, started, nil)
}

// SyncWith is Sync through a catalogue loader: with one, a batch that names a
// problem nobody has stored yet is answered from the loader's copy, and only a
// copy that lacks it costs AtCoder Problems' three files again.
func SyncWith(ctx context.Context, c *Client, s *store.Store, accountID int64, now func() int64, started func(run int64), load Loader) (*store.ImportResult, error) {
	a, err := s.AccountByID(accountID)
	if err != nil {
		return nil, err
	}
	if a.Platform.ID != PlatformID {
		return nil, fmt.Errorf("account %d is on %s, not AtCoder", accountID, a.Platform.ID)
	}
	run, err := s.BeginImport("sync", PlatformID, &accountID, now())
	if err != nil {
		return nil, err
	}
	if started != nil {
		started(run)
	}
	b, err := fetch(ctx, c, s, a, load)
	if err != nil {
		if ferr := s.FailImport(run, err.Error(), now()); ferr != nil {
			return nil, errors.Join(err, ferr)
		}
		return nil, err
	}
	return s.FinishImport(run, b, now())
}

// fetch reads what a sync of account a brings.
func fetch(ctx context.Context, c *Client, s *store.Store, a *store.Account, load Loader) (store.Batch, error) {
	var from int64
	if a.Cursor != "" {
		last, err := s.LastSubmittedAt(a.ID)
		if err != nil {
			return store.Batch{}, err
		}
		if from = last - Overlap; from < 0 {
			from = 0
		}
	}
	subs, err := c.Submissions(ctx, a.Handle, from)
	if err != nil {
		return store.Batch{}, err
	}
	knownProblems, err := s.KnownProblems(PlatformID)
	if err != nil {
		return store.Batch{}, err
	}
	knownContests, err := s.KnownContests(PlatformID)
	if err != nil {
		return store.Batch{}, err
	}
	if !NeedResources(subs, knownProblems, knownContests) {
		return Batch(subs, nil), nil
	}
	var res *Resources
	switch {
	case load != nil:
		problems, contests := Missing(subs, knownProblems, knownContests)
		if res, err = load(ctx, problems, contests); err != nil {
			return store.Batch{}, err
		}
		if res == nil {
			return store.Batch{}, errors.New("the catalogue answered nothing")
		}
	default:
		if res, err = c.Load(ctx); err != nil {
			return store.Batch{}, err
		}
	}
	return Batch(subs, res), nil
}
