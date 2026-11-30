package store

import "testing"

func TestParseLink(t *testing.T) {
	s, _ := open(t)
	if _, err := s.AddPlatform("XX OJ", "", "https://oj.example.com/"); err != nil {
		t.Fatal(err)
	}
	// A second one whose address is a prefix of nothing and sits under the
	// first, to check that the more specific base_url is the one that wins.
	if _, err := s.AddPlatform("XX OJ inner", "", "https://oj.example.com/inner"); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		url  string
		want Link
	}{
		{"https://codeforces.com/problemset/problem/1999/c", Link{"codeforces", "1999C"}},
		{"https://codeforces.com/contest/1999/problem/C", Link{"codeforces", "1999C"}},
		{"https://codeforces.com/contest/1000/A1", Link{"codeforces", "1000A1"}},
		{"https://atcoder.jp/contests/abc350/tasks/abc350_d", Link{"atcoder", "abc350_d"}},
		{"https://www.luogu.com.cn/problem/p3372", Link{"luogu", "P3372"}},
		{"https://oj.example.com/problem/1003", Link{"custom-1", "1003"}},
		{"https://oj.example.com/p/1003?contest=7", Link{"custom-1", "1003"}},
		{"https://oj.example.com/inner/problem/9", Link{"custom-2", "9"}},
		{"https://oj.example.com/inner/p/9", Link{"custom-2", "9"}},
	}
	for _, c := range cases {
		got, err := s.ParseLink(c.url)
		if err != nil {
			t.Fatalf("%s: %v", c.url, err)
		}
		if got == nil || *got != c.want {
			t.Errorf("%s: %+v, want %+v", c.url, got, c.want)
		}
	}
	// An address no platform claims is answered as none, not as an error.
	for _, url := range []string{"", "  ", "https://example.com/problem/1", "https://codeforces.com/blog/entry/1",
		// a /p/ that is not the first thing after the base_url
		"https://oj.example.com/contest/p/7"} {
		got, err := s.ParseLink(url)
		if got != nil || err != nil {
			t.Errorf("%q: %+v, %v; want nil, nil", url, got, err)
		}
	}
}
