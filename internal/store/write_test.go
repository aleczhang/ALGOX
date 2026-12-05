package store

import (
	"errors"
	"reflect"
	"strings"
	"testing"
)

func ptr[T any](v T) *T { return &v }

func TestSaveReview(t *testing.T) {
	s := fixture(t)
	d, err := s.SaveReview(1, ReviewInput{Status: ptr("ac_editorial"), UsedEditorial: true, Minutes: ptr[int64](25),
		Notes: "parity", Causes: []string{"misread", "edge_case"}}, 500)
	if err != nil {
		t.Fatal(err)
	}
	if d.Status != "ac_editorial" || d.Pending || *d.Review.UpdatedAt != 500 ||
		!reflect.DeepEqual(d.Review.Causes, []string{"edge_case", "misread"}) {
		t.Errorf("after save: %+v", d)
	}
	// Saving again replaces the causes and gives the status back to the submissions.
	d, _ = s.SaveReview(1, ReviewInput{Causes: []string{"overflow"}}, 600)
	if d.Status != "ac" || !reflect.DeepEqual(d.Review.Causes, []string{"overflow"}) || d.Review.Notes != "" {
		t.Errorf("after second save: %+v", d)
	}

	for _, in := range []ReviewInput{{Status: ptr("done")}, {Causes: []string{"tired"}}, {Minutes: ptr[int64](-1)}} {
		if _, err := s.SaveReview(1, in, 0); err == nil {
			t.Errorf("accepted %+v", in)
		}
	}
	if _, err := s.SaveReview(99, ReviewInput{}, 0); !errors.Is(err, ErrNotFound) {
		t.Errorf("missing problem: %v", err)
	}
}

func TestSetAccountNewHandleIsNewAccount(t *testing.T) {
	s, _ := open(t)
	a, err := s.SetAccount("codeforces", "alice")
	if err != nil {
		t.Fatal(err)
	}
	again, _ := s.SetAccount("codeforces", " alice ")
	b, _ := s.SetAccount("codeforces", "bob")
	if a != again || a == b {
		t.Errorf("ids %d %d %d", a, again, b)
	}
	if _, err := s.SetAccount("nope", "x"); err == nil {
		t.Error("account on a missing platform")
	}
}

// syncBatch is one Codeforces page: problem 4A in contest 4 and two
// submissions on it.
func syncBatch() Batch {
	return Batch{
		Problems: []ProblemIn{{PID: "4A", Title: "Watermelon", DiffRaw: "800", DiffLevel: 1, Tags: []string{"math"},
			Contest: &ContestIn{RemoteID: "4", Title: "Round 4"}}},
		Submissions: []SubmissionIn{
			{PID: "4A", RemoteID: ptr("10"), SubmittedAt: 100, Verdict: "WA", VerdictRaw: "WRONG_ANSWER", Source: "api"},
			{PID: "4A", RemoteID: ptr("11"), SubmittedAt: 200, Verdict: "AC", VerdictRaw: "OK", Source: "api"},
		},
		Cursor: ptr("11"),
	}
}

func sync(t *testing.T, s *Store, acct int64, b Batch, now int64) *ImportResult {
	t.Helper()
	run, err := s.BeginImport("sync", "codeforces", &acct, now)
	if err != nil {
		t.Fatal(err)
	}
	res, err := s.FinishImport(run, b, now+1)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func TestSyncThenResyncKeepsReview(t *testing.T) {
	s, _ := open(t)
	acct, _ := s.SetAccount("codeforces", "alice")
	res := sync(t, s, acct, syncBatch(), 1000)
	if res.Run.Result != "ok" || res.Run.Fetched != 2 || res.Run.Added != 2 || res.AddedProblems != 1 || *res.Run.FinishedAt != 1001 {
		t.Fatalf("first sync: %+v", res)
	}
	rows, _ := s.Problems(Filter{})
	id := rows[0].ID
	if _, err := s.SaveReview(id, ReviewInput{Notes: "mine", Causes: []string{"misread"}}, 1100); err != nil {
		t.Fatal(err)
	}

	// The same page again, with a new title and one new submission.
	b := syncBatch()
	b.Problems[0].Title = "Watermelon!"
	b.Problems[0].DiffRaw = "" // empty: keep what is stored
	b.Problems[0].Tags = []string{"brute force"}
	b.Submissions = append(b.Submissions, SubmissionIn{PID: "4A", RemoteID: ptr("12"), SubmittedAt: 300, Verdict: "TLE", Source: "api"})
	b.Cursor = ptr("12")
	res = sync(t, s, acct, b, 2000)
	if res.Run.Fetched != 3 || res.Run.Added != 1 || res.AddedProblems != 0 {
		t.Errorf("second sync: %+v", res)
	}

	d, _ := s.Problem(id)
	if d.Title != "Watermelon!" || d.DiffRaw != "800" || !reflect.DeepEqual(d.Tags, []string{"brute force", "math"}) ||
		d.Contest == nil || d.Contest.Title != "Round 4" || len(d.Submissions) != 3 || d.Submissions[0].AccountID == nil {
		t.Errorf("problem after resync: %+v", d)
	}
	if d.Review.Notes != "mine" || !reflect.DeepEqual(d.Review.Causes, []string{"misread"}) {
		t.Errorf("resync changed the review: %+v", d.Review)
	}
	as, _ := s.Accounts()
	if as[0].Cursor != "12" || *as[0].SyncedAt != 2001 {
		t.Errorf("account: %+v", as[0])
	}
}

func TestATitleIsNeverReplacedByItsProblemId(t *testing.T) {
	s, _ := open(t)
	acct, _ := s.SetAccount("codeforces", "alice")
	sync(t, s, acct, syncBatch(), 1000) // stores "Watermelon"

	// A sync that loaded no catalogue knows only the id, and AtCoder's batch
	// then names the problem by it. That is not a new title: rewriting it
	// would turn "Watermelon" into "4A" on every sync of a recent submission.
	b := syncBatch()
	b.Problems[0].Title = "4A"
	b.Cursor = ptr("11")
	if res := sync(t, s, acct, b, 2000); res.AddedProblems != 0 {
		t.Fatalf("second sync: %+v", res)
	}
	d, _ := s.Problem(1)
	if d.Title != "Watermelon" {
		t.Errorf("the id was written over the title: %q", d.Title)
	}

	// A batch that does know the name still writes it.
	b.Problems[0].Title = "Watermelon (re-read)"
	sync(t, s, acct, b, 3000)
	if d, _ = s.Problem(1); d.Title != "Watermelon (re-read)" {
		t.Errorf("a real title was ignored: %q", d.Title)
	}
}

func TestManualTwiceAddsOnce(t *testing.T) {
	s, _ := open(t)
	b := Batch{
		Problems: []ProblemIn{{PID: "P1003", Title: "最短路计数"}},
		Submissions: []SubmissionIn{
			{PID: "P1003", SubmittedAt: 100, Verdict: "WA", Source: "manual"},
			{PID: "P1003", SubmittedAt: 200, Verdict: "AC", Source: "manual"},
		},
	}
	for i, want := range []int{2, 0} {
		run, _ := s.BeginImport("manual", "luogu", nil, 10)
		res, err := s.FinishImport(run, b, 11)
		if err != nil {
			t.Fatal(err)
		}
		if res.Run.Added != want {
			t.Errorf("add %d: added %d, want %d", i+1, res.Run.Added, want)
		}
	}
	rows, _ := s.Problems(Filter{})
	if len(rows) != 1 || rows[0].Title != "最短路计数" || rows[0].Attempts != 2 {
		t.Errorf("rows: %+v", rows)
	}
}

func TestManualOnExistingProblemAddsSubmissionOnly(t *testing.T) {
	s := fixture(t)
	run, _ := s.BeginImport("manual", "codeforces", nil, 10)
	res, err := s.FinishImport(run, Batch{
		Problems:    []ProblemIn{{PID: "4A", Title: "typed by hand", URL: "https://x"}},
		Submissions: []SubmissionIn{{PID: "4A", SubmittedAt: 900, Verdict: "AC", Code: "int main(){}", Source: "manual"}},
	}, 11)
	if err != nil {
		t.Fatal(err)
	}
	d, _ := s.Problem(1)
	if res.AddedProblems != 0 || res.Run.Added != 1 || d.Title != "Watermelon" || d.URL != "" || len(d.Submissions) != 3 ||
		d.Submissions[0].Code != "int main(){}" {
		t.Errorf("manual add: %+v %+v", res, d)
	}
}

func TestBadBatchFailsTheRunAndWritesNothing(t *testing.T) {
	cases := map[string]SubmissionIn{
		"no submission time": {PID: "4A", Verdict: "AC", Source: "api"},
		"unknown verdict":    {PID: "4A", SubmittedAt: 1, Verdict: "OK", Source: "api"},
		"unknown source":     {PID: "4A", SubmittedAt: 1, Verdict: "AC", Source: "web"},
		"no problem 9Z":      {PID: "9Z", SubmittedAt: 1, Verdict: "AC", Source: "api"},
	}
	for want, bad := range cases {
		s, _ := open(t)
		b := syncBatch()
		b.Submissions = append(b.Submissions, bad)
		run, _ := s.BeginImport("sync", "codeforces", nil, 10)
		_, err := s.FinishImport(run, b, 11)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: err %v", want, err)
			continue
		}
		if n := count(t, s, "SELECT count(*) FROM problem") + count(t, s, "SELECT count(*) FROM submission"); n != 0 {
			t.Errorf("%s: wrote %d rows", want, n)
		}
		im, _ := s.Imports()
		if im[0].Result != "failed" || !strings.Contains(im[0].Error, want) {
			t.Errorf("%s: run %+v", want, im[0])
		}
	}
}

func TestImportRunLifecycle(t *testing.T) {
	s, _ := open(t)
	acct, _ := s.SetAccount("codeforces", "alice")
	if _, err := s.BeginImport("seed", "codeforces", nil, 0); err == nil {
		t.Error("unknown kind accepted")
	}
	if _, err := s.BeginImport("sync", "atcoder", &acct, 0); err == nil {
		t.Error("an account on another platform accepted")
	}
	run, _ := s.BeginImport("sync", "codeforces", &acct, 10)
	if err := s.FailImport(run, "Call limit exceeded", 12); err != nil {
		t.Fatal(err)
	}
	if err := s.FailImport(run, "again", 13); err == nil {
		t.Error("failed a finished import")
	}
	if _, err := s.FinishImport(run, Batch{}, 14); err == nil {
		t.Error("finished a failed import")
	}
	as, _ := s.Accounts()
	if as[0].SyncedAt != nil || as[0].Last.Error != "Call limit exceeded" {
		t.Errorf("account after a failed sync: %+v", as[0])
	}
}

func TestResyncTakesNewVerdictOfSyncedOnly(t *testing.T) {
	s, _ := open(t)
	acct, _ := s.SetAccount("codeforces", "alice")
	sync(t, s, acct, syncBatch(), 1000)
	// 50 is taken only from its own first sight: typed in by hand, it is not
	// a synced row, so the sync that sees it again leaves its verdict alone.
	run, _ := s.BeginImport("manual", "codeforces", nil, 1100)
	s.FinishImport(run, Batch{Submissions: []SubmissionIn{{PID: "4A", RemoteID: ptr("50"), SubmittedAt: 150, Verdict: "WA", Source: "manual"}}}, 1101)

	// System tests turned 11 from AC to WA; seen again unchanged, 10 is no update.
	b := syncBatch()
	b.Submissions[1].Verdict, b.Submissions[1].VerdictRaw = "WA", "WRONG_ANSWER"
	b.Submissions = append(b.Submissions, SubmissionIn{PID: "4A", RemoteID: ptr("50"), SubmittedAt: 150, Verdict: "AC", Source: "api"})
	res := sync(t, s, acct, b, 2000)
	if res.Run.Added != 0 || res.UpdatedSubmissions != 1 {
		t.Errorf("resync: %+v", res)
	}
	d, _ := s.Problem(1)
	got := map[string]string{}
	for _, x := range d.Submissions {
		got[*x.RemoteID] = x.Verdict
	}
	if got["11"] != "WA" || got["50"] != "WA" || d.Status != "failed" {
		t.Errorf("verdicts %v, status %s", got, d.Status)
	}
	if at, _ := s.LastSubmittedAt(acct); at != 200 {
		t.Errorf("last submitted at %d", at)
	}
	if k, _ := s.KnownContests("codeforces"); !k["4"] || len(k) != 1 {
		t.Errorf("known contests %v", k)
	}
}
