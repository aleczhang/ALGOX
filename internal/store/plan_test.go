package store

import (
	"strconv"
	"testing"
	"time"
)

// planFixture is one planned problem and one that was planned and then
// attempted, so the tests can tell "planned" from what a submission says.
func planFixture(t *testing.T) (*Store, int64, int64) {
	t.Helper()
	s, _ := open(t)
	planned, err := s.SetPlan("atcoder", []PlanIn{
		{PID: "abc350_d", Title: "New Friends", DiffRaw: "735", DiffLevel: 3, Tags: []string{"union find"},
			Contest: &ContestIn{RemoteID: "abc350", Title: "AtCoder Beginner Contest 350"}},
	}, 5000)
	if err != nil {
		t.Fatal(err)
	}
	run, err := s.BeginImport("manual", "codeforces", nil, 1)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.FinishImport(run, Batch{
		Problems:    []ProblemIn{{PID: "4A", Title: "Watermelon"}},
		Submissions: []SubmissionIn{{PID: "4A", SubmittedAt: 100, Verdict: "AC", Source: "manual"}},
	}, 2); err != nil {
		t.Fatal(err)
	}
	attempted, err := s.ProblemID("codeforces", "4A")
	if err != nil {
		t.Fatal(err)
	}
	return s, planned[0].ID, attempted
}

func TestPlannedProblemIsNotWaitingForReview(t *testing.T) {
	s, id, _ := planFixture(t)
	rs, err := s.Problems(Filter{})
	if err != nil {
		t.Fatal(err)
	}
	var planned *Row
	for i := range rs {
		if rs[i].ID == id {
			planned = &rs[i]
		}
	}
	if planned == nil {
		t.Fatal("the planned problem is not in the list")
	}
	if planned.Status != Planned || planned.Pending {
		t.Errorf("status %q pending %v, want planned and not pending", planned.Status, planned.Pending)
	}
	if planned.Attempts != 0 || planned.LastAt != nil {
		t.Errorf("attempts %d last %v, want none", planned.Attempts, planned.LastAt)
	}
	d, err := s.Problem(id)
	if err != nil {
		t.Fatal(err)
	}
	if d.Title != "New Friends" || d.DiffLevel != 3 || len(d.Tags) != 1 || d.Contest == nil {
		t.Errorf("the catalogue's facts are missing: %+v", d.Row)
	}

	// It is its own filter, and it is not in the review queue or its count.
	only, err := s.Problems(Filter{Status: Planned})
	if err != nil {
		t.Fatal(err)
	}
	if len(only) != 1 || only[0].ID != id {
		t.Errorf("status=planned: %+v", only)
	}
	if _, _, err := s.SyncTasks(time.Unix(10, 0)); err != nil {
		t.Fatal(err)
	}
	if n := count(t, s, "SELECT count(*) FROM review_task WHERE problem_id = "+strconv.FormatInt(id, 10)); n != 0 {
		t.Errorf("a planned problem joined the review queue")
	}
}

func TestPlanCountsLeaveWorkNotStartedOut(t *testing.T) {
	s, _, _ := planFixture(t)
	o, err := s.Overview(10)
	if err != nil {
		t.Fatal(err)
	}
	if o.Total != 1 || o.Planned != 1 {
		t.Errorf("overview: total %d planned %d, want 1 and 1", o.Total, o.Planned)
	}
	st, err := s.Stats(time.Unix(10, 0))
	if err != nil {
		t.Fatal(err)
	}
	if st.Problems != 1 || st.Accepted != 1 {
		t.Errorf("stats: problems %d accepted %d, want 1 and 1", st.Problems, st.Accepted)
	}
}

func TestPlanGraduatesAtTheFirstSubmission(t *testing.T) {
	s, id, _ := planFixture(t)
	run, err := s.BeginImport("sync", "atcoder", nil, 10)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.FinishImport(run, Batch{
		Submissions: []SubmissionIn{{PID: "abc350_d", SubmittedAt: 400, Verdict: "WA", Source: "api"}},
	}, 11); err != nil {
		t.Fatal(err)
	}
	d, err := s.Problem(id)
	if err != nil {
		t.Fatal(err)
	}
	if d.Status != "failed" || !d.Pending {
		t.Errorf("after a WA: status %q pending %v, want failed and pending", d.Status, d.Pending)
	}
	if n := count(t, s, "SELECT count(*) FROM problem WHERE planned_at IS NOT NULL"); n != 0 {
		t.Errorf("%d problems still marked planned", n)
	}
}

func TestRemovePlanDeletesWhatWasOnlyPlanned(t *testing.T) {
	s, id, attempted := planFixture(t)
	if err := s.RemovePlan(id); err != nil {
		t.Fatal(err)
	}
	if n := count(t, s, "SELECT count(*) FROM problem WHERE id = "+strconv.FormatInt(id, 10)); n != 0 {
		t.Error("the planned problem was left behind with nothing pointing at it")
	}
	// Taking an attempted problem out is a mistake, and answers no error but
	// changes nothing either.
	if err := s.RemovePlan(attempted); err != nil {
		t.Fatal(err)
	}
	if n := count(t, s, "SELECT count(*) FROM problem WHERE id = "+strconv.FormatInt(attempted, 10)); n != 1 {
		t.Error("a problem with a submission was deleted")
	}
	// Nor is removing one twice.
	if err := s.RemovePlan(attempted); err != nil {
		t.Fatal(err)
	}
}

func TestSetPlanIsIdempotent(t *testing.T) {
	s, _ := open(t)
	in := []PlanIn{{PID: "P3372", Title: "线段树 1", DiffLevel: 4}}
	first, err := s.SetPlan("luogu", in, 1)
	if err != nil {
		t.Fatal(err)
	}
	again, err := s.SetPlan("luogu", []PlanIn{{PID: "P3372", Title: "线段树 1"}}, 2)
	if err != nil {
		t.Fatal(err)
	}
	if first[0].Already || !again[0].Already || first[0].ID != again[0].ID {
		t.Errorf("first %+v, again %+v", first[0], again[0])
	}
	// The second add kept the level the first one knew and the plan's time.
	d, err := s.Problem(first[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	if d.DiffLevel != 4 {
		t.Errorf("level %d, want the 4 the first add knew", d.DiffLevel)
	}
	if n := count(t, s, "SELECT count(*) FROM problem WHERE platform_id = 'luogu'"); n != 1 {
		t.Errorf("%d problems, want 1", n)
	}
}

func TestPlanRefusesWhatItCannotDo(t *testing.T) {
	s, _ := open(t)
	if _, err := s.SetPlan("nope", []PlanIn{{PID: "x"}}, 1); err == nil {
		t.Error("an unknown platform was accepted")
	}
	if _, err := s.SetPlan("luogu", []PlanIn{{PID: "  "}}, 1); err == nil {
		t.Error("an empty problem id was accepted")
	}
	if err := s.RemovePlan(999); err != ErrNotFound {
		t.Errorf("removing a problem that isn't there: %v, want ErrNotFound", err)
	}
}

func TestPlanGapsAreTheProblemsWithoutATitle(t *testing.T) {
	s, _, _ := planFixture(t)                                                     // its planned problem has a title, so it is no gap
	planned, err := s.SetPlan("luogu", []PlanIn{{PID: "P4568", DiffLevel: 6}}, 1) // the catalogue was never read
	if err != nil {
		t.Fatal(err)
	}
	gaps, err := s.PlanGaps()
	if err != nil {
		t.Fatal(err)
	}
	if len(gaps) != 1 || gaps[0].ID != planned[0].ID || gaps[0].Platform != "luogu" || gaps[0].PID != "P4568" {
		t.Fatalf("gaps: %+v", gaps)
	}
	// Reading the catalogue closes the gap.
	if _, err := s.RefreshProblem(planned[0].ID, PlanIn{PID: "P4568", Title: "飞行路线", DiffLevel: 6}); err != nil {
		t.Fatal(err)
	}
	if gaps, err = s.PlanGaps(); err != nil || len(gaps) != 0 {
		t.Errorf("after a refresh: %+v %v", gaps, err)
	}
	// A planned problem with an unknown difficulty is not a gap: that is a fact
	// about the problem, not an unread catalogue.
	if _, err := s.SetPlan("atcoder", []PlanIn{{PID: "dp_z", Title: "TDPC Z"}}, 1); err != nil {
		t.Fatal(err)
	}
	if gaps, err = s.PlanGaps(); err != nil || len(gaps) != 0 {
		t.Errorf("after an unrated plan problem: %+v %v", gaps, err)
	}
}

func TestRefreshProblemWritesWhatTheCatalogueSays(t *testing.T) {
	s, id, _ := planFixture(t)
	d, err := s.RefreshProblem(id, PlanIn{
		PID: "abc350_d", Title: "New Friends (re-read)", URL: "https://atcoder.jp/contests/abc350/tasks/abc350_d",
		DiffRaw: "780", DiffLevel: 3, Tags: []string{"dsu"},
		Contest: &ContestIn{RemoteID: "abc350", Title: "AtCoder Beginner Contest 350 (re-read)"},
	})
	if err != nil {
		t.Fatal(err)
	}
	// The catalogue wins, even over a value that was already there.
	if d.Title != "New Friends (re-read)" || d.DiffRaw != "780" || d.DiffLevel != 3 {
		t.Errorf("refreshed: %q %q %d", d.Title, d.DiffRaw, d.DiffLevel)
	}
	if d.Contest == nil || d.Contest.Title != "AtCoder Beginner Contest 350 (re-read)" {
		t.Errorf("contest: %+v", d.Contest)
	}
	tags := map[string]bool{}
	for _, name := range d.Tags {
		tags[name] = true
	}
	if !tags["union find"] || !tags["dsu"] {
		t.Errorf("tags: %v, want the old one kept and the new one added", d.Tags)
	}
	// Nothing else about the problem moved: it is still planned, and unread
	// fields stayed as they were.
	if d.Status != Planned || d.Pending {
		t.Errorf("status %q pending %v", d.Status, d.Pending)
	}
	if d.Title == "" || d.URL == "" {
		t.Errorf("a refresh erased a field the catalogue did not mention: %+v", d.Row)
	}
	// A catalogue that knows nothing writes nothing.
	before, _ := s.Problem(id)
	again, err := s.RefreshProblem(id, PlanIn{PID: "abc350_d"})
	if err != nil {
		t.Fatal(err)
	}
	if again.Title != before.Title || again.DiffRaw != before.DiffRaw || again.DiffLevel != before.DiffLevel {
		t.Errorf("an empty refresh changed the problem: %+v", again.Row)
	}
	if err := s.RemovePlan(999); err != ErrNotFound {
		t.Errorf("removing a missing problem: %v", err)
	}
	if _, err := s.RefreshProblem(999, PlanIn{PID: "x"}); err != ErrNotFound {
		t.Errorf("refreshing a missing problem: %v, want ErrNotFound", err)
	}
}
