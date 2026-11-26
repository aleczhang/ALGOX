package store

import (
	"testing"
	"time"
)

func TestStats(t *testing.T) {
	s := fixture(t) // problems 1 (CF, AC), 2 (AtCoder, failed, cause), 3 (CF, no submissions)
	// fixture's submissions are at 100, 200 and 300; the calendar only sees
	// what falls inside it, so put two of them in the last weeks too.
	now := time.Date(2026, 5, 6, 12, 0, 0, 0, time.Local) // a Wednesday
	day := func(d int) int64 { return DayStart(now.AddDate(0, 0, -d)) }
	exec(t, s, `INSERT INTO submission (platform_id, problem_id, submitted_at, verdict, score, source) VALUES
		('codeforces', 1, ?, 'TLE', NULL, 'manual'),
		('atcoder', 2, ?, 'WA', 0, 'manual')`, day(0)+3600, day(3)+7200)
	exec(t, s, `UPDATE submission SET submitted_at = ? WHERE id = (SELECT min(id) FROM submission)`, day(40)+60)

	st, err := s.Stats(now)
	if err != nil {
		t.Fatal(err)
	}
	if st.HeatWeeks != HeatWeeks || len(st.Heatmap) != HeatWeeks*7 {
		t.Fatalf("%d weeks, %d days", st.HeatWeeks, len(st.Heatmap))
	}
	// The calendar starts on a Monday and ends on the Sunday of this week.
	first := time.Unix(st.Heatmap[0].Day, 0).In(time.Local)
	if first.Weekday() != time.Monday {
		t.Errorf("first day is %v", first.Weekday())
	}
	last := time.Unix(st.Heatmap[len(st.Heatmap)-1].Day, 0).In(time.Local)
	if last.Weekday() != time.Sunday || last.Before(time.Unix(DayStart(now), 0)) {
		t.Errorf("last day is %v %v", last.Weekday(), last)
	}
	// Today's submissions count, and the days after today are marked future.
	counts := map[int64]int{}
	for _, d := range st.Heatmap {
		if d.Count > 0 {
			counts[d.Day] = d.Count
		}
	}
	if counts[DayStart(now)] != 1 || counts[day(3)] != 1 || counts[day(40)] != 1 {
		t.Errorf("counts %v", counts)
	}
	if st.Submissions != 3 {
		t.Errorf("%d submissions in the calendar, want 3", st.Submissions)
	}
	future := 0
	for _, d := range st.Heatmap {
		if d.Future {
			future++
		}
	}
	if future != 4 { // Thursday to Sunday after a Wednesday
		t.Errorf("%d future days, want 4", future)
	}

	if st.Problems != 3 || st.Accepted != 1 {
		t.Errorf("problems %d accepted %d", st.Problems, st.Accepted)
	}
	if len(st.ByPlatform) != 2 || st.ByPlatform[0].Platform.ID != "codeforces" || st.ByPlatform[0].Total != 2 {
		t.Errorf("by platform %+v", st.ByPlatform)
	}
	// Only problems with a level are listed; problem 1 is level 1.
	if len(st.ByLevel) != 1 || st.ByLevel[0].Level != 1 || st.ByLevel[0].Accepted != 1 {
		t.Errorf("by level %+v", st.ByLevel)
	}
	if len(st.ByVerdict) != 3 || st.ByVerdict[0].Verdict != "AC" {
		t.Errorf("by verdict %+v", st.ByVerdict)
	}
	if len(st.ByCause) != 1 || st.ByCause[0].Cause != "wrong_idea" || st.ByCause[0].Count != 1 {
		t.Errorf("by cause %+v", st.ByCause)
	}
}

func TestHeatmapStartsOnAMonday(t *testing.T) {
	for i := 0; i < 7; i++ {
		now := time.Date(2026, 5, 4+i, 8, 0, 0, 0, time.Local) // Monday + i
		s, _ := open(t)
		st, err := s.Stats(now)
		s.Close()
		if err != nil {
			t.Fatal(err)
		}
		first := time.Unix(st.Heatmap[0].Day, 0).In(time.Local)
		if first.Weekday() != time.Monday {
			t.Errorf("%v: first day %v", now.Weekday(), first.Weekday())
		}
		if n := len(st.Heatmap); n != HeatWeeks*7 {
			t.Errorf("%v: %d days", now.Weekday(), n)
		}
	}
}
