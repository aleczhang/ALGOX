package store

import "testing"

func TestParseLink(t *testing.T) {
	s, _ := open(t)
	cases := []struct {
		url  string
		want Link
	}{
		{"https://codeforces.com/problemset/problem/1999/c", Link{"codeforces", "1999C"}},
		{"https://codeforces.com/contest/1999/problem/C", Link{"codeforces", "1999C"}},
		{"https://codeforces.com/contest/1000/A1", Link{"codeforces", "1000A1"}},
		{"https://atcoder.jp/contests/abc350/tasks/abc350_d", Link{"atcoder", "abc350_d"}},
		{"https://www.luogu.com.cn/problem/p3372", Link{"luogu", "P3372"}},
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
		"https://oj.example.com/problem/1003"} {
		got, err := s.ParseLink(url)
		if got != nil || err != nil {
			t.Errorf("%q: %+v, %v; want nil, nil", url, got, err)
		}
	}
}
