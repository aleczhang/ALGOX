package store

import (
	"time"
)

// The review queue's schedule (docs/product/p1.md): a simplified SM-2 with
// three answers, intervals that double (or grow by half), and a problem
// that reaches 60 days leaving the queue as mastered.

// Grade is an answer to a problem recalled or not.
type Grade string

const (
	Forgot     Grade = "forgot"     // no idea: back to tomorrow
	Hard       Grade = "hard"       // it took work: half again
	Remembered Grade = "remembered" // easy: double
	// Mastered is the answer that took a problem past the queue's end; it
	// is written to the log, never given.
	Mastered Grade = "mastered"
)

// Grades are the answers a student may give.
var Grades = []Grade{Forgot, Hard, Remembered}

// IntervalLimit is the longest interval; reaching it ends the queue's
// work on a problem.
const IntervalLimit = 60

// Schedule is where a problem stands in the queue.
type Schedule struct {
	IntervalD int // days until the next review, 1 to IntervalLimit
	Reps      int // answers in a row that weren't Forgotten
	Lapses    int // how often Forgotten
}

// NewSchedule is a problem that just entered the queue: it comes back
// tomorrow.
func NewSchedule() Schedule { return Schedule{IntervalD: 1} }

// Next is the schedule after an answer. mastered says the interval reached
// its limit, so the problem leaves the queue.
func Next(s Schedule, g Grade) (next Schedule, mastered bool) {
	next = s
	if next.IntervalD < 1 {
		next.IntervalD = 1
	}
	switch g {
	case Forgot:
		next.IntervalD = 1
		next.Reps = 0
		next.Lapses++
	case Hard:
		// Half again, but always at least a day more.
		grown := (next.IntervalD*3 + 1) / 2
		if grown < next.IntervalD+1 {
			grown = next.IntervalD + 1
		}
		next.IntervalD = grown
		next.Reps++
	case Remembered:
		next.IntervalD = next.IntervalD * 2
		next.Reps++
	default:
		return s, false
	}
	if next.IntervalD >= IntervalLimit {
		next.IntervalD = IntervalLimit
		return next, true
	}
	return next, false
}

// DayStart is the Unix second of the day's start in local time: reviews
// fall due at the start of a day, so when the app is opened doesn't move
// them.
func DayStart(t time.Time) int64 {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, t.Location()).Unix()
}

// DueAt is when a review interval ends: the start of the day interval days
// from now.
func DueAt(now time.Time, intervalD int) int64 {
	if intervalD < 1 {
		intervalD = 1
	}
	y, m, d := now.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, now.Location()).AddDate(0, 0, intervalD).Unix()
}
