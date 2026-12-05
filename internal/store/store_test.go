package store

import (
	"database/sql"
	"os"
	"path/filepath"
	"testing"
)

func open(t *testing.T) (*Store, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), FileName)
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s, path
}

func exec(t *testing.T, s *Store, q string, args ...any) {
	t.Helper()
	if _, err := s.db.Exec(q, args...); err != nil {
		t.Fatalf("%s: %v", q, err)
	}
}

func count(t *testing.T, s *Store, q string) int {
	t.Helper()
	var n int
	if err := s.db.QueryRow(q).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestOpenMakesTablesAndBuiltins(t *testing.T) {
	s, path := open(t)
	ms, _ := migrations()
	if v, _ := s.Version(); v != len(ms) {
		t.Fatalf("version %d, want %d", v, len(ms))
	}
	if n := count(t, s, "SELECT count(*) FROM platform WHERE builtin = 1"); n != 3 {
		t.Fatalf("%d built-in platforms, want 3", n)
	}
	// Opening again changes nothing and doesn't fail.
	s.Close()
	s2, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s2.Close()
	if n := count(t, s2, "SELECT count(*) FROM platform"); n != 3 {
		t.Fatalf("%d platforms after reopen, want 3", n)
	}
}

func TestForeignKeysAreOn(t *testing.T) {
	s, _ := open(t)
	if _, err := s.db.Exec(`INSERT INTO account (platform_id, handle) VALUES ('nope', 'x')`); err == nil {
		t.Fatal("account on a missing platform was accepted")
	}
	exec(t, s, `INSERT INTO problem (platform_id, pid, title) VALUES ('codeforces', '4A', 'Watermelon')`)
	exec(t, s, `INSERT INTO submission (platform_id, remote_id, problem_id, submitted_at, verdict, source)
		VALUES ('codeforces', '1', 1, 100, 'AC', 'api')`)
	exec(t, s, `DELETE FROM problem WHERE id = 1`)
	if n := count(t, s, "SELECT count(*) FROM submission"); n != 0 {
		t.Fatal("deleting a problem kept its submissions")
	}
}

func TestSubmissionsAreDeduplicated(t *testing.T) {
	s, _ := open(t)
	exec(t, s, `INSERT INTO problem (platform_id, pid, title) VALUES ('codeforces', '4A', 'Watermelon')`)
	ins := `INSERT OR IGNORE INTO submission (platform_id, remote_id, problem_id, submitted_at, verdict, source)
		VALUES ('codeforces', ?, 1, ?, ?, 'manual')`
	exec(t, s, ins, "77", 100, "WA")
	exec(t, s, ins, "77", 200, "AC") // same remote id
	exec(t, s, ins, nil, 300, "WA")
	exec(t, s, ins, nil, 300, "WA") // no id: same time and verdict
	exec(t, s, ins, nil, 300, "AC") // no id: another verdict is another submission
	if n := count(t, s, "SELECT count(*) FROM submission"); n != 3 {
		t.Fatalf("%d submissions, want 3", n)
	}
}

func TestChecksRejectUnknownValues(t *testing.T) {
	s, _ := open(t)
	exec(t, s, `INSERT INTO problem (platform_id, pid, title) VALUES ('codeforces', '4A', 'Watermelon')`)
	exec(t, s, `INSERT INTO review (problem_id, updated_at) VALUES (1, 0)`)
	bad := []string{
		`INSERT INTO submission (platform_id, problem_id, submitted_at, verdict, source) VALUES ('codeforces', 1, 0, 'OK', 'api')`,
		`INSERT INTO submission (platform_id, problem_id, submitted_at, verdict, source) VALUES ('codeforces', 1, 0, 'AC', 'web')`,
		`UPDATE review SET status = 'done' WHERE problem_id = 1`,
		`INSERT INTO review_cause (problem_id, cause) VALUES (1, 'tired')`,
		`INSERT INTO problem (platform_id, pid, title, diff_level) VALUES ('codeforces', '1A', 'x', 9)`,
		`INSERT INTO import_run (platform_id, kind, started_at, result) VALUES ('codeforces', 'seed', 0, 'ok')`,
	}
	for _, q := range bad {
		if _, err := s.db.Exec(q); err == nil {
			t.Errorf("accepted: %s", q)
		}
	}
}

func TestRunningImportFailsOnOpen(t *testing.T) {
	s, path := open(t)
	exec(t, s, `INSERT INTO import_run (platform_id, kind, started_at, result) VALUES ('codeforces', 'sync', 0, 'running')`)
	s.Close()
	s2, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s2.Close()
	if n := count(t, s2, "SELECT count(*) FROM import_run WHERE result = 'failed' AND finished_at IS NOT NULL"); n != 1 {
		t.Fatal("a running import was not marked failed")
	}
}

func TestNewerSchemaIsRefused(t *testing.T) {
	s, path := open(t)
	exec(t, s, "PRAGMA user_version = 999")
	s.Close()
	if s2, err := Open(path); err == nil {
		s2.Close()
		t.Fatal("opened a database newer than this algox")
	}
}

func TestBackupCopiesTheDatabase(t *testing.T) {
	s, path := open(t)
	exec(t, s, `INSERT INTO problem (platform_id, pid, title) VALUES ('codeforces', '4A', 'Watermelon')`)
	if err := s.backup(path, 1); err != nil {
		t.Fatal(err)
	}
	b, err := Open(path + ".bak-1")
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	if n := count(t, b, "SELECT count(*) FROM problem"); n != 1 {
		t.Fatal("backup is missing the problem")
	}
	if fi, _ := os.Stat(path + ".bak-1"); fi.Mode().Perm() != 0o600 {
		t.Fatalf("backup mode %v, want 0600", fi.Mode().Perm())
	}
}

// v1 makes a database at schema version 1, as algox before the eight-level
// scale left it: only 001's tables, with a little data.
func v1(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), FileName)
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	body, err := migrationFS.ReadFile("migrations/001_init.sql")
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{string(body),
		`INSERT INTO platform (id, name, builtin, base_url) VALUES
			('codeforces', 'Codeforces', 1, 'https://codeforces.com'),
			('atcoder', 'AtCoder', 1, 'https://atcoder.jp'),
			('luogu', '洛谷', 1, 'https://www.luogu.com.cn')`,
		`INSERT INTO problem (id, platform_id, pid, title, diff_raw, diff_level) VALUES
			(1, 'codeforces', '4A', 'Watermelon', '1600', 4),
			(2, 'atcoder', 'abc350_d', 'New Friends', '735', 2),
			(3, 'luogu', 'P3372', '线段树 1', '普及+/提高', 4),
			(4, 'codeforces', '1A', 'Theatre Square', NULL, 5),
			(5, 'luogu', 'P1048', '采药', '普及−', 2),
			(6, 'atcoder', 'abc350_f', 'Nothing Else', '2600', 7)`,
		`INSERT INTO tag (id, name) VALUES (1, 'math')`,
		`INSERT INTO problem_tag VALUES (1, 1)`,
		`INSERT INTO submission (platform_id, remote_id, problem_id, submitted_at, verdict, source) VALUES ('codeforces', '7', 1, 100, 'AC', 'api')`,
		`INSERT INTO review (problem_id, updated_at) VALUES (1, 5)`,
		`INSERT INTO review_cause VALUES (1, 'overflow')`,
		`PRAGMA user_version = 1`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatalf("%.60s…: %v", q, err)
		}
	}
	return path
}

func TestMigrationRemapsLevelsAndKeepsRows(t *testing.T) {
	path := v1(t)
	s, err := Open(path) // migrates 1 -> 2 -> 3
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ms, _ := migrations()
	if v, _ := s.Version(); v != len(ms) {
		t.Fatalf("version %d, want %d", v, len(ms))
	}
	// 002 moved the levels to eight; 004 and 005 refitted AtCoder's and
	// Codeforces' bands, so their own number alone decides the level.
	want := map[int64]int{1: 3, 2: 3, 3: 5, 4: 6, 5: 2, 6: 7}
	for id, level := range want {
		var got int
		if err := s.db.QueryRow("SELECT diff_level FROM problem WHERE id = ?", id).Scan(&got); err != nil {
			t.Fatal(err)
		}
		if got != level {
			t.Errorf("problem %d: level %d, want %d", id, got, level)
		}
	}
	// The rows pointing at problem survived the rebuild.
	if n := count(t, s, "SELECT count(*) FROM submission"); n != 1 {
		t.Errorf("%d submissions after the rebuild", n)
	}
	if n := count(t, s, "SELECT count(*) FROM problem_tag"); n != 1 {
		t.Errorf("%d problem tags after the rebuild", n)
	}
	if n := count(t, s, "SELECT count(*) FROM review_cause"); n != 1 {
		t.Errorf("%d review causes after the rebuild", n)
	}
	// And the new level is allowed while nine is not.
	exec(t, s, `UPDATE problem SET diff_level = 8 WHERE id = 1`)
	if _, err := s.db.Exec(`UPDATE problem SET diff_level = 9 WHERE id = 1`); err == nil {
		t.Error("level 9 was accepted")
	}
}

func TestCursorOnlyMovesForward(t *testing.T) {
	s, _ := open(t)
	acct, err := s.SetAccount("codeforces", "Alice")
	if err != nil {
		t.Fatal(err)
	}
	sync := func(cursor string) {
		t.Helper()
		run, err := s.BeginImport("sync", "codeforces", &acct, 1)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := s.FinishImport(run, Batch{Cursor: &cursor}, 2); err != nil {
			t.Fatal(err)
		}
	}
	get := func() string {
		t.Helper()
		var c sql.NullString
		if err := s.db.QueryRow("SELECT cursor FROM account WHERE id = ?", acct).Scan(&c); err != nil {
			t.Fatal(err)
		}
		return c.String
	}
	sync("50")
	if got := get(); got != "50" {
		t.Fatalf("cursor %q, want 50", got)
	}
	// A narrower re-read than what is stored must not walk it back.
	sync("40")
	if got := get(); got != "50" {
		t.Errorf("cursor went back to %q", got)
	}
	sync("60")
	if got := get(); got != "60" {
		t.Errorf("cursor %q, want 60", got)
	}
}

func TestMigrationClearsTheIndexAtCoderTitlesCarried(t *testing.T) {
	s, path := open(t)
	for _, q := range []string{
		// What a sync stored before the fix: the entry's contest index in front.
		`INSERT INTO problem (platform_id, pid, title) VALUES ('atcoder', 'abc301_e', 'H. Pac-Takahashi')`,
		`INSERT INTO problem (platform_id, pid, title) VALUES ('atcoder', 'abc301_b', 'C.  Fill the Gaps ')`,
		`INSERT INTO problem (platform_id, pid, title) VALUES ('atcoder', 'abc350_d', 'New Friends')`,
		// Not an index: a title that begins with its own sentence.
		`INSERT INTO problem (platform_id, pid, title) VALUES ('atcoder', 'abc999_z', '1.02. A Practice Problem')`,
		// Another platform is left alone.
		`INSERT INTO problem (platform_id, pid, title) VALUES ('codeforces', '4A', 'A. Watermelon')`,
	} {
		exec(t, s, q)
	}
	// Back to the version before the migration, as an upgraded database is.
	exec(t, s, "PRAGMA user_version = 7")
	s.Close()

	s2, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s2.Close()
	titles := map[string]string{}
	for _, q := range []string{"abc301_e", "abc301_b", "abc350_d", "abc999_z"} {
		var title string
		if err := s2.db.QueryRow("SELECT title FROM problem WHERE pid = ?", q).Scan(&title); err != nil {
			t.Fatal(err)
		}
		titles[q] = title
	}
	cf := ""
	if err := s2.db.QueryRow("SELECT title FROM problem WHERE pid = '4A'").Scan(&cf); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"abc301_e": "Pac-Takahashi",
		"abc301_b": "Fill the Gaps",
		"abc350_d": "New Friends",
		"abc999_z": "1.02. A Practice Problem",
	}
	for pid, w := range want {
		if titles[pid] != w {
			t.Errorf("%s is %q, want %q", pid, titles[pid], w)
		}
	}
	if cf != "A. Watermelon" {
		t.Errorf("a Codeforces title changed to %q", cf)
	}
}
