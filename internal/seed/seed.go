// Package seed writes demo data, for trying the pages without syncing a
// real account. It only writes to a folder of its own (by default
// <temp>/algox-demo), never to algox's real data folder, so removing the
// folder's database is the whole clean-up.
package seed

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"algox/internal/store"
)

// DefaultDir is where `algox seed` writes when given no folder.
func DefaultDir() string { return filepath.Join(os.TempDir(), "algox-demo") }

// realDir is algox's data folder when $ALGOX_HOME is unset.
func realDir() string {
	base, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(base, "algox")
}

// checkDir refuses algox's real data folder.
func checkDir(dir string) (string, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	if r := realDir(); r != "" && filepath.Clean(abs) == filepath.Clean(r) {
		return "", fmt.Errorf("%s is algox's real data folder; seed writes demo data elsewhere only", abs)
	}
	return abs, nil
}

// Seed writes the demo data to algox.db in dir, as of now (Unix seconds),
// and answers the database's path. A database that already has problems
// is left alone.
func Seed(dir string, now int64) (string, error) {
	dir, err := checkDir(dir)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	path := filepath.Join(dir, store.FileName)
	s, err := store.Open(path)
	if err != nil {
		return "", err
	}
	defer s.Close()
	rows, err := s.Problems(store.Filter{})
	if err != nil {
		return "", err
	}
	if len(rows) > 0 {
		return "", fmt.Errorf("%s already has %d problems; clear it first with `algox seed --clear`", path, len(rows))
	}
	return path, fill(s, now)
}

// Clear removes algox.db and its WAL, shared-memory and backup files from
// dir, and nothing else.
func Clear(dir string) ([]string, error) {
	dir, err := checkDir(dir)
	if err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var gone []string
	for _, e := range entries {
		n := e.Name()
		if e.IsDir() || !(n == store.FileName || strings.HasPrefix(n, store.FileName+"-") || strings.HasPrefix(n, store.FileName+".bak-")) {
			continue
		}
		p := filepath.Join(dir, n)
		if err := os.Remove(p); err != nil {
			return gone, err
		}
		gone = append(gone, p)
	}
	return gone, nil
}

const day = 86400

// sub is a demo submission: days and hours before now, verdict, raw
// verdict, score and run time.
type sub struct {
	days, hours int64
	v, raw      string
	score       *float64
	ms          int64
	inContest   *bool
	code        string
}

// review is a demo review.
type review struct {
	editorial bool
	causes    []string
	minutes   int64
	notes     string
	code      string
}

// problem is a demo problem with its submissions and its review, if any.
type problem struct {
	in   store.ProblemIn
	subs []sub
	rv   *review
}

func score(v float64) *float64 { return &v }
func yes() *bool               { b := true; return &b }

func cf(pid, title, rating string, level int, tags ...string) store.ProblemIn {
	i := strings.IndexFunc(pid, func(r rune) bool { return r >= 'A' && r <= 'Z' })
	return store.ProblemIn{PID: pid, Title: title, DiffRaw: rating, DiffLevel: level, Tags: tags,
		URL: "https://codeforces.com/problemset/problem/" + pid[:i] + "/" + pid[i:]}
}

func ac(pid, title, diff string, level int, tags ...string) store.ProblemIn {
	return store.ProblemIn{PID: pid, Title: title, DiffRaw: diff, DiffLevel: level, Tags: tags,
		URL: "https://atcoder.jp/contests/" + strings.Split(pid, "_")[0] + "/tasks/" + pid}
}

func lg(pid, title, diff string, level int, tags ...string) store.ProblemIn {
	return store.ProblemIn{PID: pid, Title: title, DiffRaw: diff, DiffLevel: level, Tags: tags,
		URL: "https://www.luogu.com.cn/problem/" + pid}
}

func oj(pid, title string, tags ...string) store.ProblemIn {
	return store.ProblemIn{PID: pid, Title: title, Tags: tags, URL: "https://oj.example.com/p/" + pid}
}

// fill writes the demo data through store's own methods, so it is checked
// as any import is.
func fill(s *store.Store, now int64) error {
	at := func(days, hours int64) int64 { return now - days*day + hours*3600 }
	nextID := 300000000
	batch := func(source string, ps []problem) store.Batch {
		var b store.Batch
		for _, p := range ps {
			b.Problems = append(b.Problems, p.in)
			for _, x := range p.subs {
				in := store.SubmissionIn{PID: p.in.PID, SubmittedAt: at(x.days, x.hours), Verdict: x.v, VerdictRaw: x.raw,
					Score: x.score, Language: "C++17", TimeMS: &x.ms, InContest: x.inContest, Code: x.code, Source: source}
				if source == "api" {
					nextID += 37
					id := fmt.Sprint(nextID)
					in.RemoteID = &id
					b.Cursor = &id
				}
				b.Submissions = append(b.Submissions, in)
			}
		}
		return b
	}
	var reviews []struct {
		platform, pid string
		rv            *review
	}
	run := func(kind, platform string, account *int64, started int64, source string, ps []problem) error {
		id, err := s.BeginImport(kind, platform, account, started)
		if err != nil {
			return err
		}
		if _, err := s.FinishImport(id, batch(source, ps), started+5); err != nil {
			return fmt.Errorf("%s %s: %w", kind, platform, err)
		}
		for _, p := range ps {
			if p.rv != nil {
				reviews = append(reviews, struct {
					platform, pid string
					rv            *review
				}{platform, p.in.PID, p.rv})
			}
		}
		return nil
	}

	cfAcct, err := s.SetAccount("codeforces", "student_cf")
	if err != nil {
		return err
	}
	acAcct, err := s.SetAccount("atcoder", "student_ac")
	if err != nil {
		return err
	}
	custom, err := s.AddPlatform("XX 培训 OJ", "hydro", "https://oj.example.com")
	if err != nil {
		return err
	}

	round := cf("1907D", "Jumping Through Segments", "1400", 3, "binary search", "constructive algorithms")
	round.Contest = &store.ContestIn{RemoteID: "1907", Title: "Codeforces Round 913 (Div. 3)", StartAt: ptr(at(40, 0)), DurationS: ptr(int64(8100))}
	if err := run("sync", "codeforces", &cfAcct, at(30, 0), "api", []problem{
		{cf("4A", "Watermelon", "800", 1, "brute force", "math"),
			[]sub{{days: 60, v: "WA", raw: "WRONG_ANSWER", ms: 15}, {days: 60, hours: 1, v: "AC", raw: "OK", ms: 15}},
			&review{causes: []string{"edge_case"}, minutes: 10, notes: "w = 2 时不能分成两个正偶数，要单独判掉。",
				code: "int w; cin >> w;\ncout << (w > 2 && w % 2 == 0 ? \"YES\" : \"NO\");"}},
		{cf("1A", "Theatre Square", "1000", 2, "math"),
			[]sub{{days: 58, v: "WA", raw: "WRONG_ANSWER", ms: 30}, {days: 58, hours: 1, v: "AC", raw: "OK", ms: 30}},
			&review{causes: []string{"overflow"}, minutes: 15, notes: "n、m 到 1e9，乘积超过 int，要用 long long。"}},
		{cf("1352C", "K-th Not Divisible by n", "1200", 3, "binary search", "math"),
			[]sub{{days: 35, v: "TLE", raw: "TIME_LIMIT_EXCEEDED", ms: 1000}, {days: 35, hours: 1, v: "AC", raw: "OK", ms: 31}}, nil},
		{cf("1520D", "Same Differences", "1200", 3, "data structures", "hashing", "math"),
			[]sub{{days: 20, v: "TLE", raw: "TIME_LIMIT_EXCEEDED", ms: 2000}, {days: 20, hours: 1, v: "TLE", raw: "TIME_LIMIT_EXCEEDED", ms: 2000}}, nil},
		{round, []sub{{days: 40, hours: 1, v: "WA", raw: "WRONG_ANSWER", ms: 62, inContest: yes()}}, nil},
	}); err != nil {
		return err
	}

	failed, err := s.BeginImport("sync", "codeforces", &cfAcct, at(2, 0))
	if err != nil {
		return err
	}
	if err := s.FailImport(failed, "Call limit exceeded", at(2, 0)+1); err != nil {
		return err
	}

	if err := run("sync", "codeforces", &cfAcct, at(0, -2), "api", []problem{
		{cf("1843E", "Tracking Segments", "1600", 3, "binary search", "brute force", "data structures"),
			[]sub{{days: 9, v: "WA", raw: "WRONG_ANSWER", ms: 140}, {days: 9, hours: 1, v: "WA", raw: "WRONG_ANSWER", ms: 156}, {days: 8, v: "AC", raw: "OK", ms: 187}},
			&review{editorial: true, causes: []string{"wrong_idea"}, minutes: 90, notes: "答案对“第几次修改”单调，二分修改次数，再用前缀和检查每个区间。没想到二分答案。"}},
	}); err != nil {
		return err
	}

	abc350 := ac("abc350_d", "New Friends", "735", 3, "union find")
	abc350.Contest = &store.ContestIn{RemoteID: "abc350", Title: "AtCoder Beginner Contest 350", StartAt: ptr(at(12, 0)), DurationS: ptr(int64(6000))}
	if err := run("sync", "atcoder", &acAcct, at(1, -5), "api", []problem{
		{ac("abc086_a", "Product", "-1000", 1), []sub{{days: 50, v: "AC", raw: "AC", ms: 1}}, nil},
		{ac("abc085_c", "Otoshidama", "568", 2),
			[]sub{{days: 30, v: "TLE", raw: "TLE", ms: 2205}, {days: 30, hours: 1, v: "AC", raw: "AC", ms: 6}},
			&review{causes: []string{"complexity"}, minutes: 25, notes: "三重循环 2000³ 超时；枚举两种钞票，第三种直接算出来。"}},
		{ac("dp_a", "Frog 1", "485", 2, "dp"), []sub{{days: 14, v: "AC", raw: "AC", ms: 12}}, nil},
		{ac("dp_d", "Knapsack 1", "1074", 3, "dp"),
			[]sub{{days: 13, v: "WA", raw: "WA", ms: 25}, {days: 13, hours: 1, v: "AC", raw: "AC", ms: 28}},
			&review{causes: []string{"overflow"}, minutes: 20, notes: "价值和到 1e11，dp 数组要用 long long。"}},
		{abc350, []sub{{days: 12, hours: 1, v: "WA", raw: "WA", score: score(0), ms: 80, inContest: yes()}}, nil},
	}); err != nil {
		return err
	}

	for _, p := range []problem{
		{lg("P3372", "【模板】线段树 1", "普及+/提高−", 4, "线段树"),
			[]sub{{days: 7, v: "WA", score: score(70), ms: 420}, {days: 7, hours: 1, v: "AC", score: score(100), ms: 390}},
			&review{causes: []string{"template", "overflow"}, minutes: 60, notes: "懒标记下传漏了左右儿子的长度；区间和要开 long long。"}},
		{lg("P1048", "[NOIP2005 普及组] 采药", "普及−", 2, "动态规划", "背包"), []sub{{days: 25, v: "AC", score: score(100), ms: 20}}, nil},
		{lg("P1219", "[USACO1.5] 八皇后 Checker Challenge", "普及", 3, "搜索", "回溯"), []sub{{days: 3, v: "TLE", score: score(80), ms: 1000}}, nil},
	} {
		if err := run("manual", "luogu", nil, at(p.subs[0].days, p.subs[0].hours), "manual", []problem{p}); err != nil {
			return err
		}
	}

	if err := run("paste", custom.ID, nil, at(4, 0), "paste", []problem{
		{oj("1003", "最短路计数", "最短路"), []sub{{days: 5, v: "WA", raw: "Wrong Answer", score: score(30), ms: 210}},
			&review{causes: []string{"impl_bug"}, minutes: 50, notes: "计数没有取模；dist 相等时要累加，不是覆盖。"}},
		{oj("1021", "区间 DP 入门", "区间 DP"), []sub{{days: 4, v: "WA", raw: "Wrong Answer", score: score(0), ms: 15}}, nil},
	}); err != nil {
		return err
	}

	// Two 入门 problems: the review floor keeps the kind out of the queue. One
	// was failed and forgotten (out at the default floor), one has a cause
	// written down (in at every floor).
	if err := run("manual", "luogu", nil, at(6, 0), "manual", []problem{
		{lg("P1001", "A+B Problem", "入门", 1, "模拟"), []sub{{days: 9, v: "WA", raw: "Unaccepted", score: score(0), ms: 8}}, nil},
		{lg("P1046", "陶陶摘苹果", "入门", 1, "模拟", "枚举"), []sub{{days: 8, v: "WA", raw: "Unaccepted", score: score(0), ms: 6}},
			&review{causes: []string{"edge_case"}, minutes: 12, notes: "等于树高时摘不到，边界没算。"}},
	}); err != nil {
		return err
	}

	// Two problems planned and not attempted: the plan is a state of the
	// problem, so it is set here rather than through an import.
	if _, err := s.SetPlan("atcoder", []store.PlanIn{
		{PID: "abc350_e", Title: "1D Bucket Tool", DiffRaw: "1354", DiffLevel: 4,
			Contest: &store.ContestIn{RemoteID: "abc350", Title: "AtCoder Beginner Contest 350",
				StartAt: ptr(at(12, 0)), DurationS: ptr(int64(6000))}},
	}, at(2, 0)); err != nil {
		return err
	}
	if _, err := s.SetPlan("codeforces", []store.PlanIn{
		{PID: "1907E", Title: "Good Triples", DiffRaw: "1300", DiffLevel: 3,
			Contest: &store.ContestIn{RemoteID: "1907", Title: "Codeforces Round 913 (Div. 3)",
				StartAt: ptr(at(40, 0)), DurationS: ptr(int64(8100))}},
	}, at(1, 0)); err != nil {
		return err
	}
	// One planned under its id: Luogu's page is the only place its title lives,
	// and that needs a cookie. The demo has none, so this is what a gap looks
	// like — and what the refresh button has to say about.
	if _, err := s.SetPlan("luogu", []store.PlanIn{{PID: "P4568", DiffLevel: 6}}, at(3, 0)); err != nil {
		return err
	}

	// The reviews, by the ids the imports gave the problems.
	ids := map[string]int64{}
	rows, err := s.Problems(store.Filter{})
	if err != nil {
		return err
	}
	for _, r := range rows {
		ids[r.Platform.ID+"/"+r.PID] = r.ID
	}
	// Written three days ago, so the problems they explain are already due in
	// the review queue: a demo with an empty queue teaches nothing. A review's
	// time is when it was written, which the queue's schedule starts from.
	old := now - 3*86400
	for _, x := range reviews {
		minutes := x.rv.minutes
		if _, err := s.SaveReview(ids[x.platform+"/"+x.pid], store.ReviewInput{UsedEditorial: x.rv.editorial,
			Minutes: &minutes, Notes: x.rv.notes, Code: x.rv.code, Causes: x.rv.causes}, old); err != nil {
			return fmt.Errorf("review %s %s: %w", x.platform, x.pid, err)
		}
	}
	return nil
}

func ptr[T any](v T) *T { return &v }
