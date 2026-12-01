package store

import (
	"errors"
	"testing"
	"time"
)

var day0 = time.Date(2026, 5, 1, 9, 0, 0, 0, time.Local)

// queueFixture is three problems (docs/product/p1.md, 谁进队列): 2 is accepted
// and explained, so it is in the queue; 1 is accepted with no cause yet, and 3
// was accepted and never explained, so both are out.
func queueFixture(t *testing.T) *Store {
	t.Helper()
	s := fixture(t)
	exec(t, s, `INSERT INTO submission (platform_id, problem_id, submitted_at, verdict, source) VALUES ('atcoder', 3, 10, 'AC', 'manual')`)
	if _, err := s.SaveReview(3, ReviewInput{}, day0.Unix()); err != nil {
		t.Fatal(err)
	}
	// 2 has a WA and a cause; the AC makes it a problem that was solved and
	// explained, which is what the queue holds. Writing a submission this way
	// skips the import that would have queued it, so the queue is rebuilt.
	exec(t, s, `INSERT INTO submission (platform_id, problem_id, submitted_at, verdict, source) VALUES ('atcoder', 2, 400, 'AC', 'manual')`)
	if _, _, err := s.SyncTasks(day0); err != nil {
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
	// Only 2 is both accepted and explained; 1 is accepted with no cause yet
	// and 3 was accepted and never explained.
	ts := tasks(t, s)
	if len(ts) != 1 {
		t.Fatalf("%d problems queued, want 1 (problem 2 only)", len(ts))
	}
	if _, ok := ts[1]; ok {
		t.Error("problem 1 is accepted with no cause yet, so it shouldn't be queued")
	}
	if _, ok := ts[3]; ok {
		t.Error("problem 3 was never explained, so it shouldn't be queued")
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
	s := fixture(t) // problem 2 has a WA, a cause and (below) an AC
	path := ""
	if err := s.db.QueryRow("PRAGMA database_list").Scan(new(string), new(string), &path); err != nil {
		t.Fatal(err)
	}
	exec(t, s, `INSERT INTO submission (platform_id, problem_id, submitted_at, verdict, source) VALUES ('atcoder', 2, 400, 'AC', 'manual')`)
	if _, err := s.db.Exec("DELETE FROM review_task"); err != nil {
		t.Fatal(err)
	}
	s.Close()
	again, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer again.Close()
	// Problem 2 is accepted and explained, so it belongs in the queue; 1 is
	// accepted with no cause, and 3 was never accepted.
	ids := tasks(t, again)
	if len(ids) != 1 {
		t.Errorf("%d tasks seeded, want 1 (problem 2): %v", len(ids), ids)
	}
	if _, ok := ids[2]; !ok {
		t.Errorf("problem 2 wasn't queued: %v", ids)
	}
	if _, ok := ids[1]; ok {
		t.Errorf("problem 1 was queued: %v", ids)
	}
}

func TestTheReviewFloorDecidesWhatIsAskedAbout(t *testing.T) {
	s := fixture(t)
	// Five problems nobody has explained: 1, 3 and 4 are 入门 (1), 2 is 普及−
	// (2) and 5 has no level at all (暂无评定, which is not easy). 4 has a cause
	// and 5 used the editorial, which is what keeps them in at every floor.
	exec(t, s, `INSERT INTO problem (id, platform_id, pid, title, diff_level) VALUES (4, 'codeforces', '4B', 'Before an Exam', 1)`)
	exec(t, s, `INSERT INTO problem (id, platform_id, pid, title, diff_level) VALUES (5, 'codeforces', '4C', 'Registration', 1)`)
	// 1 failed for good: the fixture's AC would keep it out as passed.
	exec(t, s, `DELETE FROM submission WHERE problem_id = 1 AND verdict = 'AC'`)
	exec(t, s, `UPDATE problem SET diff_level = 2 WHERE id = 2`)
	// Only the level decides for 2: the fixture's cause would keep it in.
	exec(t, s, `DELETE FROM review_cause WHERE problem_id = 2`)
	exec(t, s, `INSERT INTO submission (platform_id, problem_id, submitted_at, verdict, source) VALUES ('codeforces', 1, 100, 'WA', 'manual')`)
	exec(t, s, `INSERT INTO submission (platform_id, problem_id, submitted_at, verdict, source) VALUES ('codeforces', 3, 100, 'WA', 'manual')`)
	exec(t, s, `INSERT INTO submission (platform_id, problem_id, submitted_at, verdict, source) VALUES ('codeforces', 4, 100, 'WA', 'manual')`)
	exec(t, s, `INSERT INTO submission (platform_id, problem_id, submitted_at, verdict, source) VALUES ('codeforces', 5, 100, 'AC', 'manual')`)
	exec(t, s, `INSERT INTO review (problem_id, used_editorial, updated_at) VALUES (5, 1, 100)`)
	exec(t, s, `INSERT INTO review (problem_id, updated_at) VALUES (4, 100)`)
	exec(t, s, `INSERT INTO review_cause VALUES (4, 'wrong_idea')`)

	waits := func(floor int) map[int64]bool {
		t.Helper()
		if err := s.SetReviewFloor(floor); err != nil {
			t.Fatal(err)
		}
		rows, err := s.Problems(Filter{})
		if err != nil {
			t.Fatal(err)
		}
		out := map[int64]bool{}
		for _, r := range rows {
			out[r.ID] = r.Pending
		}
		return out
	}
	has := func(floor int, at ...int64) {
		t.Helper()
		got := waits(floor)
		for id, pending := range got {
			want := false
			for _, w := range at {
				if w == id {
					want = true
				}
			}
			if pending != want {
				t.Errorf("floor %d: problem %d pending %v, want %v", floor, id, pending, want)
			}
		}
	}
	// 1 入门 alone is out; 2 普及− is above it, 3 has no level, 4 has a cause
	// (so it isn't waiting for one) and 5 used the editorial.
	has(1, 2, 3, 5)
	// A floor of 2 takes 普及− with it.
	has(2, 3, 5)
	// Off asks about every problem again, including the 入门 one.
	has(0, 1, 2, 3, 5)
	// And back on, which is what saving the setting does.
	has(1, 2, 3, 5)
	if err := s.SetReviewFloor(9); err == nil {
		t.Error("a floor of 9 was accepted")
	}

	// The floor decides what is asked about, not what is in the queue: a
	// problem leaves it only when its cause does.
	exec(t, s, `INSERT INTO submission (platform_id, problem_id, submitted_at, verdict, source) VALUES ('atcoder', 2, 500, 'AC', 'manual')`)
	if _, err := s.SaveReview(2, ReviewInput{Causes: []string{"edge_case"}}, day0.Unix()); err != nil {
		t.Fatal(err)
	}
	if _, ok := tasks(t, s)[2]; !ok {
		t.Fatal("an explained problem is not in the queue")
	}
	if err := s.SetReviewFloor(8); err != nil {
		t.Fatal(err)
	}
	if _, ok := tasks(t, s)[2]; !ok {
		t.Error("raising the floor took an explained problem out of the queue")
	}
}

func TestSkipTakesAProblemOutOfTheReviewWork(t *testing.T) {
	s := queueFixture(t)
	// Problem 4 is a failed problem nobody has explained yet: it is in 待复盘
	// and in the queue. Problem 2 stays for the queue's own side: it is in the
	// queue by its cause, not by waiting for anything.
	exec(t, s, `INSERT INTO problem (id, platform_id, pid, title, diff_level) VALUES (4, 'atcoder', 'abc350_e', 'Bucket Tool', 4)`)
	exec(t, s, `INSERT INTO submission (platform_id, problem_id, submitted_at, verdict, source) VALUES ('atcoder', 4, 500, 'TLE', 'manual')`)
	pending := func() []int64 {
		t.Helper()
		rs, err := s.Problems(Filter{Status: FilterPending})
		if err != nil {
			t.Fatal(err)
		}
		return ids(rs)
	}
	if len(pending()) != 1 || pending()[0] != 4 {
		t.Fatalf("待复盘 %v, want problem 4 only", pending())
	}

	row, err := s.SetSkip(4, true, day0)
	if err != nil {
		t.Fatal(err)
	}
	if !row.Skip || row.Pending {
		t.Errorf("skipped problem: skip %v, pending %v", row.Skip, row.Pending)
	}
	if rs := pending(); len(rs) != 0 {
		t.Errorf("待复盘 still holds %v", rs)
	}
	if len(tasks(t, s)) != 1 {
		t.Errorf("the queue still holds more than problem 2: %v", tasks(t, s))
	}
	rs, err := s.Problems(Filter{Status: FilterSkipped})
	if err != nil || len(rs) != 1 || rs[0].ID != 4 {
		t.Fatalf("skipped list %v, %v", ids(rs), err)
	}

	// Putting it back makes it wait again — but it was never accepted, so it
	// waits to be explained, not to be reviewed: no task.
	row, err = s.SetSkip(4, false, day0)
	if err != nil {
		t.Fatal(err)
	}
	if row.Skip || !row.Pending {
		t.Errorf("put back: skip %v, pending %v", row.Skip, row.Pending)
	}
	if ts := tasks(t, s); len(ts) != 1 {
		t.Errorf("an unaccepted problem came back to the queue: %v", ts)
	}
	if _, err := s.SetSkip(999, true, day0); !errors.Is(err, ErrNotFound) {
		t.Errorf("an unknown id: %v", err)
	}
}

func TestASkippedProblemStaysSkippedThroughASync(t *testing.T) {
	s := queueFixture(t)
	if _, err := s.SetSkip(2, true, day0); err != nil {
		t.Fatal(err)
	}
	// A sync that reads the same problem again — a newer verdict, even — is
	// the platform talking, not the student: the mark stands.
	run, err := s.BeginImport("sync", "atcoder", nil, day0.Unix())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.FinishImport(run, Batch{Submissions: []SubmissionIn{
		{PID: "abc350_d", SubmittedAt: 500, Verdict: "WA", Source: "api"}}}, day0.Unix()); err != nil {
		t.Fatal(err)
	}
	rs, err := s.Problems(Filter{Status: FilterSkipped})
	if err != nil || len(rs) != 1 || rs[0].ID != 2 {
		t.Fatalf("skipped list %v, %v", ids(rs), err)
	}
	if rs[0].Status != "ac" {
		t.Errorf("status %q, want ac: skipping changes no status", rs[0].Status)
	}
	if _, err := s.Task(2); !errors.Is(err, ErrNotFound) {
		t.Errorf("the sync put it back in the queue: %v", err)
	}
}

func TestAPassAfterThreeRejectionsWaitsForAReview(t *testing.T) {
	s, _ := open(t)
	// Three problems, all accepted: 1 was passed on the third try (two
	// rejections), 2 on the fourth (three rejections), 3 on the first.
	exec(t, s, `INSERT INTO problem (id, platform_id, pid, title, diff_level) VALUES (1, 'codeforces', '4A', 'Watermelon', 2)`)
	exec(t, s, `INSERT INTO problem (id, platform_id, pid, title, diff_level) VALUES (2, 'codeforces', '4B', 'Before an Exam', 2)`)
	exec(t, s, `INSERT INTO problem (id, platform_id, pid, title, diff_level) VALUES (3, 'codeforces', '4C', 'Registration', 2)`)
	for _, x := range []struct {
		id    int64
		at    int64
		verts []string
	}{
		{1, 100, []string{"WA", "WA", "AC"}},
		{2, 200, []string{"WA", "WA", "WA", "AC"}},
		{3, 300, []string{"AC"}},
	} {
		for i, v := range x.verts {
			exec(t, s, `INSERT INTO submission (platform_id, problem_id, submitted_at, verdict, source) VALUES ('codeforces', ?, ?, ?, 'api')`,
				x.id, x.at+int64(i), v)
		}
	}
	rows, err := s.Problems(Filter{})
	if err != nil {
		t.Fatal(err)
	}
	byID := map[int64]Row{}
	for _, r := range rows {
		byID[r.ID] = r
	}
	// Two rejections is a solve that took a second look; three is a struggle.
	if byID[1].Pending || byID[1].Status != "ac" || byID[1].FailedBeforeAC != 2 {
		t.Errorf("two rejections: pending %v status %q before %d", byID[1].Pending, byID[1].Status, byID[1].FailedBeforeAC)
	}
	if !byID[2].Pending || byID[2].Status != "ac" || byID[2].FailedBeforeAC != 3 {
		t.Errorf("three rejections: pending %v status %q before %d", byID[2].Pending, byID[2].Status, byID[2].FailedBeforeAC)
	}
	if byID[3].Pending || byID[3].FailedBeforeAC != 0 {
		t.Errorf("a first-try pass waits for a review: %v, before %d", byID[3].Pending, byID[3].FailedBeforeAC)
	}
	// Only a pass that was explained enters the queue, struggle or not.
	if _, _, err := s.SyncTasks(day0); err != nil {
		t.Fatal(err)
	}
	if ts := tasks(t, s); len(ts) != 0 {
		t.Errorf("the queue holds %v, and nobody has explained anything", ts)
	}
	if _, err := s.SaveReview(2, ReviewInput{Causes: []string{"wrong_idea"}}, day0.Unix()); err != nil {
		t.Fatal(err)
	}
	if ts := tasks(t, s); len(ts) != 1 || ts[2] == 0 {
		t.Errorf("an explained struggled pass is not queued: %v", ts)
	}
}

func TestTheQueueDropsProblemsThatWereNeverAccepted(t *testing.T) {
	// A database written by the older rule: a problem with a WA and a cause,
	// no AC, was queued. It leaves now, and its answers stay.
	s, _ := open(t)
	exec(t, s, `INSERT INTO problem (id, platform_id, pid, title) VALUES (1, 'atcoder', 'abc350_d', 'New Friends')`)
	exec(t, s, `INSERT INTO submission (platform_id, problem_id, submitted_at, verdict, source) VALUES ('atcoder', 1, 100, 'WA', 'api')`)
	exec(t, s, `INSERT INTO review (problem_id, notes, updated_at) VALUES (1, 'greedy fails', 100)`)
	exec(t, s, `INSERT INTO review_cause VALUES (1, 'wrong_idea')`)
	exec(t, s, `INSERT INTO review_task (problem_id, due_at, interval_d, added_at) VALUES (1, ?, 1, ?)`, DueAt(day0, 1), day0.Unix())
	exec(t, s, `INSERT INTO review_log (problem_id, at, grade, interval_d) VALUES (1, ?, 'remembered', 2)`, day0.Unix())

	if _, _, err := s.SyncTasks(day0); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Task(1); !errors.Is(err, ErrNotFound) {
		t.Errorf("a problem that was never accepted is still queued: %v", err)
	}
	var n int
	if err := s.db.QueryRow("SELECT count(*) FROM review_log WHERE problem_id = 1").Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Error("the answers went with the task")
	}
	// It still waits for nothing: the cause explains it.
	rows, _ := s.Problems(Filter{Status: FilterPending})
	if len(rows) != 0 {
		t.Errorf("待复盘 %v", ids(rows))
	}
}
