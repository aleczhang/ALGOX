package store

import (
	"sort"
	"time"
)

// Stats is the statistics page (docs/product/p1.md, 统计看板与热力图): when
// submissions happened, and how problems, results and causes are spread.

// HeatDay is one day of the calendar: its local start and how many
// submissions were made that day.
type HeatDay struct {
	Day    int64 `json:"day"`
	Count  int   `json:"count"`
	Future bool  `json:"future"`
}

// Level is how a difficulty did: how many problems and how many accepted.
type Level struct {
	Level    int `json:"level"`
	Total    int `json:"total"`
	Accepted int `json:"accepted"`
}

// VerdictCount is how often a verdict was given.
type VerdictCount struct {
	Verdict string `json:"verdict"`
	Count   int    `json:"count"`
}

// CauseCount is how often a cause was named in a review.
type CauseCount struct {
	Cause string `json:"cause"`
	Count int    `json:"count"`
}

// Stats are what the statistics page draws.
type Stats struct {
	// Heatmap is HeatWeeks weeks of days, Monday first, ending with the
	// week that holds today.
	Heatmap     []HeatDay       `json:"heatmap"`
	HeatWeeks   int             `json:"heatWeeks"`
	Submissions int             `json:"submissions"` // in the heatmap's days
	Problems    int             `json:"problems"`
	Accepted    int             `json:"accepted"`
	ByPlatform  []PlatformCount `json:"byPlatform"`
	ByLevel     []Level         `json:"byLevel"`
	ByVerdict   []VerdictCount  `json:"byVerdict"`
	ByCause     []CauseCount    `json:"byCause"`
}

// HeatWeeks is how many weeks the calendar shows.
const HeatWeeks = 12

// Stats answers the statistics page as of now.
func (s *Store) Stats(now time.Time) (*Stats, error) {
	st := &Stats{HeatWeeks: HeatWeeks, ByPlatform: []PlatformCount{}, ByLevel: []Level{}}

	// The calendar: from the Monday HeatWeeks-1 weeks before this week's
	// Monday to the Sunday of this week.
	today := DayStart(now)
	todayStart := time.Unix(today, 0).In(now.Location())
	monday := todayStart.AddDate(0, 0, -weekday(todayStart))
	first := monday.AddDate(0, 0, -7*(HeatWeeks-1))
	last := monday.AddDate(0, 0, 6)
	counts := map[int64]int{}
	rows, err := s.db.Query("SELECT submitted_at FROM submission WHERE submitted_at >= ? AND submitted_at <= ?",
		first.Unix(), last.Unix()+86399)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var at int64
		if err := rows.Scan(&at); err != nil {
			rows.Close()
			return nil, err
		}
		counts[DayStart(time.Unix(at, 0).In(now.Location()))]++
		st.Submissions++
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for d := first; !d.After(last); d = d.AddDate(0, 0, 1) {
		st.Heatmap = append(st.Heatmap, HeatDay{Day: d.Unix(), Count: counts[d.Unix()], Future: d.Unix() > today})
	}

	// Problems, accepted ones and where they come from; the same walk as
	// the Overview.
	all, err := s.Problems(Filter{})
	if err != nil {
		return nil, err
	}
	platforms := map[string]*PlatformCount{}
	levels := map[int]*Level{}
	for _, r := range all {
		// A planned problem has had nothing happen to it yet: counting it would
		// pull every pass rate down for work not started.
		if r.Status == Planned {
			continue
		}
		st.Problems++
		p := platforms[r.Platform.ID]
		if p == nil {
			p = &PlatformCount{Platform: r.Platform}
			platforms[r.Platform.ID] = p
		}
		p.Total++
		accepted := r.Status == "ac" || r.Status == "ac_editorial"
		if accepted {
			st.Accepted++
			p.Accepted++
		}
		l := levels[r.DiffLevel]
		if l == nil {
			l = &Level{Level: r.DiffLevel}
			levels[r.DiffLevel] = l
		}
		l.Total++
		if accepted {
			l.Accepted++
		}
	}
	ps, err := s.Platforms()
	if err != nil {
		return nil, err
	}
	for _, p := range ps {
		if c := platforms[p.ID]; c != nil {
			st.ByPlatform = append(st.ByPlatform, *c)
		}
	}
	for l := 1; l <= 8; l++ {
		if c := levels[l]; c != nil {
			st.ByLevel = append(st.ByLevel, *c)
		}
	}
	sort.SliceStable(st.ByLevel, func(i, j int) bool { return st.ByLevel[i].Level < st.ByLevel[j].Level })

	if st.ByVerdict, err = verdictCounts(s); err != nil {
		return nil, err
	}
	if st.ByCause, err = causeCounts(s); err != nil {
		return nil, err
	}
	return st, nil
}

// weekday is days since Monday, 0 to 6.
func weekday(t time.Time) int {
	return (int(t.Weekday()) + 6) % 7
}

func verdictCounts(s *Store) ([]VerdictCount, error) {
	rows, err := s.db.Query("SELECT verdict, count(*) FROM submission GROUP BY verdict")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []VerdictCount{}
	for rows.Next() {
		var v VerdictCount
		if err := rows.Scan(&v.Verdict, &v.Count); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	// In the order the schema lists them, so the page reads steadily.
	order := map[string]int{}
	for i, v := range Verdicts {
		order[v] = i
	}
	sort.SliceStable(out, func(i, j int) bool { return order[out[i].Verdict] < order[out[j].Verdict] })
	return out, nil
}

func causeCounts(s *Store) ([]CauseCount, error) {
	rows, err := s.db.Query("SELECT cause, count(*) FROM review_cause GROUP BY cause")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []CauseCount{}
	for rows.Next() {
		var c CauseCount
		if err := rows.Scan(&c.Cause, &c.Count); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	order := map[string]int{}
	for i, c := range Causes {
		order[c] = i
	}
	sort.SliceStable(out, func(i, j int) bool { return order[out[i].Cause] < order[out[j].Cause] })
	return out, nil
}
