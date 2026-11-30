package store

import (
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
)

// The values the schema's CHECKs allow, so a bad one is refused with a
// clear message before SQLite's own.
var (
	Verdicts = []string{"AC", "WA", "TLE", "MLE", "RE", "CE", "OTHER"}
	Statuses = []string{"ac", "ac_editorial", "partial", "failed"}
	Causes   = []string{"misread", "wrong_idea", "edge_case", "overflow", "complexity", "impl_bug", "template", "unknown_algo"}
	Sources  = []string{"api", "paste", "manual"}
	Kinds    = []string{"sync", "paste", "manual"}
)

// ReviewInput is what the student writes about a problem. Status nil
// leaves the status to the submissions.
type ReviewInput struct {
	Status        *string  `json:"status"`
	UsedEditorial bool     `json:"used_editorial"`
	Minutes       *int64   `json:"minutes"`
	Notes         string   `json:"notes"`
	Code          string   `json:"code"`
	Causes        []string `json:"causes"`
}

// SaveReview writes a problem's review and replaces its causes, and
// answers the problem as it now is. It touches nothing an import writes.
func (s *Store) SaveReview(problemID int64, in ReviewInput, now int64) (*Detail, error) {
	if in.Status != nil && !slices.Contains(Statuses, *in.Status) {
		return nil, fmt.Errorf("unknown status %q", *in.Status)
	}
	for _, c := range in.Causes {
		if !slices.Contains(Causes, c) {
			return nil, fmt.Errorf("unknown cause %q", c)
		}
	}
	if in.Minutes != nil && *in.Minutes < 0 {
		return nil, errors.New("minutes can't be negative")
	}
	tx, err := s.db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	var one int
	if err := tx.QueryRow("SELECT 1 FROM problem WHERE id = ?", problemID).Scan(&one); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	if _, err := tx.Exec(`INSERT INTO review (problem_id, status, used_editorial, minutes, notes, code, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (problem_id) DO UPDATE SET status = excluded.status, used_editorial = excluded.used_editorial,
			minutes = excluded.minutes, notes = excluded.notes, code = excluded.code, updated_at = excluded.updated_at`,
		problemID, in.Status, in.UsedEditorial, in.Minutes, in.Notes, in.Code, now); err != nil {
		return nil, err
	}
	if _, err := tx.Exec("DELETE FROM review_cause WHERE problem_id = ?", problemID); err != nil {
		return nil, err
	}
	for _, c := range in.Causes {
		if _, err := tx.Exec("INSERT OR IGNORE INTO review_cause (problem_id, cause) VALUES (?, ?)", problemID, c); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	// The review decides whether the problem belongs in the queue.
	if _, _, err := s.SyncTasks(time.Unix(now, 0)); err != nil {
		return nil, err
	}
	return s.Problem(problemID)
}

// AddPlatform adds a platform of the user's own, named custom-<n>, and
// answers it.
func (s *Store) AddPlatform(name, engine, baseURL string) (*Platform, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, errors.New("a platform needs a name")
	}
	tx, err := s.db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	rows, err := tx.Query("SELECT id FROM platform WHERE id LIKE 'custom-%'")
	if err != nil {
		return nil, err
	}
	n := 0
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return nil, err
		}
		if k, err := strconv.Atoi(strings.TrimPrefix(id, "custom-")); err == nil && k > n {
			n = k
		}
	}
	rows.Close()
	p := Platform{ID: fmt.Sprintf("custom-%d", n+1), Name: name, Engine: strings.TrimSpace(engine), BaseURL: strings.TrimRight(strings.TrimSpace(baseURL), "/")}
	if _, err := tx.Exec("INSERT INTO platform (id, name, builtin, engine, base_url) VALUES (?, ?, 0, NULLIF(?, ''), NULLIF(?, ''))",
		p.ID, p.Name, p.Engine, p.BaseURL); err != nil {
		return nil, err
	}
	return &p, tx.Commit()
}

// SetAccount answers the id of the platform's account with handle, adding
// it when there is none. A new handle is a new account: the old one keeps
// its submissions, so they are never filed under someone else's name.
func (s *Store) SetAccount(platformID, handle string) (int64, error) {
	handle = strings.TrimSpace(handle)
	if handle == "" {
		return 0, errors.New("enter a handle")
	}
	var id int64
	err := s.db.QueryRow(`INSERT INTO account (platform_id, handle) VALUES (?, ?)
		ON CONFLICT (platform_id, handle) DO UPDATE SET handle = excluded.handle RETURNING id`,
		platformID, handle).Scan(&id)
	return id, err
}

// BeginImport records an import that has started and answers its id.
// Every import ends with FinishImport or FailImport; one left running when
// algox stops is failed by Open.
func (s *Store) BeginImport(kind, platformID string, accountID *int64, now int64) (int64, error) {
	if !slices.Contains(Kinds, kind) {
		return 0, fmt.Errorf("unknown import kind %q", kind)
	}
	if accountID != nil {
		var p string
		if err := s.db.QueryRow("SELECT platform_id FROM account WHERE id = ?", *accountID).Scan(&p); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return 0, fmt.Errorf("account %d: %w", *accountID, ErrNotFound)
			}
			return 0, err
		}
		if p != platformID {
			return 0, fmt.Errorf("account %d is on %s, not %s", *accountID, p, platformID)
		}
	}
	var id int64
	err := s.db.QueryRow(`INSERT INTO import_run (account_id, platform_id, kind, started_at, result)
		VALUES (?, ?, ?, ?, 'running') RETURNING id`, accountID, platformID, kind, now).Scan(&id)
	return id, err
}

// ContestIn is a contest as an import gives it.
type ContestIn struct {
	RemoteID  string `json:"remote_id"`
	Title     string `json:"title"`
	StartAt   *int64 `json:"start_at"`
	DurationS *int64 `json:"duration_s"`
}

// ProblemIn is a problem as an import gives it. Empty fields leave what
// the database has.
type ProblemIn struct {
	PID       string     `json:"pid"`
	Title     string     `json:"title"`
	URL       string     `json:"url"`
	DiffRaw   string     `json:"diff_raw"`
	DiffLevel int        `json:"diff_level"`
	Contest   *ContestIn `json:"contest"`
	Tags      []string   `json:"tags"`
}

// SubmissionIn is a submission as an import gives it. PID names its
// problem on the import's platform: one in the batch or already stored.
type SubmissionIn struct {
	PID         string   `json:"pid"`
	RemoteID    *string  `json:"remote_id"`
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

// Batch is what one import brings.
type Batch struct {
	Problems    []ProblemIn    `json:"problems"`
	Submissions []SubmissionIn `json:"submissions"`
	// Cursor is a sync's new position, stored on its account; nil keeps it.
	Cursor *string `json:"cursor"`
}

// ImportResult is a finished import, how many problems it added and how
// many stored submissions took a new verdict; the run's Added counts new
// submissions.
type ImportResult struct {
	Run                ImportRun `json:"run"`
	AddedProblems      int       `json:"added_problems"`
	UpdatedSubmissions int       `json:"updated_submissions"`
}

// check refuses a batch with a row the tables would refuse, naming it.
func (b Batch) check() error {
	for i, p := range b.Problems {
		if strings.TrimSpace(p.PID) == "" {
			return fmt.Errorf("problem %d: no problem id", i+1)
		}
		if p.DiffLevel < 0 || p.DiffLevel > 8 {
			return fmt.Errorf("problem %s: difficulty level %d is not 0–8", p.PID, p.DiffLevel)
		}
		if p.Contest != nil && strings.TrimSpace(p.Contest.RemoteID) == "" {
			return fmt.Errorf("problem %s: its contest has no id", p.PID)
		}
	}
	for i, sub := range b.Submissions {
		where := fmt.Sprintf("submission %d (%s)", i+1, sub.PID)
		switch {
		case strings.TrimSpace(sub.PID) == "":
			return fmt.Errorf("submission %d: no problem id", i+1)
		case sub.SubmittedAt <= 0:
			return fmt.Errorf("%s: no submission time", where)
		case !slices.Contains(Verdicts, sub.Verdict):
			return fmt.Errorf("%s: unknown verdict %q", where, sub.Verdict)
		case !slices.Contains(Sources, sub.Source):
			return fmt.Errorf("%s: unknown source %q", where, sub.Source)
		}
	}
	return nil
}

// FinishImport writes a batch for the running import run in one
// transaction and marks the run ok. Problems and contests are upserted,
// tags only added, and a submission already there is skipped, except that
// a synced one takes its new verdict. Reviews are
// never touched. When the batch can't be written the run is marked failed
// with the reason, and the reason is returned.
func (s *Store) FinishImport(run int64, b Batch, now int64) (*ImportResult, error) {
	r, err := s.importRun(run)
	if err != nil {
		return nil, err
	}
	if r.Result != "running" {
		return nil, fmt.Errorf("import %d has already finished", run)
	}
	res, err := s.write(r, b, now)
	if err == nil {
		// New problems may belong in the review queue.
		if _, _, serr := s.SyncTasks(time.Unix(now, 0)); serr != nil {
			err = serr
		}
	}
	if err != nil {
		if ferr := s.FailImport(run, err.Error(), now); ferr != nil {
			return nil, errors.Join(err, ferr)
		}
		return nil, err
	}
	if res.Run, err = s.importRun(run); err != nil {
		return nil, err
	}
	return res, nil
}

func (s *Store) write(r ImportRun, b Batch, now int64) (*ImportResult, error) {
	if err := b.check(); err != nil {
		return nil, err
	}
	platform := r.Platform.ID
	tx, err := s.db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	res := &ImportResult{}
	for _, p := range b.Problems {
		var contest *int64
		if c := p.Contest; c != nil {
			var id int64
			if err := tx.QueryRow(`INSERT INTO contest (platform_id, remote_id, title, start_at, duration_s) VALUES (?, ?, ?, ?, ?)
				ON CONFLICT (platform_id, remote_id) DO UPDATE SET
					title = CASE WHEN excluded.title <> excluded.remote_id THEN excluded.title ELSE contest.title END,
					start_at = COALESCE(excluded.start_at, contest.start_at),
					duration_s = COALESCE(excluded.duration_s, contest.duration_s)
				RETURNING id`, platform, c.RemoteID, cmpOr(c.Title, c.RemoteID), c.StartAt, c.DurationS).Scan(&id); err != nil {
				return nil, fmt.Errorf("contest %s: %w", c.RemoteID, err)
			}
			contest = &id
		}
		var id int64
		err := tx.QueryRow("SELECT id FROM problem WHERE platform_id = ? AND pid = ?", platform, p.PID).Scan(&id)
		switch {
		case errors.Is(err, sql.ErrNoRows):
			err = tx.QueryRow(`INSERT INTO problem (platform_id, pid, contest_id, title, url, diff_raw, diff_level)
				VALUES (?, ?, ?, ?, NULLIF(?, ''), NULLIF(?, ''), ?) RETURNING id`,
				platform, p.PID, contest, cmpOr(p.Title, p.PID), p.URL, p.DiffRaw, p.DiffLevel).Scan(&id)
			res.AddedProblems++
		case err == nil && r.Kind == "manual":
			// Adding a problem by hand that is already there adds its
			// submission and leaves the problem as it was.
		case err == nil:
			_, err = tx.Exec(`UPDATE problem SET
					contest_id = COALESCE(?, contest_id),
					title = COALESCE(NULLIF(?, ''), title),
					url = COALESCE(NULLIF(?, ''), url),
					diff_raw = COALESCE(NULLIF(?, ''), diff_raw),
					diff_level = CASE WHEN ? > 0 THEN ? ELSE diff_level END
				WHERE id = ?`, contest, p.Title, p.URL, p.DiffRaw, p.DiffLevel, p.DiffLevel, id)
		}
		if err != nil {
			return nil, fmt.Errorf("problem %s: %w", p.PID, err)
		}
		for _, name := range p.Tags {
			if name = strings.TrimSpace(name); name == "" {
				continue
			}
			if _, err := tx.Exec(`INSERT INTO tag (name) VALUES (?) ON CONFLICT (name) DO NOTHING`, name); err != nil {
				return nil, err
			}
			if _, err := tx.Exec(`INSERT OR IGNORE INTO problem_tag (problem_id, tag_id) SELECT ?, id FROM tag WHERE name = ?`, id, name); err != nil {
				return nil, err
			}
		}
	}

	added := 0
	for i, sub := range b.Submissions {
		var problem int64
		if err := tx.QueryRow("SELECT id FROM problem WHERE platform_id = ? AND pid = ?", platform, sub.PID).Scan(&problem); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return nil, fmt.Errorf("submission %d: no problem %s on %s", i+1, sub.PID, platform)
			}
			return nil, err
		}
		out, err := tx.Exec(`INSERT OR IGNORE INTO submission (platform_id, remote_id, account_id, problem_id, submitted_at,
				verdict, verdict_raw, score, language, time_ms, memory_kb, in_contest, code, source, import_id)
			VALUES (?, ?, ?, ?, ?, ?, NULLIF(?, ''), ?, NULLIF(?, ''), ?, ?, ?, NULLIF(?, ''), ?, ?)`,
			platform, sub.RemoteID, r.AccountID, problem, sub.SubmittedAt, sub.Verdict, sub.VerdictRaw, sub.Score,
			sub.Language, sub.TimeMS, sub.MemoryKB, sub.InContest, sub.Code, sub.Source, r.ID)
		if err != nil {
			return nil, fmt.Errorf("submission %d (%s): %w", i+1, sub.PID, err)
		}
		if n, _ := out.RowsAffected(); n > 0 {
			added++
			// The problem was only planned; the submission is the plan being
			// carried out, so the mark goes and the status follows the attempt.
			if _, err := tx.Exec("UPDATE problem SET planned_at = NULL WHERE id = ?", problem); err != nil {
				return nil, err
			}
			continue
		}
		// A platform's verdict can change after the fact (system tests, a
		// hack, a rejudge): a synced submission seen again takes the new one.
		// Pasted and hand-entered rows are kept as they were.
		if sub.Source == "api" && sub.RemoteID != nil {
			out, err := tx.Exec(`UPDATE submission SET verdict = ?, verdict_raw = NULLIF(?, ''), score = ?, time_ms = ?, memory_kb = ?
				WHERE platform_id = ? AND remote_id = ? AND source = 'api'
				AND (verdict IS NOT ? OR verdict_raw IS NOT NULLIF(?, '') OR score IS NOT ? OR time_ms IS NOT ? OR memory_kb IS NOT ?)`,
				sub.Verdict, sub.VerdictRaw, sub.Score, sub.TimeMS, sub.MemoryKB, platform, *sub.RemoteID,
				sub.Verdict, sub.VerdictRaw, sub.Score, sub.TimeMS, sub.MemoryKB)
			if err != nil {
				return nil, fmt.Errorf("submission %d (%s): %w", i+1, sub.PID, err)
			}
			if n, _ := out.RowsAffected(); n > 0 {
				res.UpdatedSubmissions++
			}
		}
	}

	if r.AccountID != nil {
		// A cursor only ever moves forward: a batch whose newest item is older
		// than what is stored (a narrow re-read, an account whose newest
		// submission was removed) must not walk it back and re-read the lot
		// next time.
		cursor := b.Cursor
		if cursor != nil && !advances(tx, *r.AccountID, *cursor) {
			cursor = nil
		}
		if _, err := tx.Exec("UPDATE account SET cursor = COALESCE(?, cursor), synced_at = ? WHERE id = ?",
			cursor, now, *r.AccountID); err != nil {
			return nil, err
		}
	}
	if _, err := tx.Exec(`UPDATE import_run SET result = 'ok', finished_at = ?, fetched = ?, added = ?, error = NULL
		WHERE id = ?`, now, len(b.Submissions), added, r.ID); err != nil {
		return nil, err
	}
	return res, tx.Commit()
}

// FailImport marks a running import failed with why.
func (s *Store) FailImport(run int64, why string, now int64) error {
	out, err := s.db.Exec(`UPDATE import_run SET result = 'failed', finished_at = ?, error = ?
		WHERE id = ? AND result = 'running'`, now, why, run)
	if err != nil {
		return err
	}
	if n, _ := out.RowsAffected(); n == 0 {
		return fmt.Errorf("import %d: %w, or already finished", run, ErrNotFound)
	}
	return nil
}

func (s *Store) importRun(id int64) (ImportRun, error) {
	r, err := scanImport(s.db.QueryRow(importSQL+"WHERE r.id = ?", id))
	if errors.Is(err, sql.ErrNoRows) {
		return r, fmt.Errorf("import %d: %w", id, ErrNotFound)
	}
	return r, err
}

// cmpOr is a, or b when a is blank.
func cmpOr(a, b string) string {
	if strings.TrimSpace(a) == "" {
		return b
	}
	return a
}

// advances says whether next is further along than the cursor already stored
// for the account. The cursors are decimal numbers on every platform (a
// submission id, a time, a record id); one that isn't is replaced rather than
// compared, since there is nothing to compare it with.
func advances(tx *sql.Tx, accountID int64, next string) bool {
	var stored sql.NullString
	if err := tx.QueryRow("SELECT cursor FROM account WHERE id = ?", accountID).Scan(&stored); err != nil {
		return true
	}
	if !stored.Valid || stored.String == "" {
		return true
	}
	old, errOld := strconv.ParseInt(stored.String, 10, 64)
	n, errNew := strconv.ParseInt(next, 10, 64)
	if errOld != nil || errNew != nil {
		return true
	}
	return n > old
}
