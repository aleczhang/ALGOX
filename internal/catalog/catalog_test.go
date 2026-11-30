package catalog

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// resolve returns a resolver whose AtCoder catalogue is a stub, and how many
// times that stub was asked.
func resolver(t *testing.T, entries map[string]Entry, err error) (*Resolver, *int) {
	t.Helper()
	calls := 0
	r := &Resolver{
		Dir: t.TempDir(),
		Now: func() time.Time { return time.Unix(1000000, 0) },
		Atcoder: func(context.Context) (map[string]Entry, error) {
			calls++
			return entries, err
		},
	}
	return r, &calls
}

var abc350d = Entry{Title: "New Friends", DiffRaw: "735", DiffLevel: 3,
	URL: "https://atcoder.jp/contests/abc350/tasks/abc350_d"}

func TestLookupReadsTheCatalogueOncePerRun(t *testing.T) {
	r, calls := resolver(t, map[string]Entry{"abc350_d": abc350d}, nil)
	for i := 0; i < 3; i++ {
		e, found, err := r.Lookup(context.Background(), "atcoder", "abc350_d")
		if err != nil || !found || e.Title != "New Friends" || e.DiffLevel != 3 {
			t.Fatalf("lookup %d: %+v %v %v", i, e, found, err)
		}
	}
	if *calls != 1 {
		t.Errorf("the catalogue was read %d times, want 1", *calls)
	}
	// A problem the catalogue doesn't have is found=false, not an error.
	if _, found, err := r.Lookup(context.Background(), "atcoder", "abc999_z"); found || err != nil {
		t.Errorf("unknown problem: found %v err %v", found, err)
	}
}

func TestLookupKeepsTheCatalogueForAWeek(t *testing.T) {
	r, _ := resolver(t, map[string]Entry{"abc350_d": abc350d}, nil)
	if _, _, err := r.Lookup(context.Background(), "atcoder", "abc350_d"); err != nil {
		t.Fatal(err)
	}
	// A second resolver reads the file the first one wrote, without fetching.
	next, nextCalls := resolver(t, map[string]Entry{"abc350_d": abc350d}, nil)
	next.Dir = r.Dir
	next.Now = func() time.Time { return time.Unix(1000000, 0).Add(6 * 24 * time.Hour) }
	e, found, err := next.Lookup(context.Background(), "atcoder", "abc350_d")
	if err != nil || !found || e.Title != "New Friends" {
		t.Fatalf("from the kept copy: %+v %v %v", e, found, err)
	}
	if *nextCalls != 0 {
		t.Errorf("a six-day-old copy was fetched again")
	}
	// Older than a week is fetched again.
	late, lateCalls := resolver(t, map[string]Entry{"abc350_d": Entry{Title: "Newer"}}, nil)
	late.Dir = r.Dir
	late.Now = func() time.Time { return time.Unix(1000000, 0).Add(8 * 24 * time.Hour) }
	e, _, err = late.Lookup(context.Background(), "atcoder", "abc350_d")
	if err != nil || *lateCalls != 1 || e.Title != "Newer" {
		t.Errorf("an eight-day-old copy: %+v, %d fetches, %v", e, *lateCalls, err)
	}
}

func TestLookupFallsBackToAStaleCopy(t *testing.T) {
	dir := t.TempDir()
	kept := kept{Fetched: time.Unix(0, 0).Unix(), Entries: map[string]Entry{"abc350_d": abc350d}}
	b, _ := json.Marshal(kept)
	if err := os.WriteFile(filepath.Join(dir, "catalog-atcoder.json"), b, 0o600); err != nil {
		t.Fatal(err)
	}
	r, calls := resolver(t, nil, errors.New("the network is down"))
	r.Dir = dir
	e, found, err := r.Lookup(context.Background(), "atcoder", "abc350_d")
	if err != nil || !found || e.Title != "New Friends" {
		t.Fatalf("stale copy: %+v %v %v", e, found, err)
	}
	if *calls != 1 {
		t.Errorf("%d fetches, want the one that failed", *calls)
	}
	// With nothing kept and the network down, the failure is reported.
	empty, _ := resolver(t, nil, errors.New("the network is down"))
	if _, _, err := empty.Lookup(context.Background(), "atcoder", "abc350_d"); err == nil {
		t.Error("a failed fetch with nothing kept was swallowed")
	}
}

func TestLookupWithoutACatalogueReader(t *testing.T) {
	// No Luogu cookie: a Luogu problem is planned without its title, which is
	// found=false rather than an error.
	r := &Resolver{}
	if _, found, err := r.Lookup(context.Background(), "luogu", "P3372"); found || err != nil {
		t.Errorf("luogu without a reader: found %v err %v", found, err)
	}
	if _, found, err := r.Lookup(context.Background(), "custom-1", "1003"); found || err != nil {
		t.Errorf("a platform with no catalogue: found %v err %v", found, err)
	}
}

func TestURLFromTheId(t *testing.T) {
	cases := map[[2]string]string{
		{"atcoder", "abc350_d"}:      "https://atcoder.jp/contests/abc350/tasks/abc350_d",
		{"codeforces", "1999C"}:      "https://codeforces.com/problemset/problem/1999/C",
		{"luogu", "P3372"}:           "https://www.luogu.com.cn/problem/P3372",
		{"atcoder", "no-underscore"}: "",
		{"custom-1", "1003"}:         "",
	}
	for in, want := range cases {
		if got := URL(in[0], in[1]); got != want {
			t.Errorf("URL(%q, %q) = %q, want %q", in[0], in[1], got, want)
		}
	}
}

func TestAtcoderResourcesComeFromTheKeptCopyOrAFreshRead(t *testing.T) {
	// A catalogue that knows two problems of one contest.
	calls := 0
	full := map[string]Entry{
		"abc350_d": {Title: "New Friends", DiffRaw: "735", DiffLevel: 3,
			Contest: &Contest{RemoteID: "abc350", Title: "ABC 350", Start: 1000, Duration: 6000}},
	}
	r := &Resolver{
		Dir: t.TempDir(),
		Now: func() time.Time { return time.Unix(1000000, 0) },
		Atcoder: func(context.Context) (map[string]Entry, error) {
			calls++
			out := make(map[string]Entry, len(full)) // a fresh map, as the real reader answers
			for id, e := range full {
				out[id] = e
			}
			return out, nil
		},
	}
	res, err := r.AtcoderResources(context.Background(), []string{"abc350_d"}, []string{"abc350"})
	if err != nil {
		t.Fatal(err)
	}
	names, contests, models := res.Problems(), res.Contests(), res.Models()
	if names["abc350_d"].Title != "New Friends" || names["abc350_d"].Contest != "abc350" {
		t.Errorf("names: %+v", names["abc350_d"])
	}
	if contests["abc350"].Title != "ABC 350" || contests["abc350"].Start != 1000 {
		t.Errorf("contests: %+v", contests["abc350"])
	}
	if models["abc350_d"].Difficulty == nil || *models["abc350_d"].Difficulty != 735 {
		t.Errorf("models: %+v", models["abc350_d"])
	}
	if calls != 1 {
		t.Fatalf("%d reads, want 1", calls)
	}
	// Asking for the same ids again reads nothing: the copy is in memory.
	if _, err := r.AtcoderResources(context.Background(), []string{"abc350_d"}, []string{"abc350"}); err != nil || calls != 1 {
		t.Errorf("second ask: %d reads, %v", calls, err)
	}
	// A problem the copy does not have costs one fresh read.
	full["abc360_e"] = Entry{Title: "Random Swaps", DiffRaw: "1249", DiffLevel: 3,
		Contest: &Contest{RemoteID: "abc360", Title: "ABC 360"}}
	res, err = r.AtcoderResources(context.Background(), []string{"abc360_e"}, nil)
	if err != nil || calls != 2 {
		t.Fatalf("after a new problem: %d reads, %v", calls, err)
	}
	if res.Problems()["abc360_e"].Title != "Random Swaps" {
		t.Errorf("the fresh read was not used: %+v", res.Problems()["abc360_e"])
	}
	// And an id it still lacks is not an error: atcoder.Batch falls back to the
	// problem's own id, as it does when Load has nothing.
	if _, err := r.AtcoderResources(context.Background(), []string{"nope_z"}, nil); err != nil {
		t.Errorf("an unknown id: %v", err)
	}
}

func TestAKeptCopyFromBeforeTheTitleFixIsRepairedOnTheWayOut(t *testing.T) {
	dir := t.TempDir()
	now := time.Unix(1000000, 0)
	// A copy on disk written before titles lost their contest index.
	old := map[string]Entry{"abc301_e": {Title: "H. Pac-Takahashi "}}
	b, err := json.Marshal(kept{Fetched: now.Unix(), Entries: old})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "catalog-atcoder.json"), b, 0o600); err != nil {
		t.Fatal(err)
	}
	r := &Resolver{Dir: dir, Now: func() time.Time { return now },
		Atcoder: func(context.Context) (map[string]Entry, error) {
			t.Error("fetched a copy that was still fresh")
			return nil, errors.New("no")
		}}
	e, found, err := r.Lookup(context.Background(), "atcoder", "abc301_e")
	if err != nil || !found {
		t.Fatalf("%v %v", found, err)
	}
	if e.Title != "Pac-Takahashi" {
		t.Errorf("title %q: a stale copy would write its index back on a refresh", e.Title)
	}
}
