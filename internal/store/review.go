package store

import (
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"sort"
	"time"
)

// ReviewTask is a problem's place in the review queue. DueAt 0 means it has
// left the queue: it was answered well enough to reach the interval limit,
// so it is mastered and stays only as a record.
type ReviewTask struct {
	ProblemID int64  `json:"problem_id"`
	DueAt     int64  `json:"due_at"`
	IntervalD int    `json:"interval_d"`
	Reps      int    `json:"reps"`
	Lapses    int    `json:"lapses"`
	LastAt    *int64 `json:"last_at"`
	AddedAt   int64  `json:"added_at"`
}

// Mastered is whether the task has left the queue.
func (t ReviewTask) Mastered() bool { return t.DueAt == 0 }

// DueItem is a problem waiting for a review and its task.
type DueItem struct {
	Row
	Task ReviewTask `json:"task"`
}

// inQueue says whether a problem belongs in the review queue: it is accepted,
// and the student wrote a cause for it (docs/product/p1.md, 谁进队列). The cause
// is the ticket — spaced repetition is for what you have learned and may forget,
// so a problem nobody has explained, and one that a sync merely reported as
// passing, stays out. A problem the student says they haven't passed is out too,
// whatever its submissions say; so is one at or below the review floor, which
// never asked for a cause in the first place.
func inQueue(f facts) bool {
	status, _ := statusOf(f)
	return f.causes > 0 && !f.skip && f.plannedAt == nil && (status == "ac" || status == "ac_editorial")
}

// taskFacts selects what inQueue needs for every problem.
const taskFactsSQL = `
SELECT p.id,
       EXISTS (SELECT 1 FROM submission s WHERE s.problem_id = p.id AND s.verdict = 'AC'),
       EXISTS (SELECT 1 FROM submission s WHERE s.problem_id = p.id AND s.score > 0),
       (SELECT count(*) FROM submission s WHERE s.problem_id = p.id AND s.verdict <> 'AC'
          AND s.submitted_at < COALESCE((SELECT min(s2.submitted_at) FROM submission s2
                                         WHERE s2.problem_id = p.id AND s2.verdict = 'AC'),
                                        9223372036854775807)),
       r.status, COALESCE(r.used_editorial, 0),
       (SELECT count(*) FROM review_cause c WHERE c.problem_id = p.id),
       p.planned_at, COALESCE(p.skip_review, 0),
       t.problem_id IS NOT NULL, COALESCE(t.due_at, 0)
FROM problem p
LEFT JOIN review r ON r.problem_id = p.id
LEFT JOIN review_task t ON t.problem_id = p.id
`

// SyncTasks brings the queue up to date with the problems and their
// reviews: a problem that belongs in the queue joins it, due tomorrow; one
// that no longer belongs leaves. A mastered problem stays out.
//
// The review floor is part of "belongs": lowering it (or raising it) is
// applied by SetReviewFloor, which runs this again.
func (s *Store) SyncTasks(now time.Time) (added, removed int, err error) {
	rows, err := s.db.Query(taskFactsSQL)
	if err != nil {
		return 0, 0, err
	}
	type entry struct {
		id      int64
		f       facts
		hasTask bool
		dueAt   int64
		inQueue bool
	}
	var entries []entry
	for rows.Next() {
		var e entry
		if err := rows.Scan(&e.id, &e.f.hasAC, &e.f.hasScore, &e.f.failedBeforeAC, &e.f.stored,
			&e.f.usedEditorial, &e.f.causes, &e.f.plannedAt, &e.f.skip, &e.hasTask, &e.dueAt); err != nil {
			rows.Close()
			return 0, 0, err
		}
		e.inQueue = inQueue(e.f)
		entries = append(entries, e)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, 0, err
	}

	tx, err := s.db.Begin()
	if err != nil {
		return 0, 0, err
	}
	defer tx.Rollback()
	due := DueAt(now, 1)
	at := now.Unix()
	for _, e := range entries {
		switch {
		case e.inQueue && !e.hasTask:
			if _, err := tx.Exec(`INSERT INTO review_task (problem_id, due_at, interval_d, reps, lapses, added_at)
				VALUES (?, ?, 1, 0, 0, ?)`, e.id, due, at); err != nil {
				return 0, 0, err
			}
			added++
		case e.inQueue && e.hasTask && e.dueAt == 0:
			// Mastered once: it stays out unless its reviews change.
		case !e.inQueue && e.hasTask:
			// A problem the student no longer needs to review, or one that
			// was mastered: its answers stay in the log, the task goes.
			if e.dueAt != 0 {
				if _, err := tx.Exec("DELETE FROM review_task WHERE problem_id = ?", e.id); err != nil {
					return 0, 0, err
				}
				removed++
			}
		}
	}
	return added, removed, tx.Commit()
}

// Task answers a problem's review task, or ErrNotFound when it has none.
func (s *Store) Task(problemID int64) (*ReviewTask, error) {
	t := ReviewTask{ProblemID: problemID}
	err := s.db.QueryRow(`SELECT due_at, interval_d, reps, lapses, last_at, added_at FROM review_task WHERE problem_id = ?`, problemID).
		Scan(&t.DueAt, &t.IntervalD, &t.Reps, &t.Lapses, &t.LastAt, &t.AddedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &t, nil
}

// Due answers the problems to review today: every task due at or before
// today's start, longest overdue first, then the easier problem.
func (s *Store) Due(now time.Time) ([]DueItem, error) {
	rows, err := s.queryRows(`WHERE EXISTS (SELECT 1 FROM review_task t
		WHERE t.problem_id = p.id AND t.due_at > 0 AND t.due_at <= ?)`, DayStart(now))
	if err != nil {
		return nil, err
	}
	due := []DueItem{}
	for _, r := range rows {
		t, err := s.Task(r.ID)
		if err != nil {
			return nil, err
		}
		due = append(due, DueItem{Row: r, Task: *t})
	}
	sort.SliceStable(due, func(i, j int) bool {
		a, b := due[i], due[j]
		if a.Task.DueAt != b.Task.DueAt {
			return a.Task.DueAt < b.Task.DueAt
		}
		if a.DiffLevel != b.DiffLevel {
			return a.DiffLevel < b.DiffLevel
		}
		return a.ID < b.ID
	})
	return due, nil
}

// Grade records an answer to a due problem and schedules it again. A
// problem that reaches the interval limit leaves the queue (DueAt 0) and
// every answer is written to the log.
func (s *Store) Grade(problemID int64, g Grade, now time.Time) (*ReviewTask, error) {
	if !slices.Contains(Grades, g) {
		return nil, fmt.Errorf("unknown grade %q", g)
	}
	t, err := s.Task(problemID)
	if err != nil {
		return nil, err
	}
	next, mastered := Next(Schedule{IntervalD: t.IntervalD, Reps: t.Reps, Lapses: t.Lapses}, g)
	logged := g
	due := DueAt(now, next.IntervalD)
	if mastered {
		logged = Mastered
		due = 0
	}
	tx, err := s.db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	at := now.Unix()
	if _, err := tx.Exec(`UPDATE review_task SET due_at = ?, interval_d = ?, reps = ?, lapses = ?, last_at = ?
		WHERE problem_id = ?`, due, next.IntervalD, next.Reps, next.Lapses, at, problemID); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(`INSERT INTO review_log (problem_id, at, grade, interval_d) VALUES (?, ?, ?, ?)`,
		problemID, at, string(logged), next.IntervalD); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.Task(problemID)
}

// DueCount is how many problems wait for a review today.
func (s *Store) DueCount(now time.Time) (int, error) {
	var n int
	err := s.db.QueryRow(`SELECT count(*) FROM review_task WHERE due_at > 0 AND due_at <= ?`, DayStart(now)).Scan(&n)
	return n, err
}
