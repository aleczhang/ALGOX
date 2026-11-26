package store

import (
	"errors"
	"testing"
	"time"
)

var day0 = time.Date(2026, 5, 1, 9, 0, 0, 0, time.Local)

// queueFixture is three problems: 1 accepted with a cause (in the queue),
// 2 never accepted (in the queue), 3 accepted with nothing wrong (out).
func queueFixture(t *testing.T) *Store {
	t.Helper()
	s := fixture(t)
	exec(t, s, `INSERT INTO submission (platform_id, problem_id, submitted_at, verdict, source) VALUES ('atcoder', 3, 10, 'AC', 'manual')`)
	if _, err := s.SaveReview(3, ReviewInput{}, day0.Unix()); err != nil {
		t.Fatal(err)
	}
	return s
}

func tasks(t *testing.T, s *Store) map[int64]int64 {
	t.Helper()
	rows, err := s.db.Query("SELECT problem_id, due_at FROM review_task")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	out := map[int64]int64{}
	for rows.Next() {
		var id, due int64
		if err := rows.Scan(&id, &due); err != nil {
			t.Fatal(err)
		}
		out[id] = due
	}
	return out
}

func TestQueueEntryFollowsTheReview(t *testing.T) {
	s := queueFixture(t)
	// fixture: 1 has an AC and no cause yet, 2 has a WA and a cause, 3 was
	// just accepted, so only 2 is in the queue.
	ts := tasks(t, s)
	if len(ts) != 1 {
		t.Fatalf("%d problems queued, want 1 (problem 2 only)", len(ts))
	}
	if _, ok := ts[1]; ok {
		t.Error("problem 1 is accepted with no cause yet, so it shouldn't be queued")
	}
	if ts[2] != DueAt(day0, 1) {
		t.Errorf("problem 2 due %d, want tomorrow", ts[2])
	}
	// Giving it a cause puts it in the queue.
	if _, err := s.SaveReview(1, ReviewInput{Causes: []string{"edge_case"}}, day0.Unix()); err != nil {
		t.Fatal(err)
	}
	if _, ok := tasks(t, s)[1]; !ok {
		t.Error("a cause didn't queue the problem")
	}
	// Clearing the cause and keeping it accepted takes it out again.
	if _, err := s.SaveReview(1, ReviewInput{}, day0.Unix()); err != nil {
		t.Fatal(err)
	}
	if _, ok := tasks(t, s)[1]; ok {
		t.Error("a clean accepted problem stayed in the queue")
	}
}

func TestGradeWalksTheIntervals(t *testing.T) {
	s := queueFixture(t)
	now := day0
	// problem 2 is due tomorrow; grade it then, next then, and so on.
	var seen []int
	for i := 0; i < 7; i++ {
		now = time.Unix(DueAt(now, 1)-3600, 0).Add(time.Hour) // the due day, morning
		if _, err := s.Grade(2, Remembered, now); err != nil {
			t.Fatal(err)
		}
		task, _ := s.Task(2)
		seen = append(seen, task.IntervalD)
		if task.Mastered() {
			break
		}
	}
	want := []int{2, 4, 8, 16, 32, 60}
	if len(seen) != len(want) {
		t.Fatalf("intervals %v, want %v", seen, want)
	}
	for i := range want {
		if seen[i] != want[i] {
			t.Fatalf("intervals %v, want %v", seen, want)
		}
	}
	task, _ := s.Task(2)
	if !task.Mastered() || task.DueAt != 0 {
		t.Errorf("after 60 days the task is %+v", task)
	}
	// A mastered problem is out of today's queue and stays out when the
	// queue is rebuilt.
	if due, _ := s.Due(now.AddDate(0, 0, 400)); len(due) != 0 && due[0].ID == 2 {
		t.Error("a mastered problem is still due")
	}
	if _, _, err := s.SyncTasks(now); err != nil {
		t.Fatal(err)
	}
	if got := tasks(t, s)[2]; got != 0 {
		t.Errorf("a mastered problem came back with due %d", got)
	}
}

func TestGradeLogsEveryAnswer(t *testing.T) {
	s := queueFixture(t)
	now := time.Unix(DueAt(day0, 1), 0)
	for _, g := range []Grade{Forgot, Hard, Remembered} {
		if _, err := s.Grade(2, g, now); err != nil {
			t.Fatal(err)
		}
		now = now.AddDate(0, 0, 1)
	}
	var grades []string
	rows, err := s.db.Query("SELECT grade FROM review_log WHERE problem_id = 2 ORDER BY id")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var g string
		rows.Scan(&g)
		grades = append(grades, g)
	}
	if len(grades) != 3 || grades[0] != "forgot" || grades[2] != "remembered" {
		t.Errorf("log %v", grades)
	}
	task, _ := s.Task(2)
	if task.Lapses != 1 || task.Reps != 2 || task.LastAt == nil {
		t.Errorf("task %+v", task)
	}
	if _, err := s.Grade(2, Mastered, now); err == nil {
		t.Error("Mastered was accepted as an answer")
	}
	if _, err := s.Grade(99, Remembered, now); !errors.Is(err, ErrNotFound) {
		t.Errorf("grading a problem with no task: %v", err)
	}
}

func TestDueOrdersOverdueThenEasier(t *testing.T) {
	s := queueFixture(t)
	// Problem 1 joins as well, made harder and already overdue.
	exec(t, s, `UPDATE problem SET diff_level = 6 WHERE id = 1`)
	if _, err := s.SaveReview(1, ReviewInput{Causes: []string{"overflow"}}, day0.Unix()); err != nil {
		t.Fatal(err)
	}
	exec(t, s, `UPDATE review_task SET due_at = ? WHERE problem_id = 1`, DayStart(day0)-3*86400)
	exec(t, s, `UPDATE problem SET diff_level = 1 WHERE id = 2`)
	due, err := s.Due(day0)
	if err != nil {
		t.Fatal(err)
	}
	// Problem 1 is overdue, problem 2 only falls due tomorrow.
	if len(due) != 1 || due[0].ID != 1 || due[0].Task.DueAt != DayStart(day0)-3*86400 {
		t.Fatalf("due %d items, first %d", len(due), due[0].ID)
	}
	if n, _ := s.DueCount(day0); n != 1 {
		t.Errorf("today's count %d, want 1", n)
	}
	if n, _ := s.DueCount(day0.AddDate(0, 0, 1)); n != 2 {
		t.Errorf("tomorrow's count %d, want 2", n)
	}
}

func TestOpenSeedsTheQueueForStoredProblems(t *testing.T) {
	s := fixture(t) // problem 2 has a WA and a cause
	path := ""
	if err := s.db.QueryRow("PRAGMA database_list").Scan(new(string), new(string), &path); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec("DELETE FROM review_task"); err != nil {
		t.Fatal(err)
	}
	s.Close()
	again, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer again.Close()
	// Problems 2 and 3 have no AC, so both belong in the queue; problem 1
	// is accepted with no cause and doesn't.
	ids := tasks(t, again)
	if len(ids) != 2 {
		t.Errorf("%d tasks seeded, want 2 (problems 2 and 3): %v", len(ids), ids)
	}
	if _, ok := ids[2]; !ok {
		t.Errorf("problem 2 wasn't queued: %v", ids)
	}
	if _, ok := ids[1]; ok {
		t.Errorf("problem 1 was queued: %v", ids)
	}
}
