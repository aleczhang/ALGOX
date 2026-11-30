// Package codeforces syncs a Codeforces account: it reads the account's
// submissions from the API (https://codeforces.com/apiHelp), turns them
// into a store.Batch and writes it as one import. Only problems the account
// submitted to come in; the site's whole problem set is never fetched.
package codeforces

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

// PlatformID is Codeforces' id in algox.db.
const PlatformID = "codeforces"

// PageSize is how many submissions one user.status call asks for.
const PageSize = 1000

// Overlap is how far before an account's newest stored submission a sync
// still reads, so verdicts changed after the fact (system tests, hacks,
// SKIPPED) are picked up.
const Overlap = 3 * 24 * 3600

// firstGym is the lowest contest id of a Gym contest; those are skipped.
const firstGym = 100000

// Client calls the Codeforces API, no faster than one call per Gap.
type Client struct {
	Base  string // "https://codeforces.com/api"
	HTTP  *http.Client
	Gap   time.Duration // between two calls; the API allows one per 2 s
	Retry time.Duration // wait before the one retry after "Call limit exceeded"

	mu   sync.Mutex
	last time.Time
}

// New is a client of the real API.
func New() *Client {
	return &Client{
		Base:  "https://codeforces.com/api",
		HTTP:  &http.Client{Timeout: 60 * time.Second},
		Gap:   2 * time.Second,
		Retry: 5 * time.Second,
	}
}

// apiError is the API's own refusal: {"status":"FAILED","comment":...}.
type apiError struct{ comment string }

func (e apiError) Error() string { return "Codeforces: " + e.comment }

func limited(err error) bool {
	var a apiError
	return errors.As(err, &a) && strings.Contains(a.comment, "Call limit exceeded")
}

// call runs one API method into out, waiting its turn, and retries once
// after Retry when the API says calls come too fast.
func (c *Client) call(ctx context.Context, method string, params url.Values, out any) error {
	err := c.once(ctx, method, params, out)
	if limited(err) {
		if werr := sleep(ctx, c.Retry); werr != nil {
			return werr
		}
		err = c.once(ctx, method, params, out)
	}
	return err
}

func (c *Client) once(ctx context.Context, method string, params url.Values, out any) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if wait := c.Gap - time.Since(c.last); wait > 0 {
		if err := sleep(ctx, wait); err != nil {
			return err
		}
	}
	defer func() { c.last = time.Now() }()

	req, err := http.NewRequestWithContext(ctx, "GET", c.Base+"/"+method+"?"+params.Encode(), nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "algox")
	res, err := c.HTTP.Do(req)
	if err != nil {
		return fmt.Errorf("Codeforces: %w", err)
	}
	defer res.Body.Close()
	body, err := io.ReadAll(io.LimitReader(res.Body, 64<<20))
	if err != nil {
		return fmt.Errorf("Codeforces: %w", err)
	}
	var env struct {
		Status  string          `json:"status"`
		Comment string          `json:"comment"`
		Result  json.RawMessage `json:"result"`
	}
	if err := json.Unmarshal(body, &env); err != nil {
		return fmt.Errorf("Codeforces answered %s, not the API's JSON", res.Status)
	}
	if env.Status != "OK" {
		return apiError{env.Comment}
	}
	return json.Unmarshal(env.Result, out)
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

// Handle answers the handle as Codeforces writes it, or an error when there
// is no such user. Handles are case-insensitive there.
func (c *Client) Handle(ctx context.Context, handle string) (string, error) {
	var users []struct {
		Handle string `json:"handle"`
	}
	if err := c.call(ctx, "user.info", url.Values{"handles": {handle}}, &users); err != nil {
		return "", err
	}
	if len(users) != 1 {
		return "", fmt.Errorf("Codeforces has no user %s", handle)
	}
	return users[0].Handle, nil
}

// Submission is one user.status entry, the fields ALGOX keeps.
type Submission struct {
	ID        int64   `json:"id"`
	ContestID int64   `json:"contestId"`
	Created   int64   `json:"creationTimeSeconds"`
	Problem   Problem `json:"problem"`
	Author    struct {
		ParticipantType string `json:"participantType"`
	} `json:"author"`
	Language string `json:"programmingLanguage"`
	Verdict  string `json:"verdict"`
	TimeMS   int64  `json:"timeConsumedMillis"`
	MemoryB  int64  `json:"memoryConsumedBytes"`
	// Points is this submission's score, on scored (IOI-style) problems
	// only. The problem's own points are its full marks and aren't kept.
	Points *float64 `json:"points"`
}

// Problem is a submission's problem.
type Problem struct {
	ContestID int64    `json:"contestId"`
	Index     string   `json:"index"`
	Name      string   `json:"name"`
	Rating    int      `json:"rating"`
	Tags      []string `json:"tags"`
}

// Problemset is every problem the site lists, by the id a submission names it
// with (contestId and index, "1999C"). It is one call, and the only way to
// learn a problem's name and rating before anyone has submitted it.
func (c *Client) Problemset(ctx context.Context) (map[string]Problem, error) {
	var d struct {
		Problems []Problem `json:"problems"`
	}
	if err := c.call(ctx, "problemset.problems", nil, &d); err != nil {
		return nil, err
	}
	out := make(map[string]Problem, len(d.Problems))
	for _, p := range d.Problems {
		out[fmt.Sprintf("%d%s", p.ContestID, p.Index)] = p
	}
	return out, nil
}

// Since is where a sync stops reading: it has passed Cursor (the newest
// submission id already stored) and gone back to At (Overlap before the
// newest stored submission's time). The zero Since reads everything.
type Since struct {
	Cursor int64
	At     int64
}

// Submissions reads the handle's submissions, newest first, page by page
// until past since.
func (c *Client) Submissions(ctx context.Context, handle string, since Since) ([]Submission, error) {
	var all []Submission
	for from := 1; ; from += PageSize {
		var page []Submission
		params := url.Values{"handle": {handle}, "from": {strconv.Itoa(from)}, "count": {strconv.Itoa(PageSize)}}
		if err := c.call(ctx, "user.status", params, &page); err != nil {
			return nil, err
		}
		for _, s := range page {
			if since.Cursor > 0 && s.ID <= since.Cursor && s.Created < since.At {
				return all, nil
			}
			all = append(all, s)
		}
		if len(page) < PageSize {
			return all, nil
		}
	}
}

// Contest is a contest.list entry.
type Contest struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	Start     int64  `json:"startTimeSeconds"`
	DurationS int64  `json:"durationSeconds"`
}

// Contests reads every contest but Gym's.
func (c *Client) Contests(ctx context.Context) (map[int64]Contest, error) {
	var list []Contest
	if err := c.call(ctx, "contest.list", url.Values{"gym": {"false"}}, &list); err != nil {
		return nil, err
	}
	out := make(map[int64]Contest, len(list))
	for _, x := range list {
		out[x.ID] = x
	}
	return out, nil
}

// Keep says whether ALGOX stores a submission: not one still being judged,
// not one in Gym, not one with no contest.
func Keep(s Submission) bool {
	return s.Verdict != "" && s.Verdict != "TESTING" && s.Problem.ContestID > 0 && s.Problem.ContestID < firstGym
}

// NeedContests says whether a kept submission is in a contest known (the
// remote ids already stored) doesn't have, so contest.list is worth a call.
func NeedContests(subs []Submission, known map[string]bool) bool {
	for _, s := range subs {
		if Keep(s) && !known[strconv.FormatInt(s.Problem.ContestID, 10)] {
			return true
		}
	}
	return false
}

// verdicts maps Codeforces' verdicts to ALGOX's (docs/product/p0.md).
var verdicts = map[string]string{
	"OK":                    "AC",
	"WRONG_ANSWER":          "WA",
	"TIME_LIMIT_EXCEEDED":   "TLE",
	"MEMORY_LIMIT_EXCEEDED": "MLE",
	"RUNTIME_ERROR":         "RE",
	"COMPILATION_ERROR":     "CE",
	// A partial score isn't a verdict of its own in ALGOX: it is a WA with
	// a score above 0 (docs/product/p0.md, 归一结果).
	"PARTIAL": "WA",
}

// Verdict is the ALGOX verdict of a Codeforces one; others are OTHER.
func Verdict(v string) string {
	if a, ok := verdicts[v]; ok {
		return a
	}
	return "OTHER"
}

// Level is the unified level 1–8 of a rating, 0 for an unrated problem
// (docs/product/p0.md, 统一难度档位).
//
// The bands are fitted, not guessed: they are where Luogu's own label for
// the 10701 problems it mirrors from Codeforces changes, as migration 005
// applies to the rows already stored. Ratings come in steps of 100, so each
// band edge sits between two of them. Read the table in p0.md before moving
// a number here — it is the same one. tools/levelcal/ is the script that
// produced them; run it rather than editing a bound by hand.
func Level(rating int) int {
	if rating <= 0 {
		return 0
	}
	for i, top := range []int{900, 1200, 1700, 2100, 2400, 2600, 3100} {
		if rating < top {
			return i + 1
		}
	}
	return 8
}

// inContest is whether a submission was made during its contest; nil when
// the participant type says nothing either way.
func inContest(t string) *bool {
	var v bool
	switch t {
	case "CONTESTANT", "OUT_OF_COMPETITION":
		v = true
	case "PRACTICE", "VIRTUAL":
		v = false
	default:
		return nil
	}
	return &v
}

// Batch turns the kept submissions into a store batch. contests gives the
// names of contests not stored yet; a missing one keeps its id as its name.
// The cursor is the newest kept submission's id.
func Batch(subs []Submission, contests map[int64]Contest) store.Batch {
	var b store.Batch
	seen := map[string]bool{}
	var newest int64
	for _, s := range subs {
		if !Keep(s) {
			continue
		}
		p := s.Problem
		pid := strconv.FormatInt(p.ContestID, 10) + p.Index
		if !seen[pid] {
			seen[pid] = true
			in := store.ProblemIn{
				PID: pid, Title: p.Name, Tags: p.Tags, DiffLevel: Level(p.Rating),
				URL: fmt.Sprintf("https://codeforces.com/problemset/problem/%d/%s", p.ContestID, p.Index),
			}
			if p.Rating > 0 {
				in.DiffRaw = strconv.Itoa(p.Rating)
			}
			c := &store.ContestIn{RemoteID: strconv.FormatInt(p.ContestID, 10)}
			if x, ok := contests[p.ContestID]; ok {
				c.Title = x.Name
				if x.Start > 0 {
					c.StartAt = &x.Start
				}
				if x.DurationS > 0 {
					c.DurationS = &x.DurationS
				}
			}
			in.Contest = c
			b.Problems = append(b.Problems, in)
		}
		id := strconv.FormatInt(s.ID, 10)
		ms, kb := s.TimeMS, s.MemoryB/1024
		b.Submissions = append(b.Submissions, store.SubmissionIn{
			PID: pid, RemoteID: &id, SubmittedAt: s.Created, Verdict: Verdict(s.Verdict), VerdictRaw: s.Verdict,
			Score: s.Points, Language: s.Language, TimeMS: &ms, MemoryKB: &kb, InContest: inContest(s.Author.ParticipantType), Source: "api",
		})
		if s.ID > newest {
			newest = s.ID
		}
	}
	if newest > 0 {
		c := strconv.FormatInt(newest, 10)
		b.Cursor = &c
	}
	return b
}

// Sync reads the account's new submissions and writes them as one import:
// begun at once, then finished, or failed with the reason. It answers the
// import's id as soon as the import is recorded, through started, so a
// caller can show it running.
func Sync(ctx context.Context, c *Client, s *store.Store, accountID int64, now func() int64, started func(run int64)) (*store.ImportResult, error) {
	a, err := s.AccountByID(accountID)
	if err != nil {
		return nil, err
	}
	if a.Platform.ID != PlatformID {
		return nil, fmt.Errorf("account %d is on %s, not Codeforces", accountID, a.Platform.ID)
	}
	run, err := s.BeginImport("sync", PlatformID, &accountID, now())
	if err != nil {
		return nil, err
	}
	if started != nil {
		started(run)
	}
	b, err := fetch(ctx, c, s, a)
	if err != nil {
		if ferr := s.FailImport(run, err.Error(), now()); ferr != nil {
			return nil, errors.Join(err, ferr)
		}
		return nil, err
	}
	return s.FinishImport(run, b, now())
}

// fetch reads what a sync of account a brings.
func fetch(ctx context.Context, c *Client, s *store.Store, a *store.Account) (store.Batch, error) {
	var since Since
	if a.Cursor != "" {
		cur, err := strconv.ParseInt(a.Cursor, 10, 64)
		if err != nil {
			return store.Batch{}, fmt.Errorf("account %s: bad cursor %q", a.Handle, a.Cursor)
		}
		last, err := s.LastSubmittedAt(a.ID)
		if err != nil {
			return store.Batch{}, err
		}
		since = Since{Cursor: cur, At: last - Overlap}
	}
	subs, err := c.Submissions(ctx, a.Handle, since)
	if err != nil {
		return store.Batch{}, err
	}
	known, err := s.KnownContests(PlatformID)
	if err != nil {
		return store.Batch{}, err
	}
	var contests map[int64]Contest
	if NeedContests(subs, known) {
		if contests, err = c.Contests(ctx); err != nil {
			return store.Batch{}, err
		}
	}
	return Batch(subs, contests), nil
}
