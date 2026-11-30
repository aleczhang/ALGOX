package store

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
)

// PlanIn is one problem to add to the plan: its id on the platform and
// whatever the platform's catalogue could say about it. A catalogue that
// knows nothing (or a network that failed) still plans the problem — the
// title falls back to the pid and the level to unknown, which the list shows.
type PlanIn struct {
	PID       string     `json:"pid"`
	Title     string     `json:"title"`
	URL       string     `json:"url"`
	DiffRaw   string     `json:"diff_raw"`
	DiffLevel int        `json:"diff_level"`
	Contest   *ContestIn `json:"contest"`
	Tags      []string   `json:"tags"`
}

// Plan is what adding to the plan was worth: the problem's id, and whether it
// was already planned (adding twice is not an error, it just does nothing).
type Plan struct {
	ID      int64 `json:"id"`
	Already bool  `json:"already"`
}

// SetPlan puts problems in the plan, adding them when they aren't stored yet.
// It writes no submission: a problem in the plan is one the student means to
// do, not one they did.
func (s *Store) SetPlan(platform string, items []PlanIn, now int64) ([]Plan, error) {
	if platform == "" {
		return nil, errors.New("a plan needs a platform")
	}
	for _, in := range items {
		if strings.TrimSpace(in.PID) == "" {
			return nil, errors.New("a plan needs a problem id")
		}
	}
	tx, err := s.db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	var one int
	if err := tx.QueryRow("SELECT 1 FROM platform WHERE id = ?", platform).Scan(&one); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, fmt.Errorf("unknown platform %q", platform)
		}
		return nil, err
	}
	out := []Plan{}
	for _, in := range items {
		id, already, err := upsertPlanned(tx, platform, in, now)
		if err != nil {
			return nil, err
		}
		out = append(out, Plan{ID: id, Already: already})
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return out, nil
}

// upsertPlanned is SetPlan's work for one problem, inside its transaction.
func upsertPlanned(tx *sql.Tx, platform string, in PlanIn, now int64) (int64, bool, error) {
	var contest *int64
	if c := in.Contest; c != nil && c.RemoteID != "" {
		var id int64
		if err := tx.QueryRow(`INSERT INTO contest (platform_id, remote_id, title, start_at, duration_s)
			VALUES (?, ?, ?, ?, ?)
			ON CONFLICT (platform_id, remote_id) DO UPDATE SET
				title = CASE WHEN excluded.title <> excluded.remote_id THEN excluded.title ELSE contest.title END,
				start_at = COALESCE(excluded.start_at, contest.start_at),
				duration_s = COALESCE(excluded.duration_s, contest.duration_s)
			RETURNING id`, platform, c.RemoteID, cmpOr(c.Title, c.RemoteID), c.StartAt, c.DurationS).Scan(&id); err != nil {
			return 0, false, fmt.Errorf("contest %s: %w", c.RemoteID, err)
		}
		contest = &id
	}
	var id int64
	var plannedAt *int64
	err := tx.QueryRow("SELECT id, planned_at FROM problem WHERE platform_id = ? AND pid = ?",
		platform, in.PID).Scan(&id, &plannedAt)
	already := false
	switch {
	case errors.Is(err, sql.ErrNoRows):
		err = tx.QueryRow(`INSERT INTO problem (platform_id, pid, contest_id, title, url, diff_raw, diff_level, planned_at)
			VALUES (?, ?, ?, ?, NULLIF(?, ''), NULLIF(?, ''), ?, ?) RETURNING id`,
			platform, in.PID, contest, cmpOr(in.Title, in.PID), in.URL, in.DiffRaw, in.DiffLevel, now).Scan(&id)
	case err != nil:
		return 0, false, err
	default:
		// Already stored: fill in what the catalogue now knows, and keep it in
		// the plan if it was in it.
		already = plannedAt != nil
		_, err = tx.Exec(`UPDATE problem SET
				contest_id = COALESCE(?, contest_id),
				title = COALESCE(NULLIF(?, ''), title),
				url = COALESCE(NULLIF(?, ''), url),
				diff_raw = COALESCE(NULLIF(?, ''), diff_raw),
				diff_level = CASE WHEN ? > 0 THEN ? ELSE diff_level END,
				planned_at = COALESCE(planned_at, ?)
			WHERE id = ?`, contest, in.Title, in.URL, in.DiffRaw, in.DiffLevel, in.DiffLevel, now, id)
	}
	if err != nil {
		return 0, false, fmt.Errorf("problem %s: %w", in.PID, err)
	}
	for _, name := range in.Tags {
		if name = strings.TrimSpace(name); name == "" {
			continue
		}
		if _, err := tx.Exec(`INSERT INTO tag (name) VALUES (?) ON CONFLICT (name) DO NOTHING`, name); err != nil {
			return 0, false, err
		}
		if _, err := tx.Exec(`INSERT INTO problem_tag (problem_id, tag_id) SELECT ?, id FROM tag WHERE name = ?
			ON CONFLICT DO NOTHING`, id, name); err != nil {
			return 0, false, err
		}
	}
	return id, already, nil
}

// RemovePlan takes a problem out of the plan. A problem that was only ever
// planned — no submission, no review, no causes — is deleted rather than left
// behind, since nothing else would ever show it.
func (s *Store) RemovePlan(problemID int64) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var plannedAt *int64
	err = tx.QueryRow("SELECT planned_at FROM problem WHERE id = ?", problemID).Scan(&plannedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if plannedAt == nil {
		return nil // not in the plan: nothing to do, and not an error
	}
	var used int
	if err := tx.QueryRow(`SELECT
			(SELECT count(*) FROM submission WHERE problem_id = ?) +
			(SELECT count(*) FROM review WHERE problem_id = ?)`,
		problemID, problemID).Scan(&used); err != nil {
		return err
	}
	if used == 0 {
		if _, err := tx.Exec("DELETE FROM problem WHERE id = ?", problemID); err != nil {
			return err
		}
	} else if _, err := tx.Exec("UPDATE problem SET planned_at = NULL WHERE id = ?", problemID); err != nil {
		return err
	}
	return tx.Commit()
}
