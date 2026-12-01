package store

import (
	"errors"
	"reflect"
	"testing"
)

func TestStatusOf(t *testing.T) {
	str := func(s string) *string { return &s }
	cases := []struct {
		name    string
		f       facts
		status  string
		pending bool
	}{
		{"AC", facts{hasAC: true}, "ac", false},
		{"AC after the editorial", facts{hasAC: true, usedEditorial: true}, "ac_editorial", true},
		{"AC after three rejections", facts{hasAC: true, failedBeforeAC: StruggleAttempts}, "ac", true},
		{"AC after two rejections", facts{hasAC: true, failedBeforeAC: StruggleAttempts - 1}, "ac", false},
		{"a score but no AC", facts{hasScore: true}, "partial", true},
		{"AC beats a score", facts{hasAC: true, hasScore: true}, "ac", false},
		{"nothing", facts{}, "failed", true},
		{"a cause ends the wait", facts{causes: 1}, "failed", false},
		{"the student's status wins", facts{hasAC: true, stored: str("failed")}, "failed", true},
		{"the student's ac never waits", facts{stored: str("ac")}, "ac", false},
	}
	for _, c := range cases {
		st, p := statusOf(c.f)
		if st != c.status || p != c.pending {
			t.Errorf("%s: got %s, %v; want %s, %v", c.name, st, p, c.status, c.pending)
		}
	}
}

// fixture fills a store with three problems:
//
//	1 codeforces 4A  "Watermelon"  tags math, brute force; WA at 100, AC at 200
//	2 atcoder abc350_d "New Friends" WA (score 0) at 300; review with cause wrong_idea
//	3 codeforces 1A  "Theatre_Square" no submissions
//
// and one account (codeforces, alice) with two imports.
func fixture(t *testing.T) *Store {
	s, _ := open(t)
	for _, q := range []string{
		`INSERT INTO contest (id, platform_id, remote_id, title) VALUES (1, 'codeforces', '4', 'Round 4')`,
		`INSERT INTO problem (id, platform_id, pid, title, contest_id, diff_raw, diff_level) VALUES (1, 'codeforces', '4A', 'Watermelon', 1, '800', 1)`,
		`INSERT INTO problem (id, platform_id, pid, title) VALUES (2, 'atcoder', 'abc350_d', 'New Friends')`,
		`INSERT INTO problem (id, platform_id, pid, title) VALUES (3, 'codeforces', '1A', 'Theatre_Square')`,
		`INSERT INTO tag (id, name) VALUES (1, 'math'), (2, 'brute force')`,
		`INSERT INTO problem_tag VALUES (1, 1), (1, 2)`,
		`INSERT INTO account (id, platform_id, handle) VALUES (1, 'codeforces', 'alice')`,
		`INSERT INTO import_run (id, account_id, platform_id, kind, started_at, result) VALUES (1, 1, 'codeforces', 'sync', 10, 'ok')`,
		`INSERT INTO import_run (id, account_id, platform_id, kind, started_at, result, error) VALUES (2, 1, 'codeforces', 'sync', 20, 'failed', 'limit')`,
		`INSERT INTO import_run (id, platform_id, kind, started_at, result) VALUES (3, 'atcoder', 'paste', 15, 'ok')`,
		`INSERT INTO submission (platform_id, remote_id, account_id, problem_id, submitted_at, verdict, source, import_id) VALUES ('codeforces', '1', 1, 1, 100, 'WA', 'api', 1)`,
		`INSERT INTO submission (platform_id, remote_id, account_id, problem_id, submitted_at, verdict, source, import_id, in_contest) VALUES ('codeforces', '2', 1, 1, 200, 'AC', 'api', 1, 1)`,
		`INSERT INTO submission (platform_id, problem_id, submitted_at, verdict, score, source, import_id) VALUES ('atcoder', 2, 300, 'WA', 0, 'paste', 3)`,
		`INSERT INTO review (problem_id, minutes, notes, updated_at) VALUES (2, 40, 'greedy fails', 400)`,
		`INSERT INTO review_cause VALUES (2, 'wrong_idea')`,
	} {
		exec(t, s, q)
	}
	return s
}

func ids(rs []Row) []int64 {
	out := []int64{}
	for _, r := range rs {
		out = append(out, r.ID)
	}
	return out
}

func TestProblemsFilterAndOrder(t *testing.T) {
	s := fixture(t)
	cases := []struct {
		f    Filter
		want []int64
	}{
		{Filter{}, []int64{2, 1, 3}}, // newest submission first, none last
		{Filter{Platform: "codeforces"}, []int64{1, 3}},
		{Filter{Q: "WATER"}, []int64{1}},
		{Filter{Q: "brute"}, []int64{1}},  // a tag
		{Filter{Q: "abc350"}, []int64{2}}, // a pid
		{Filter{Q: "_"}, []int64{2, 3}},   // _ is itself, not any letter
		{Filter{Q: "%"}, []int64{}},
		{Filter{Status: "ac"}, []int64{1}},
		{Filter{Status: "failed"}, []int64{2, 3}},
		{Filter{Status: FilterPending}, []int64{3}}, // 2 has a cause
		// The level filter is a set: any of these levels, and level 0 is the
		// problems no platform rated, which is what 2 and 3 are.
		{Filter{Levels: []int{1}}, []int64{1}},
		{Filter{Levels: []int{0}}, []int64{2, 3}},
		{Filter{Levels: []int{0, 1}}, []int64{2, 1, 3}},
		{Filter{Levels: []int{2, 3}}, []int64{}},
		{Filter{Levels: []int{1}, Platform: "atcoder"}, []int64{}}, // with the other filters
		// Submissions: 1 has two (a WA then an AC), 2 has one, 3 has none.
		{Filter{MinAttempts: 2}, []int64{1}},
		{Filter{MinAttempts: 1}, []int64{2, 1}},
		{Filter{MinAttempts: 3}, []int64{}},
	}
	for _, c := range cases {
		rs, err := s.Problems(c.f)
		if err != nil {
			t.Fatal(err)
		}
		if got := ids(rs); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%+v: got %v, want %v", c.f, got, c.want)
		}
	}
}

func TestProblemsRow(t *testing.T) {
	s := fixture(t)
	rs, _ := s.Problems(Filter{Platform: "codeforces"})
	r := rs[0]
	if r.Platform.Name != "Codeforces" || r.Attempts != 2 || r.LastAt == nil || *r.LastAt != 200 ||
		r.Status != "ac" || r.Reviewed || !reflect.DeepEqual(r.Tags, []string{"brute force", "math"}) {
		t.Errorf("row 1: %+v", r)
	}
	if empty := rs[1]; empty.LastAt != nil || empty.Attempts != 0 || len(empty.Tags) != 0 {
		t.Errorf("row 3: %+v", empty)
	}
}

func TestProblemDetail(t *testing.T) {
	s := fixture(t)
	d, err := s.Problem(1)
	if err != nil {
		t.Fatal(err)
	}
	if d.Contest == nil || d.Contest.RemoteID != "4" {
		t.Errorf("contest: %+v", d.Contest)
	}
	if len(d.Submissions) != 2 || d.Submissions[0].Verdict != "AC" || d.Submissions[0].InContest == nil || !*d.Submissions[0].InContest {
		t.Errorf("submissions: %+v", d.Submissions)
	}
	if d.Review.Status != nil || d.Review.UpdatedAt != nil || len(d.Review.Causes) != 0 {
		t.Errorf("no review yet, got %+v", d.Review)
	}

	d, _ = s.Problem(2)
	if d.Contest != nil || d.Review.Notes != "greedy fails" || *d.Review.Minutes != 40 ||
		!reflect.DeepEqual(d.Review.Causes, []string{"wrong_idea"}) || d.Status != "failed" || d.Pending {
		t.Errorf("problem 2: %+v", d)
	}

	if _, err := s.Problem(99); !errors.Is(err, ErrNotFound) {
		t.Errorf("missing problem: %v", err)
	}
}

func TestAccountsAndImports(t *testing.T) {
	s := fixture(t)
	as, err := s.Accounts()
	if err != nil {
		t.Fatal(err)
	}
	if len(as) != 1 || as[0].Problems != 1 || as[0].Last == nil || as[0].Last.ID != 2 || as[0].Last.Error != "limit" {
		t.Errorf("accounts: %+v", as)
	}
	im, err := s.Imports()
	if err != nil {
		t.Fatal(err)
	}
	if len(im) != 3 || im[0].ID != 2 || im[1].ID != 3 || im[1].Handle != nil || *im[0].Handle != "alice" {
		t.Errorf("imports: %+v", im)
	}
}

func TestOverview(t *testing.T) {
	s := fixture(t)
	// The 30 days before 250 hold the submissions at 100 and 200, not 300.
	o, err := s.Overview(250)
	if err != nil {
		t.Fatal(err)
	}
	if o.Total != 3 || o.Accepted != 1 || o.RecentSubs != 2 || o.PendingCount != 1 || len(o.Accounts) != 1 {
		t.Errorf("overview: %+v", o)
	}
	if len(o.ByPlatform) != 2 || o.ByPlatform[0].Platform.ID != "codeforces" || o.ByPlatform[0].Total != 2 || o.ByPlatform[0].Accepted != 1 {
		t.Errorf("byPlatform: %+v", o.ByPlatform)
	}
}

func TestOverviewShowsEightPending(t *testing.T) {
	s, _ := open(t)
	for i := 0; i < 10; i++ {
		exec(t, s, `INSERT INTO problem (platform_id, pid, title) VALUES ('luogu', ?, 'x')`, "P"+string(rune('0'+i)))
		exec(t, s, `INSERT INTO submission (platform_id, problem_id, submitted_at, verdict, source) VALUES ('luogu', ?, ?, 'WA', 'manual')`, i+1, i)
	}
	o, err := s.Overview(100)
	if err != nil {
		t.Fatal(err)
	}
	if o.PendingCount != 10 || len(o.Pending) != PendingShown || o.Pending[0].ID != 10 {
		t.Errorf("pending %d shown of %d, first %d", len(o.Pending), o.PendingCount, o.Pending[0].ID)
	}
}
