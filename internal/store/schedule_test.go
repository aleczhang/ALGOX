package store

import (
	"testing"
	"time"
)

func TestNext(t *testing.T) {
	cases := []struct {
		name     string
		in       Schedule
		grade    Grade
		want     Schedule
		mastered bool
	}{
		{"first remember", Schedule{IntervalD: 1}, Remembered, Schedule{IntervalD: 2, Reps: 1}, false},
		{"doubling", Schedule{IntervalD: 8, Reps: 3}, Remembered, Schedule{IntervalD: 16, Reps: 4}, false},
		{"32 doubles past the end", Schedule{IntervalD: 32, Reps: 5}, Remembered, Schedule{IntervalD: 60, Reps: 6}, true},
		{"a lapse starts over", Schedule{IntervalD: 16, Reps: 4, Lapses: 1}, Forgot, Schedule{IntervalD: 1, Lapses: 2}, false},
		{"hard grows by half", Schedule{IntervalD: 8, Reps: 3}, Hard, Schedule{IntervalD: 12, Reps: 4}, false},
		{"hard always adds a day", Schedule{IntervalD: 1}, Hard, Schedule{IntervalD: 2, Reps: 1}, false},
		{"hard twice in a row", Schedule{IntervalD: 2, Reps: 1}, Hard, Schedule{IntervalD: 3, Reps: 2}, false},
		{"hard can reach the end", Schedule{IntervalD: 40, Reps: 2}, Hard, Schedule{IntervalD: 60, Reps: 3}, true},
		{"an unknown grade changes nothing", Schedule{IntervalD: 4, Reps: 1}, Mastered, Schedule{IntervalD: 4, Reps: 1}, false},
	}
	for _, c := range cases {
		got, mastered := Next(c.in, c.grade)
		if got != c.want || mastered != c.mastered {
			t.Errorf("%s: got %+v mastered %v; want %+v %v", c.name, got, mastered, c.want, c.mastered)
		}
	}
}

func TestIntervalReachesSixtyAfterSixAnswers(t *testing.T) {
	s := NewSchedule()
	var steps []int
	for i := 0; i < 10; i++ {
		next, mastered := Next(s, Remembered)
		steps = append(steps, next.IntervalD)
		s = next
		if mastered {
			break
		}
	}
	want := []int{2, 4, 8, 16, 32, 60}
	if len(steps) != len(want) {
		t.Fatalf("intervals %v, want %v", steps, want)
	}
	for i := range want {
		if steps[i] != want[i] {
			t.Fatalf("intervals %v, want %v", steps, want)
		}
	}
}

func TestDueAtIsTheStartOfADay(t *testing.T) {
	loc := time.Local
	now := time.Date(2026, 3, 1, 23, 30, 0, 0, loc)
	for interval, want := range map[int]string{1: "2026-03-02", 4: "2026-03-05", 60: "2026-04-30"} {
		got := time.Unix(DueAt(now, interval), 0).In(loc).Format("2006-01-02 15:04")
		if got != want+" 00:00" {
			t.Errorf("interval %d: %s, want %s", interval, got, want)
		}
	}
	// Morning or evening doesn't matter, and a week later the day moves.
	if DueAt(time.Date(2026, 3, 1, 0, 0, 0, 0, loc), 1) != DueAt(now, 1) {
		t.Error("due time moved with the hour")
	}
	if _, ok := DayStart(now), true; ok {
		if time.Unix(DayStart(now), 0).In(loc).Hour() != 0 {
			t.Error("day start is not midnight")
		}
	}
}
