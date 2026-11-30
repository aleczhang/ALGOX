// Package store keeps algox.db, the SQLite database of problems,
// submissions, reviews, accounts and imports described in
// docs/product/p0.md. Nothing else opens the file.
package store

import (
	"context"
	"database/sql"
	"embed"
	"fmt"
	"io"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	_ "modernc.org/sqlite"
)

// FileName is the database's name in algox's data folder.
const FileName = "algox.db"

//go:embed migrations/*.sql
var migrationFS embed.FS

// Store is an open algox.db.
type Store struct {
	db *sql.DB
	// review is the highest difficulty level the student is not asked to
	// explain; settings.json's review_floor, applied by SetReviewFloor.
	review atomic.Int32
}

// reviewFloor is the highest difficulty level the student is not asked to
// explain, 0 for every level.
func (s *Store) reviewFloor() int { return int(s.review.Load()) }

// SetReviewFloor sets the highest difficulty level the student is not asked
// about (0 asks about everything): a problem at or below it waits for no review
// unless a cause or the editorial says otherwise. It decides 待复盘, which is
// derived on every read, so nothing has to be rebuilt; a problem in the queue
// keeps its place, since a cause is what put it there.
func (s *Store) SetReviewFloor(level int) error {
	if level < 0 || level > 8 {
		return fmt.Errorf("unknown review floor %d", level)
	}
	s.review.Store(int32(level))
	return nil
}

// builtins are the platforms every database has.
var builtins = []struct{ id, name, baseURL string }{
	{"codeforces", "Codeforces", "https://codeforces.com"},
	{"atcoder", "AtCoder", "https://atcoder.jp"},
	{"luogu", "洛谷", "https://www.luogu.com.cn"},
}

// Open opens the database at path, making it when missing, and brings its
// tables up to date. Before a migration changes an existing database it is
// copied to path.bak-<old version>.
func Open(path string) (*Store, error) {
	// Each pragma is set on every connection the pool opens: SQLite forgets
	// foreign_keys per connection, and busy_timeout lets the window and a
	// browser write at once.
	dsn := path + "?_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	s := &Store{db: db}
	if err := s.migrate(path); err != nil {
		db.Close()
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if err := s.start(); err != nil {
		db.Close()
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	// Seeds a queue for the problems already there, or catches up after a
	// review changed outside the queue.
	if _, _, err := s.SyncTasks(time.Now()); err != nil {
		db.Close()
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return s, nil
}

// Close closes the database.
func (s *Store) Close() error { return s.db.Close() }

type migration struct {
	version int
	name    string
}

// migrations lists migrations/NNN_*.sql in order; NNN is the user_version
// the file brings the database to.
func migrations() ([]migration, error) {
	entries, err := migrationFS.ReadDir("migrations")
	if err != nil {
		return nil, err
	}
	var ms []migration
	for _, e := range entries {
		num, _, ok := strings.Cut(e.Name(), "_")
		v, err := strconv.Atoi(num)
		if !ok || err != nil || v <= 0 {
			return nil, fmt.Errorf("migration %s: name must start with a version, like 001_", e.Name())
		}
		ms = append(ms, migration{v, e.Name()})
	}
	sort.Slice(ms, func(i, j int) bool { return ms[i].version < ms[j].version })
	for i, m := range ms {
		if m.version != i+1 {
			return nil, fmt.Errorf("migration %s: expected version %d", m.name, i+1)
		}
	}
	return ms, nil
}

// Version is the database's schema version, PRAGMA user_version.
func (s *Store) Version() (int, error) {
	var v int
	err := s.db.QueryRow("PRAGMA user_version").Scan(&v)
	return v, err
}

func (s *Store) migrate(path string) error {
	ms, err := migrations()
	if err != nil {
		return err
	}
	cur, err := s.Version()
	if err != nil {
		return err
	}
	if cur > len(ms) {
		return fmt.Errorf("schema version %d is newer than this algox knows (%d); update algox", cur, len(ms))
	}
	if cur == len(ms) {
		return nil
	}
	if cur > 0 {
		if err := s.backup(path, cur); err != nil {
			return fmt.Errorf("backup before migration: %w", err)
		}
	}
	ctx := context.Background()
	conn, err := s.db.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	// A migration that rebuilds a table drops it, and with foreign_keys on
	// SQLite would delete the rows pointing at it. So they are off for the
	// whole run, and each migration checks the links before it commits.
	if _, err := conn.ExecContext(ctx, "PRAGMA foreign_keys=OFF"); err != nil {
		return err
	}
	defer conn.ExecContext(ctx, "PRAGMA foreign_keys=ON")
	for _, m := range ms[cur:] {
		body, err := migrationFS.ReadFile("migrations/" + m.name)
		if err != nil {
			return err
		}
		if err := apply(ctx, conn, m, string(body)); err != nil {
			return fmt.Errorf("migration %s: %w", m.name, err)
		}
	}
	return nil
}

// apply runs one migration, checks the foreign keys and sets user_version,
// all in one transaction: a failed one leaves the database as it was.
func apply(ctx context.Context, conn *sql.Conn, m migration, body string) error {
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, body); err != nil {
		return err
	}
	rows, err := tx.QueryContext(ctx, "PRAGMA foreign_key_check")
	if err != nil {
		return err
	}
	var broken int
	for rows.Next() {
		broken++
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	if broken > 0 {
		return fmt.Errorf("%d rows point at a row that is gone", broken)
	}
	if _, err := tx.ExecContext(ctx, fmt.Sprintf("PRAGMA user_version = %d", m.version)); err != nil {
		return err
	}
	return tx.Commit()
}

// backup copies the database to path.bak-<version>. A checkpoint first
// moves the WAL into the main file so the copy is whole.
func (s *Store) backup(path string, version int) error {
	if _, err := s.db.Exec("PRAGMA wal_checkpoint(TRUNCATE)"); err != nil {
		return err
	}
	src, err := os.Open(path)
	if err != nil {
		return err
	}
	defer src.Close()
	dst, err := os.OpenFile(fmt.Sprintf("%s.bak-%d", path, version), os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	if _, err := io.Copy(dst, src); err != nil {
		dst.Close()
		return err
	}
	return dst.Close()
}

// start makes sure the built-in platforms exist and marks an import that
// was still running when algox last stopped as failed, so the import list
// doesn't show it running forever.
func (s *Store) start() error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, p := range builtins {
		if _, err := tx.Exec(`INSERT OR IGNORE INTO platform (id, name, builtin, base_url) VALUES (?, ?, 1, ?)`,
			p.id, p.name, p.baseURL); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(`UPDATE import_run SET result = 'failed', finished_at = ?, error = 'algox stopped before the import finished'
		WHERE result = 'running'`, time.Now().Unix()); err != nil {
		return err
	}
	return tx.Commit()
}
