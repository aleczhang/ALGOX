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
	// customLink is the path a custom platform's problem pages take, right
	// after its base_url: /p/<id>, /problem/<id>. Anchored, so a /p/ further
	// along the address is not this platform's problem id.
	customLink = regexp.MustCompile(`^/p(?:roblem)?/([^/?#]+)`)
)

// ParseLink reads a problem's address: a built-in platform's known shape,
// else a custom platform's base_url and its /p/ or /problem/ path. It answers
// nil, with no error, for an address no platform claims.
func (s *Store) ParseLink(raw string) (*Link, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	if l := parseBuiltin(raw); l != nil {
		return l, nil
	}
	// Longest base_url first: one custom platform's address can be a prefix
	// of another's, and the more specific one is the one that claims it.
	rows, err := s.db.Query(`SELECT id, base_url FROM platform
		WHERE builtin = 0 AND base_url IS NOT NULL AND base_url <> ''
		ORDER BY length(base_url) DESC, rowid`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id, base string
		if err := rows.Scan(&id, &base); err != nil {
			return nil, err
		}
		if !strings.HasPrefix(raw, base) {
			continue
		}
		if m := customLink.FindStringSubmatch(raw[len(base):]); m != nil {
			return &Link{Platform: id, PID: m[1]}, nil
		}
	}
	return nil, rows.Err()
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
