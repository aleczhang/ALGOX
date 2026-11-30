// Package luogu syncs a Luogu account. Luogu has no public API: this reads
// the JSON its own pages fetch (x-lentille-request: content-only with
// x-requested-with: XMLHttpRequest), which needs the user's session cookie.
// Only problems the account submitted to come in.
package luogu

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"algox/internal/appdir"
	"algox/internal/store"
)

// PlatformID is Luogu's id in algox.db.
const PlatformID = "luogu"

// PageSize is how many records one page of the record list holds.
const PageSize = 20

// CookieFile holds the session cookie, 0600, beside settings.json and never
// in it (an import writes the database, the cookie is a key).
const CookieFile = "luogu-cookie.json"

// Cookie is what a sync needs of the session: Luogu's _uid and
// __client_id. C3VK and the rest aren't needed.
type Cookie struct {
	UID      string `json:"uid"`
	ClientID string `json:"client_id"`
}

// ParseCookie reads the two values out of a cookie string as a browser
// shows it ("_uid=1; __client_id=abc; ...").
func ParseCookie(s string) (Cookie, error) {
	var c Cookie
	for _, part := range strings.Split(s, ";") {
		name, value, ok := strings.Cut(strings.TrimSpace(part), "=")
		if !ok {
			continue
		}
		switch strings.TrimSpace(name) {
		case "_uid":
			c.UID = strings.TrimSpace(value)
		case "__client_id":
			c.ClientID = strings.TrimSpace(value)
		}
	}
	if c.UID == "" || c.ClientID == "" {
		return Cookie{}, errors.New("the cookie needs _uid and __client_id")
	}
	if _, err := strconv.ParseInt(c.UID, 10, 64); err != nil {
		return Cookie{}, fmt.Errorf("_uid %q is not a user id", c.UID)
	}
	return c, nil
}

// String is the cookie header's value.
func (c Cookie) String() string {
	return "_uid=" + c.UID + "; __client_id=" + c.ClientID
}

// LoadCookie answers the saved cookie, or ErrNoCookie.
func LoadCookie() (Cookie, error) {
	path, err := appdir.File(CookieFile)
	if err != nil {
		return Cookie{}, err
	}
	body, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return Cookie{}, ErrNoCookie
	}
	if err != nil {
		return Cookie{}, err
	}
	var c Cookie
	if err := json.Unmarshal(body, &c); err != nil {
		return Cookie{}, fmt.Errorf("%s: %w", CookieFile, err)
	}
	return c, nil
}

// SaveCookie writes the cookie, 0600.
func SaveCookie(c Cookie) error {
	path, err := appdir.File(CookieFile)
	if err != nil {
		return err
	}
	body, err := json.Marshal(c)
	if err != nil {
		return err
	}
	return appdir.WriteFile(path, body, 0o600)
}

// ClearCookie removes the cookie; no cookie is not an error.
func ClearCookie() error {
	path, err := appdir.File(CookieFile)
	if err != nil {
		return err
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// ErrNoCookie says no Luogu session is saved.
var ErrNoCookie = errors.New("no Luogu cookie; paste one on the Import page")

// Client calls Luogu, no faster than one call per Gap, with a cookie.
type Client struct {
	Base  string // "https://www.luogu.com.cn"
	HTTP  *http.Client
	Gap   time.Duration
	Retry time.Duration
	// Cookie answers the session cookie for each sync.
	Cookie func() (Cookie, error)

	mu   sync.Mutex
	last time.Time
}

// New is a client of the real site, reading the cookie from disk.
func New() *Client {
	return &Client{
		Base:   "https://www.luogu.com.cn",
		HTTP:   &http.Client{Timeout: 60 * time.Second},
		Gap:    time.Second,
		Retry:  5 * time.Second,
		Cookie: LoadCookie,
	}
}

// WithCookie answers a client like this one that signs in with ck instead of
// the saved cookie; a pasted cookie is checked with it before saving.
func (c *Client) WithCookie(ck Cookie) *Client {
	return &Client{
		Base:   c.Base,
		HTTP:   c.HTTP,
		Gap:    c.Gap,
		Retry:  c.Retry,
		Cookie: func() (Cookie, error) { return ck, nil },
	}
}

// get does one signed GET, waiting its turn; it retries once after Retry
// when Luogu says to slow down or answers with a redirect loop.
func (c *Client) get(ctx context.Context, path string, out any) error {
	err := c.once(ctx, path, out)
	var b busyError
	if errors.As(err, &b) {
		if werr := sleep(ctx, c.Retry); werr != nil {
			return werr
		}
		err = c.once(ctx, path, out)
	}
	return err
}

// busyError is Luogu asking for a slower pace, or a redirect it answers to
// requests that don't look like its own pages.
type busyError struct{ why string }

func (e busyError) Error() string { return "Luogu: " + e.why }

// needsLogin is the answer to a request without a valid session.
var errNeedsLogin = errors.New("Luogu cookie is not signed in; paste a new one on the Import page")

func (c *Client) once(ctx context.Context, path string, out any) error {
	ck, err := c.Cookie()
	if err != nil {
		return err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if wait := c.Gap - time.Since(c.last); wait > 0 {
		if err := sleep(ctx, wait); err != nil {
			return err
		}
	}
	defer func() { c.last = time.Now() }()

	req, err := http.NewRequestWithContext(ctx, "GET", c.Base+path, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Cookie", ck.String())
	req.Header.Set("x-lentille-request", "content-only")
	req.Header.Set("x-requested-with", "XMLHttpRequest")
	req.Header.Set("Accept", "application/json, text/plain, */*")
	req.Header.Set("Accept-Language", "zh-CN,zh;q=0.9,en;q=0.8")
	req.Header.Set("Referer", c.Base+"/problem/list")
	res, err := c.HTTP.Do(req)
	if err != nil {
		return fmt.Errorf("Luogu: %w", err)
	}
	defer res.Body.Close()
	switch res.StatusCode {
	case http.StatusOK:
	case http.StatusUnauthorized:
		return errNeedsLogin
	case http.StatusFound, http.StatusMovedPermanently, http.StatusTemporaryRedirect:
		// Without the headers above Luogu redirects instead of answering.
		return busyError{res.Status}
	default:
		return fmt.Errorf("Luogu answered %s", res.Status)
	}
	body, err := io.ReadAll(io.LimitReader(res.Body, 64<<20))
	if err != nil {
		return err
	}
	// Pages answer {"status":200,"data":{...}}; the _lfe resources answer
	// their JSON bare.
	var env map[string]json.RawMessage
	if err := json.Unmarshal(body, &env); err != nil {
		return fmt.Errorf("Luogu answered something that isn't its JSON: %w", err)
	}
	data, wrapped := env["data"]
	if !wrapped {
		return json.Unmarshal(body, out)
	}
	var code int
	if err := json.Unmarshal(env["status"], &code); err == nil && code != http.StatusOK {
		return fmt.Errorf("Luogu answered status %d: %s", code, strings.Trim(string(env["errorMessage"]), `"`))
	}
	// A page the account may not see answers 200 with an error in the data.
	var failure struct {
		ErrorCode int `json:"errorCode"`
	}
	if json.Unmarshal(data, &failure) == nil && failure.ErrorCode != 0 {
		return fmt.Errorf("Luogu answered %d for %s", failure.ErrorCode, path)
	}
	return json.Unmarshal(data, out)
}

const userAgent = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/158.0.0.0 Safari/537.36"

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

// User is the account as Luogu describes it, from the practice page.
type User struct {
	UID    int64  `json:"uid"`
	Name   string `json:"name"`
	Passed int    `json:"passedProblemCount"`
}

// User checks the uid exists and signed in, and answers its name.
func (c *Client) User(ctx context.Context, uid string) (User, error) {
	var d struct {
		User User `json:"user"`
	}
	if err := c.get(ctx, "/user/"+url.PathEscape(uid)+"/practice", &d); err != nil {
		return User{}, err
	}
	return d.User, nil
}

// Record is one row of the account's record list.
type Record struct {
	ID         int64    `json:"id"`
	Status     int      `json:"status"`
	Score      *int64   `json:"score"`
	TimeMS     int64    `json:"time"`
	MemoryKB   int64    `json:"memory"`
	SubmitTime int64    `json:"submitTime"`
	Language   int      `json:"language"`
	Contest    *Contest `json:"contest"`
	Problem    struct {
		PID        string `json:"pid"`
		Name       string `json:"name"`
		Difficulty int    `json:"difficulty"`
	} `json:"problem"`
}

// Contest is the contest a record belongs to, when it has one.
type Contest struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	StartTime int64  `json:"startTime"`
	EndTime   int64  `json:"endTime"`
}

// Records reads the account's records, oldest pages last; it stops at the
// first page whose records are all at or before since (0 reads them all).
func (c *Client) Records(ctx context.Context, uid string, since int64) ([]Record, error) {
	var all []Record
	for page := 1; ; page++ {
		var d struct {
			Records struct {
				PerPage int      `json:"perPage"`
				Count   int      `json:"count"`
				Result  []Record `json:"result"`
			} `json:"records"`
		}
		if err := c.get(ctx, fmt.Sprintf("/record/list?user=%s&page=%d", url.QueryEscape(uid), page), &d); err != nil {
			return nil, err
		}
		r := d.Records
		all = append(all, r.Result...)
		// The page's own perPage, not the constant: a site that packs more or
		// fewer records a page must not make this stop early (a short page) or
		// walk past the end.
		if r.PerPage <= 0 || len(r.Result) < r.PerPage || len(all) >= r.Count {
			return all, nil
		}
		// Later pages are older; once a whole page is old enough, stop.
		if since > 0 && len(r.Result) > 0 {
			old := true
			for _, x := range r.Result {
				if x.SubmitTime >= since {
					old = false
					break
				}
			}
			if old {
				return all, nil
			}
		}
	}
}

// Problem is a problem page's JSON: its tags, as ids.
type Problem struct {
	PID        string `json:"pid"`
	Name       string `json:"name"`
	Difficulty int    `json:"difficulty"`
	Tags       []int  `json:"tags"`
}

// Problem reads one problem's tags and difficulty.
func (c *Client) Problem(ctx context.Context, pid string) (Problem, error) {
	var d struct {
		Problem Problem `json:"problem"`
	}
	if err := c.get(ctx, "/problem/"+url.PathEscape(pid), &d); err != nil {
		return Problem{}, err
	}
	return d.Problem, nil
}

// Enums are Luogu's own names for its numbers, from /_lfe/config.
type Enums struct {
	RecordStatus map[string]struct {
		Name string `json:"name"`
	} `json:"RecordStatus"`
	CodeLanguage map[string]struct {
		Name string `json:"name"`
	} `json:"CodeLanguage"`
	// ProblemDifficulty is a list, not a map.
	ProblemDifficulty []struct {
		ID   int    `json:"id"`
		Name string `json:"name"`
	} `json:"ProblemDifficulty"`
}

// Config reads the enums.
func (c *Client) Config(ctx context.Context) (*Enums, error) {
	var e Enums
	if err := c.get(ctx, "/_lfe/config", &e); err != nil {
		return nil, err
	}
	return &e, nil
}

// Tags reads every tag's name by id.
func (c *Client) Tags(ctx context.Context) (map[int]string, error) {
	var d struct {
		Tags []struct {
			ID   int    `json:"id"`
			Name string `json:"name"`
		} `json:"tags"`
	}
	if err := c.get(ctx, "/_lfe/tags", &d); err != nil {
		return nil, err
	}
	out := make(map[int]string, len(d.Tags))
	for _, t := range d.Tags {
		out[t.ID] = t.Name
	}
	return out, nil
}

// The record statuses that matter (from /_lfe/config): 12 accepted, 2
// compile error, 11 unknown error, 14 unaccepted, 0 and 1 not judged yet.
const (
	statusWaiting    = 0
	statusJudging    = 1
	statusCompile    = 2
	statusAccepted   = 12
	statusUnaccepted = 14
)

// verdict maps a record status to ALGOX's. Luogu's "Unaccepted" doesn't say
// which failure it was, so it is a plain WA (docs/product/p1.md).
func verdict(status int) string {
	switch status {
	case statusAccepted:
		return "AC"
	case statusCompile:
		return "CE"
	default:
		return "WA"
	}
}

// judged says whether a record is finished being judged.
func judged(status int) bool {
	return status != statusWaiting && status != statusJudging
}

// Level is the unified level of a Luogu difficulty: the two scales are the
// same eight levels, and 0 (暂无评定) stays unknown (docs/product/p0.md).
func Level(difficulty int) int {
	if difficulty < 0 || difficulty > 8 {
		return 0
	}
	return difficulty
}

// Batch turns judged records into a store batch. problems gives tags per
// pid (fetched by the caller for new ones); the cursor is the newest
// record's id.
func Batch(recs []Record, problems map[string]Problem, tags map[int]string, languages *Enums) store.Batch {
	var b store.Batch
	seen := map[string]bool{}
	var newest int64
	for _, r := range recs {
		if !judged(r.Status) {
			continue
		}
		pid := r.Problem.PID
		if pid == "" {
			continue
		}
		if !seen[pid] {
			seen[pid] = true
			in := store.ProblemIn{PID: pid, Title: r.Problem.Name, DiffLevel: Level(r.Problem.Difficulty),
				URL: "https://www.luogu.com.cn/problem/" + pid}
			if in.Title == "" {
				in.Title = pid
			}
			switch r.Problem.Difficulty {
			case 0, 8: // 暂无评定, and the site's own extra value
				in.DiffLevel = 0
			}
			if p, ok := problems[pid]; ok {
				if p.Name != "" {
					in.Title = p.Name
				}
				in.DiffLevel = Level(p.Difficulty)
				for _, id := range p.Tags {
					if name := tags[id]; name != "" {
						in.Tags = append(in.Tags, name)
					}
				}
			}
			if r.Contest != nil {
				c := &store.ContestIn{RemoteID: strconv.FormatInt(r.Contest.ID, 10), Title: r.Contest.Name, StartAt: &r.Contest.StartTime}
				if d := r.Contest.EndTime - r.Contest.StartTime; d > 0 {
					c.DurationS = &d
				}
				in.Contest = c
			}
			b.Problems = append(b.Problems, in)
		}
		id := strconv.FormatInt(r.ID, 10)
		ms, kb := r.TimeMS, r.MemoryKB
		inContest := r.Contest != nil
		in := store.SubmissionIn{
			PID: pid, RemoteID: &id, SubmittedAt: r.SubmitTime, Verdict: verdict(r.Status),
			VerdictRaw: statusName(r.Status, languages), Score: scoreFloat(r.Score), TimeMS: &ms, MemoryKB: &kb,
			InContest: &inContest, Source: "api",
		}
		if languages != nil {
			if l, ok := languages.CodeLanguage[strconv.Itoa(r.Language)]; ok {
				in.Language = l.Name
			}
		}
		b.Submissions = append(b.Submissions, in)
		if r.ID > newest {
			newest = r.ID
		}
	}
	if newest > 0 {
		c := strconv.FormatInt(newest, 10)
		b.Cursor = &c
	}
	return b
}

// statusName is Luogu's own word for a status, "Unaccepted" and the like.
func statusName(status int, e *Enums) string {
	if e != nil {
		if s, ok := e.RecordStatus[strconv.Itoa(status)]; ok {
			return s.Name
		}
	}
	return strconv.Itoa(status)
}

// scoreFloat keeps a score's points; nil stays nil.
func scoreFloat(score *int64) *float64 {
	if score == nil {
		return nil
	}
	f := float64(*score)
	return &f
}

// Sync reads the account's new records and writes them as one import,
// reporting the run's id through started as soon as it is recorded.
func Sync(ctx context.Context, c *Client, s *store.Store, accountID int64, now func() int64, started func(run int64)) (*store.ImportResult, error) {
	a, err := s.AccountByID(accountID)
	if err != nil {
		return nil, err
	}
	if a.Platform.ID != PlatformID {
		return nil, fmt.Errorf("account %d is on %s, not Luogu", accountID, a.Platform.ID)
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
	var since int64
	if a.Cursor != "" {
		last, err := s.LastSubmittedAt(a.ID)
		if err != nil {
			return store.Batch{}, err
		}
		// Readings changed after the fact aren't expected here; read from
		// the newest stored record on.
		since = last
	}
	recs, err := c.Records(ctx, a.Handle, since)
	if err != nil {
		return store.Batch{}, err
	}
	e, err := c.Config(ctx)
	if err != nil {
		return store.Batch{}, err
	}
	known, err := s.KnownProblems(PlatformID)
	if err != nil {
		return store.Batch{}, err
	}
	newPIDs := map[string]bool{}
	for _, r := range recs {
		if judged(r.Status) && r.Problem.PID != "" && !known[r.Problem.PID] {
			newPIDs[r.Problem.PID] = true
		}
	}
	problems := map[string]Problem{}
	var tags map[int]string
	if len(newPIDs) > 0 {
		if tags, err = c.Tags(ctx); err != nil {
			return store.Batch{}, err
		}
		for pid := range newPIDs {
			// A problem's tags are a bonus: a team's problem answers 403 to
			// an account that can't see it, and the record still has its
			// name and difficulty.
			if p, err := c.Problem(ctx, pid); err == nil {
				problems[pid] = p
			}
		}
	}
	return Batch(recs, problems, tags, e), nil
}
