package store

import (
	"database/sql"
	"errors"
	"sort"
	"strings"
)

// The JSON names follow assets/store.js, so the pages read the same shapes
// from /api/* as from the mock.

// Platform is a row of platform.
type Platform struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Builtin bool   `json:"builtin"`
	Engine  string `json:"engine"`
	BaseURL string `json:"base_url"`
}

// Contest is a row of contest.
type Contest struct {
	ID        int64  `json:"id"`
	RemoteID  string `json:"remote_id"`
	Title     string `json:"title"`
	StartAt   *int64 `json:"start_at"`
	DurationS *int64 `json:"duration_s"`
}

// Row is a problem as the problem list shows it.
type Row struct {
	ID        int64    `json:"id"`
	Platform  Platform `json:"platform"`
	PID       string   `json:"pid"`
	Title     string   `json:"title"`
	URL       string   `json:"url"`
	DiffRaw   string   `json:"diff_raw"`
	DiffLevel int      `json:"diff_level"`
	Tags      []string `json:"tags"`
	Status    string   `json:"status"`
	Causes    []string `json:"causes"`
	Pending   bool     `json:"pending"`
	Skip      bool     `json:"skip"` // taken out of the review work by hand
	// FailedBeforeAC is how many submissions were rejected before the first AC:
	// three or more make a pass one the student struggled through.
	FailedBeforeAC int  `json:"failed_before_ac"`
	Reviewed       bool `json:"reviewed"`
	Attempts       int  `json:"attempts"`
	// LastAt is nil for a problem with no submission yet.
	LastAt *int64 `json:"last_at"`
}

// Submission is a row of submission.
type Submission struct {
	ID          int64    `json:"id"`
	RemoteID    *string  `json:"remote_id"`
	AccountID   *int64   `json:"account_id"`
	SubmittedAt int64    `json:"submitted_at"`
	Verdict     string   `json:"verdict"`
	VerdictRaw  string   `json:"verdict_raw"`
	Score       *float64 `json:"score"`
	Language    string   `json:"language"`
	TimeMS      *int64   `json:"time_ms"`
	MemoryKB    *int64   `json:"memory_kb"`
	InContest   *bool    `json:"in_contest"`
	Code        string   `json:"code"`
	Source      string   `json:"source"`
}

// Review is a problem's review; Status nil leaves it to the submissions.
type Review struct {
	Status        *string  `json:"status"`
	UsedEditorial bool     `json:"used_editorial"`
	Minutes       *int64   `json:"minutes"`
	Notes         string   `json:"notes"`
	Code          string   `json:"code"`
	UpdatedAt     *int64   `json:"updated_at"`
	Causes        []string `json:"causes"`
}

// Detail is one problem with all it has.
type Detail struct {
	Row
	Contest     *Contest     `json:"contest"`
	Submissions []Submission `json:"submissions"`
	Review      Review       `json:"review"`
}

// Filter narrows Problems. Empty fields don't filter.
type Filter struct {
	Q        string `json:"q"`        // text in the pid, title or a tag
	Platform string `json:"platform"` // platform id
	// Status keeps one status, or one of the two derived states the list's
	// column also shows: "pending" (待复盘) and "skipped" (已跳过).
	Status string `json:"status"`
	Levels []int  `json:"levels"` // any of these diff_levels (0 is unknown)
	// MinAttempts keeps the problems with at least this many submissions: the
	// list's own count, so a problem passed on the fifth try can be found.
	MinAttempts int `json:"min_attempts"`
}

// FilterPending and FilterSkipped are the list's two derived states, usable
// wherever a status is (docs/product/pages.md, 题目).
const (
	FilterPending = "pending"
	FilterSkipped = "skipped"
)

// ErrNotFound is returned for an id that isn't there.
var ErrNotFound = errors.New("not found")

// Platforms answers every platform, built-in ones first.
func (s *Store) Platforms() ([]Platform, error) {
	rows, err := s.db.Query(`SELECT id, name, builtin, COALESCE(engine, ''), COALESCE(base_url, '')
		FROM platform ORDER BY builtin DESC, rowid`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	ps := []Platform{}
	for rows.Next() {
		var p Platform
		if err := rows.Scan(&p.ID, &p.Name, &p.Builtin, &p.Engine, &p.BaseURL); err != nil {
			return nil, err
		}
		ps = append(ps, p)
	}
	return ps, rows.Err()
}

// facts are what statusOf needs to know of a problem.
type facts struct {
	hasAC, hasScore bool
	// failedBeforeAC counts the submissions rejected before the first AC: what
	// says a pass was struggled through, not merely reached.
	failedBeforeAC int
	diffLevel      int
	stored         *string // review.status
	usedEditorial  bool
	causes         int
	plannedAt      *int64 // set while the problem is planned and unattempted
	skip           bool   // taken out of the review work by hand
}

// StruggleAttempts is how many rejected submissions before the first AC make a
// pass a struggle rather than a solve (docs/product/p0.md, 待复盘).
const StruggleAttempts = 3

// struggled says the problem was passed only after real trouble: three or more
// rejections before the first AC, or the editorial was read. It is what makes an
// accepted problem worth explaining — a first-try accept is not.
func struggled(f facts) bool {
	return f.failedBeforeAC >= StruggleAttempts || f.usedEditorial
}

// statusOf is a problem's review status and whether it waits for a review
// (docs/product/p0.md, 复盘状态): the student's own status, else the one its
// submissions give. It waits when nothing explains it yet — it isn't accepted,
// or it was accepted only after a struggle — and has no cause. The review floor
// is the store's, not the problem's: waitsForReview applies it.
// Planned is the status of a problem in the plan with no submission yet. It is
// derived, never stored: the first submission clears planned_at and the problem
// is then whatever its submissions and review say.
const Planned = "planned"

func statusOf(f facts) (status string, waits bool) {
	status, _ = statusOfLevels(f)
	// A problem the student took out of the review work by hand waits for
	// nothing: it keeps its status, and the list, the Overview's count and the
	// floor's decision all read this.
	if f.plannedAt != nil || f.skip || f.causes > 0 {
		return status, false
	}
	return status, status != "ac" || struggled(f)
}

// inReviewFloor says the student asked not to be asked about problems this easy
// (设置 › 跳过复习): at or below the floor, unless a cause or the editorial says
// the problem is worth it after all. Level 0 is 暂无评定, not easy, and is never
// skipped.
func inReviewFloor(f facts, floor int) bool {
	return floor > 0 && f.diffLevel >= 1 && f.diffLevel <= floor && f.causes == 0 && !f.usedEditorial
}

// waitsForReview is 待复盘 for a store whose floor is floor.
func waitsForReview(f facts, floor int) bool {
	_, waits := statusOf(f)
	return waits && !inReviewFloor(f, floor)
}

func statusOfLevels(f facts) (status string, pending bool) {
	switch {
	case f.plannedAt != nil && !f.hasAC && !f.hasScore:
		return Planned, false
	case f.plannedAt != nil && f.stored == nil:
		// Attempted while the mark is still there (an older row, or a sync that
		// has not cleared it yet): the submissions decide.
		return submittedStatus(f), false
	case f.stored != nil:
		status = *f.stored
	case f.hasAC && f.usedEditorial:
		status = "ac_editorial"
	case f.hasAC:
		status = "ac"
	case f.hasScore:
		status = "partial"
	default:
		status = "failed"
	}
	return status, false
}

// submittedStatus is the status the review and the submissions decide, with
// the plan's say removed.
func submittedStatus(f facts) string {
	f.plannedAt = nil
	status, _ := statusOf(f)
	return status
}

// rowsSQL selects Row's columns and statusOf's facts for each problem;
// callers add WHERE clauses on p (problem) and pl (platform).
const rowsSQL = `
SELECT p.id, pl.id, pl.name, pl.builtin, COALESCE(pl.engine, ''), COALESCE(pl.base_url, ''),
       p.pid, p.title, COALESCE(p.url, ''), COALESCE(p.diff_raw, ''), p.diff_level,
       (SELECT count(*) FROM submission s WHERE s.problem_id = p.id),
       (SELECT max(submitted_at) FROM submission s WHERE s.problem_id = p.id),
       EXISTS (SELECT 1 FROM submission s WHERE s.problem_id = p.id AND s.verdict = 'AC'),
       EXISTS (SELECT 1 FROM submission s WHERE s.problem_id = p.id AND s.score > 0),
       -- how many were rejected before the first AC: a pass after three of them
       -- is one the student struggled through (statusOf)
       (SELECT count(*) FROM submission s WHERE s.problem_id = p.id AND s.verdict <> 'AC'
          AND s.submitted_at < COALESCE((SELECT min(s2.submitted_at) FROM submission s2
                                         WHERE s2.problem_id = p.id AND s2.verdict = 'AC'),
                                        9223372036854775807)),
       r.problem_id IS NOT NULL, r.status, COALESCE(r.used_editorial, 0), p.planned_at,
       COALESCE(p.skip_review, 0),
       COALESCE((SELECT group_concat(t.name, char(31)) FROM problem_tag pt JOIN tag t ON t.id = pt.tag_id
                 WHERE pt.problem_id = p.id), ''),
       COALESCE((SELECT group_concat(cause, char(31)) FROM review_cause c WHERE c.problem_id = p.id), '')
FROM problem p
JOIN platform pl ON pl.id = p.platform_id
LEFT JOIN review r ON r.problem_id = p.id
`

// queryRows runs rowsSQL with where and fills in each row's status.
func (s *Store) queryRows(where string, args ...any) ([]Row, error) {
	rows, err := s.db.Query(rowsSQL+where, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Row{}
	for rows.Next() {
		var r Row
		var f facts
		var tags, causes string
		if err := rows.Scan(&r.ID, &r.Platform.ID, &r.Platform.Name, &r.Platform.Builtin, &r.Platform.Engine,
			&r.Platform.BaseURL, &r.PID, &r.Title, &r.URL, &r.DiffRaw, &r.DiffLevel,
			&r.Attempts, &r.LastAt, &f.hasAC, &f.hasScore, &f.failedBeforeAC, &r.Reviewed,
			&f.stored, &f.usedEditorial, &f.plannedAt, &f.skip, &tags, &causes); err != nil {
			return nil, err
		}
		r.Tags = split(tags)
		r.Causes = split(causes)
		sort.Strings(r.Tags)
		sort.Strings(r.Causes)
		f.causes = len(r.Causes)
		f.diffLevel = r.DiffLevel
		r.Status, r.Pending = statusOf(f)
		r.Pending = r.Pending && !inReviewFloor(f, s.reviewFloor())
		r.Skip = f.skip
		r.FailedBeforeAC = f.failedBeforeAC
		out = append(out, r)
	}
	return out, rows.Err()
}

// split undoes group_concat with the unit separator.
func split(s string) []string {
	if s == "" {
		return []string{}
	}
	return strings.Split(s, "\x1f")
}

// likeEscape makes q match itself inside a LIKE pattern with ESCAPE '\'.
func likeEscape(q string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(q)
}

// Problems answers the problem list, newest submission first; problems
// with no submission come last.
func (s *Store) Problems(f Filter) ([]Row, error) {
	var conds []string
	var args []any
	if f.Platform != "" {
		conds = append(conds, "p.platform_id = ?")
		args = append(args, f.Platform)
	}
	// The level is a column, so its filter runs with the query. A set of them
	// is what the page's difficulty chips send, and an empty set is every level.
	if len(f.Levels) > 0 {
		ph := make([]string, len(f.Levels))
		for i, l := range f.Levels {
			ph[i] = "?"
			args = append(args, l)
		}
		conds = append(conds, "p.diff_level IN ("+strings.Join(ph, ", ")+")")
	}
	if f.MinAttempts > 0 {
		// The count is a column of its own in the list, so it filters here.
		conds = append(conds, `(SELECT count(*) FROM submission s WHERE s.problem_id = p.id) >= ?`)
		args = append(args, f.MinAttempts)
	}
	if q := strings.TrimSpace(f.Q); q != "" {
		// SQLite's lower() and LIKE fold ASCII only; Chinese has no case.
		pat := "%" + likeEscape(strings.ToLower(q)) + "%"
		conds = append(conds, `(lower(p.pid) LIKE ? ESCAPE '\' OR lower(p.title) LIKE ? ESCAPE '\'
			OR EXISTS (SELECT 1 FROM problem_tag pt JOIN tag t ON t.id = pt.tag_id
			           WHERE pt.problem_id = p.id AND lower(t.name) LIKE ? ESCAPE '\'))`)
		args = append(args, pat, pat, pat)
	}
	where := ""
	if len(conds) > 0 {
		where = "WHERE " + strings.Join(conds, " AND ")
	}
	all, err := s.queryRows(where, args...)
	if err != nil {
		return nil, err
	}
	// The status is worked out in Go, so its filters run here. Two of the
	// values are not statuses but the states the list's column prints beside
	// them, so one control can ask for any of them.
	out := all[:0]
	for _, r := range all {
		if f.Status == "" || f.Status == r.Status ||
			(f.Status == FilterPending && r.Pending) || (f.Status == FilterSkipped && r.Skip) {
			out = append(out, r)
		}
	}
	sortByLast(out)
	return out, nil
}

// sortByLast orders rows newest submission first, rows without one last.
func sortByLast(rs []Row) {
	sort.SliceStable(rs, func(i, j int) bool {
		a, b := rs[i].LastAt, rs[j].LastAt
		if a == nil || b == nil {
			return a != nil && b == nil
		}
		if *a != *b {
			return *a > *b
		}
		return rs[i].ID > rs[j].ID
	})
}

// Problem answers one problem with its contest, submissions (newest first)
// and review, an empty one when there is none yet.
func (s *Store) Problem(id int64) (*Detail, error) {
	rs, err := s.queryRows("WHERE p.id = ?", id)
	if err != nil {
		return nil, err
	}
	if len(rs) == 0 {
		return nil, ErrNotFound
	}
	d := &Detail{Row: rs[0], Submissions: []Submission{}}

	var c Contest
	err = s.db.QueryRow(`SELECT c.id, c.remote_id, c.title, c.start_at, c.duration_s
		FROM problem p JOIN contest c ON c.id = p.contest_id WHERE p.id = ?`, id).
		Scan(&c.ID, &c.RemoteID, &c.Title, &c.StartAt, &c.DurationS)
	switch {
	case err == nil:
		d.Contest = &c
	case !errors.Is(err, sql.ErrNoRows):
		return nil, err
	}

	rows, err := s.db.Query(`SELECT id, remote_id, account_id, submitted_at, verdict, COALESCE(verdict_raw, ''),
		score, COALESCE(language, ''), time_ms, memory_kb, in_contest, COALESCE(code, ''), source
		FROM submission WHERE problem_id = ? ORDER BY submitted_at DESC, id DESC`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var sub Submission
		if err := rows.Scan(&sub.ID, &sub.RemoteID, &sub.AccountID, &sub.SubmittedAt, &sub.Verdict, &sub.VerdictRaw,
			&sub.Score, &sub.Language, &sub.TimeMS, &sub.MemoryKB, &sub.InContest, &sub.Code, &sub.Source); err != nil {
			return nil, err
		}
		d.Submissions = append(d.Submissions, sub)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	d.Review.Causes = d.Causes
	err = s.db.QueryRow(`SELECT status, used_editorial, minutes, COALESCE(notes, ''), COALESCE(code, ''), updated_at
		FROM review WHERE problem_id = ?`, id).
		Scan(&d.Review.Status, &d.Review.UsedEditorial, &d.Review.Minutes, &d.Review.Notes, &d.Review.Code, &d.Review.UpdatedAt)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	return d, nil
}

// ImportRun is a row of import_run.
type ImportRun struct {
	ID         int64    `json:"id"`
	AccountID  *int64   `json:"account_id"`
	Platform   Platform `json:"platform"`
	Handle     *string  `json:"handle"` // the account's, when there is one
	Kind       string   `json:"kind"`
	StartedAt  int64    `json:"started_at"`
	FinishedAt *int64   `json:"finished_at"`
	Result     string   `json:"result"`
	Fetched    int      `json:"fetched"`
	Added      int      `json:"added"`
	Error      string   `json:"error"`
}

// Account is an account with its platform, its last import and how many
// problems its submissions are on.
type Account struct {
	ID       int64      `json:"id"`
	Platform Platform   `json:"platform"`
	Handle   string     `json:"handle"`
	Cursor   string     `json:"cursor"`
	SyncedAt *int64     `json:"synced_at"`
	Last     *ImportRun `json:"last"`
	Problems int        `json:"problems"`
}

const importSQL = `
SELECT r.id, r.account_id, pl.id, pl.name, pl.builtin, COALESCE(pl.engine, ''), COALESCE(pl.base_url, ''),
       a.handle, r.kind, r.started_at, r.finished_at, r.result, r.fetched, r.added, COALESCE(r.error, '')
FROM import_run r
JOIN platform pl ON pl.id = r.platform_id
LEFT JOIN account a ON a.id = r.account_id
`

func scanImport(sc interface{ Scan(...any) error }) (ImportRun, error) {
	var r ImportRun
	err := sc.Scan(&r.ID, &r.AccountID, &r.Platform.ID, &r.Platform.Name, &r.Platform.Builtin, &r.Platform.Engine,
		&r.Platform.BaseURL, &r.Handle, &r.Kind, &r.StartedAt, &r.FinishedAt, &r.Result, &r.Fetched, &r.Added, &r.Error)
	return r, err
}

// Imports answers every import, newest first.
func (s *Store) Imports() ([]ImportRun, error) {
	rows, err := s.db.Query(importSQL + "ORDER BY r.started_at DESC, r.id DESC")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ImportRun{}
	for rows.Next() {
		r, err := scanImport(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// Accounts answers every account, in the order they were added.
func (s *Store) Accounts() ([]Account, error) {
	rows, err := s.db.Query(`SELECT a.id, pl.id, pl.name, pl.builtin, COALESCE(pl.engine, ''), COALESCE(pl.base_url, ''),
		a.handle, COALESCE(a.cursor, ''), a.synced_at,
		(SELECT count(DISTINCT problem_id) FROM submission s WHERE s.account_id = a.id)
		FROM account a JOIN platform pl ON pl.id = a.platform_id ORDER BY a.id`)
	if err != nil {
		return nil, err
	}
	out := []Account{}
	for rows.Next() {
		var a Account
		if err := rows.Scan(&a.ID, &a.Platform.ID, &a.Platform.Name, &a.Platform.Builtin, &a.Platform.Engine,
			&a.Platform.BaseURL, &a.Handle, &a.Cursor, &a.SyncedAt, &a.Problems); err != nil {
			rows.Close()
			return nil, err
		}
		out = append(out, a)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i := range out {
		r, err := scanImport(s.db.QueryRow(importSQL+"WHERE r.account_id = ? ORDER BY r.started_at DESC, r.id DESC LIMIT 1", out[i].ID))
		switch {
		case err == nil:
			out[i].Last = &r
		case !errors.Is(err, sql.ErrNoRows):
			return nil, err
		}
	}
	return out, nil
}

// PendingShown is how many problems waiting for a review Overview lists.
const PendingShown = 8

// PlatformCount is how many problems of a platform there are and how many
// of them are accepted.
type PlatformCount struct {
	Platform Platform `json:"platform"`
	Total    int      `json:"total"`
	Accepted int      `json:"accepted"`
}

// Overview is what the Overview page shows.
type Overview struct {
	Total    int `json:"total"`
	Accepted int `json:"accepted"` // status ac or ac_editorial
	// Pending is the newest PendingShown problems waiting for a review;
	// PendingCount counts them all.
	Pending      []Row `json:"pending"`
	PendingCount int   `json:"pendingCount"`
	RecentSubs   int   `json:"recentSubs"` // in the 30 days before now
	// DueCount is how many problems wait for a review today; the page fills
	// it in from DueCount, which needs a time.
	DueCount int `json:"dueCount"`
	// Planned is how many problems are in the plan and not attempted yet; the
	// other counts here leave them out, since nothing has happened to them.
	Planned    int             `json:"planned"`
	ByPlatform []PlatformCount `json:"byPlatform"` // platforms with a problem
	Accounts   []Account       `json:"accounts"`
}

// Overview answers the Overview page as of now (Unix seconds).
func (s *Store) Overview(now int64) (*Overview, error) {
	all, err := s.Problems(Filter{})
	if err != nil {
		return nil, err
	}
	ps, err := s.Platforms()
	if err != nil {
		return nil, err
	}
	o := &Overview{Pending: []Row{}, ByPlatform: []PlatformCount{}}
	counts := map[string]*PlatformCount{}
	for _, r := range all {
		if r.Status == Planned {
			o.Planned++
			continue
		}
		o.Total++
		c := counts[r.Platform.ID]
		if c == nil {
			c = &PlatformCount{Platform: r.Platform}
			counts[r.Platform.ID] = c
		}
		c.Total++
		if r.Status == "ac" || r.Status == "ac_editorial" {
			o.Accepted++
			c.Accepted++
		}
		if r.Pending {
			o.PendingCount++
			if len(o.Pending) < PendingShown {
				o.Pending = append(o.Pending, r) // all is newest first
			}
		}
	}
	for _, p := range ps {
		if c := counts[p.ID]; c != nil {
			o.ByPlatform = append(o.ByPlatform, *c)
		}
	}
	const month = 30 * 86400
	if err := s.db.QueryRow(`SELECT count(*) FROM submission WHERE submitted_at > ? AND submitted_at <= ?`,
		now-month, now).Scan(&o.RecentSubs); err != nil {
		return nil, err
	}
	if o.Accounts, err = s.Accounts(); err != nil {
		return nil, err
	}
	return o, nil
}

// ProblemID answers the id of a platform's problem.
func (s *Store) ProblemID(platformID, pid string) (int64, error) {
	var id int64
	err := s.db.QueryRow("SELECT id FROM problem WHERE platform_id = ? AND pid = ?", platformID, pid).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, ErrNotFound
	}
	return id, err
}

// LastSubmittedAt is the time of an account's newest stored submission, or
// 0 when it has none.
func (s *Store) LastSubmittedAt(accountID int64) (int64, error) {
	var at int64
	err := s.db.QueryRow("SELECT COALESCE(max(submitted_at), 0) FROM submission WHERE account_id = ?", accountID).Scan(&at)
	return at, err
}

// KnownContests answers the remote ids of a platform's stored contests.
func (s *Store) KnownContests(platformID string) (map[string]bool, error) {
	rows, err := s.db.Query("SELECT remote_id FROM contest WHERE platform_id = ?", platformID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	known := map[string]bool{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		known[id] = true
	}
	return known, rows.Err()
}

// AccountByID answers one account.
func (s *Store) AccountByID(id int64) (*Account, error) {
	as, err := s.Accounts()
	if err != nil {
		return nil, err
	}
	for i := range as {
		if as[i].ID == id {
			return &as[i], nil
		}
	}
	return nil, ErrNotFound
}

// KnownProblems answers the pids of a platform's stored problems.
func (s *Store) KnownProblems(platformID string) (map[string]bool, error) {
	rows, err := s.db.Query("SELECT pid FROM problem WHERE platform_id = ?", platformID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	known := map[string]bool{}
	for rows.Next() {
		var pid string
		if err := rows.Scan(&pid); err != nil {
			return nil, err
		}
		known[pid] = true
	}
	return known, rows.Err()
}
