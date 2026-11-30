package store

import (
	"database/sql"
	"errors"
	"time"
)

// SetSkip takes a problem out of the review work, or puts it back
// (docs/product/p0.md, 不复习). A skipped problem keeps its status, its
// submissions and its review, but it waits for nothing: it is not in 待复盘
// and not in the review queue, and a task it had leaves at once (its answers
// stay in review_log). Nothing else writes the mark, so a sync never clears
// it — the student undoes it, in the same place.
func (s *Store) SetSkip(problemID int64, skip bool, now time.Time) (*Row, error) {
	var v any
	if skip {
		v = 1
	}
	res, err := s.db.Exec("UPDATE problem SET skip_review = ? WHERE id = ?", v, problemID)
	if err != nil {
		return nil, err
	}
	if n, err := res.RowsAffected(); err != nil {
		return nil, err
	} else if n == 0 {
		return nil, ErrNotFound
	}
	// The queue follows the mark, the way it follows the review floor.
	if _, _, err := s.SyncTasks(now); err != nil {
		return nil, err
	}
	rs, err := s.queryRows("WHERE p.id = ?", problemID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if len(rs) == 0 {
		return nil, ErrNotFound
	}
	return &rs[0], nil
}
