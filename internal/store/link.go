package store

import (
	"regexp"
	"strings"
)

// Link is a problem's address read into the platform it is on and the
// problem's id there, as the Import page's manual form needs them.
type Link struct {
	Platform string `json:"platform"`
	PID      string `json:"pid"`
}

// The shapes a built-in platform's problem address takes. Each is the
// page's own URL for a problem, not an API's.
var (
	codeforcesLink = regexp.MustCompile(`(?i)codeforces\.com/(?:problemset/problem|contest)/(\d+)/(?:problem/)?([A-Z]\d?)`)
	atcoderLink    = regexp.MustCompile(`(?i)atcoder\.jp/contests/[^/]+/tasks/([a-z0-9_]+)`)
	luoguLink      = regexp.MustCompile(`(?i)luogu\.com\.cn/problem/([A-Z]+\d+)`)
)

// ParseLink reads a problem's address in a built-in platform's known shape.
// It answers nil, with no error, for an address no platform claims.
func (s *Store) ParseLink(raw string) (*Link, error) {
	return parseBuiltin(strings.TrimSpace(raw)), nil
}

// parseBuiltin reads an address of Codeforces, AtCoder or Luogu.
func parseBuiltin(raw string) *Link {
	if m := codeforcesLink.FindStringSubmatch(raw); m != nil {
		return &Link{Platform: "codeforces", PID: m[1] + strings.ToUpper(m[2])}
	}
	if m := atcoderLink.FindStringSubmatch(raw); m != nil {
		return &Link{Platform: "atcoder", PID: m[1]}
	}
	if m := luoguLink.FindStringSubmatch(raw); m != nil {
		return &Link{Platform: "luogu", PID: strings.ToUpper(m[1])}
	}
	return nil
}
