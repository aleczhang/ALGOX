package seed

import (
	"os"
	"path/filepath"
	"testing"

	"algox/internal/store"
)

func TestSeedFillsClearEmpties(t *testing.T) {
	dir := t.TempDir()
	now := int64(1_800_000_000)
	path, err := Seed(dir, now)
	if err != nil {
		t.Fatal(err)
	}
	s, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	o, err := s.Overview(now)
	if err != nil {
		t.Fatal(err)
	}
	im, _ := s.Imports()
	s.Close()
	if o.Total != 16 || len(o.Accounts) != 2 || len(o.ByPlatform) != 4 || o.PendingCount == 0 || len(im) != 8 {
		t.Errorf("overview %d problems, %d accounts, %d platforms, %d pending; %d imports",
			o.Total, len(o.Accounts), len(o.ByPlatform), o.PendingCount, len(im))
	}

	if _, err := Seed(dir, now); err == nil {
		t.Error("seeded a database that already has problems")
	}

	keep := filepath.Join(dir, "notes.txt")
	os.WriteFile(keep, []byte("mine"), 0o600)
	gone, err := Clear(dir)
	if err != nil || len(gone) == 0 {
		t.Fatalf("clear: %v %v", gone, err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Error("algox.db is still there")
	}
	if _, err := os.Stat(keep); err != nil {
		t.Error("clear removed a file that isn't the database")
	}
	if _, err := Seed(dir, now); err != nil {
		t.Errorf("seed after clear: %v", err)
	}
}

func TestRefusesTheRealFolder(t *testing.T) {
	if realDir() == "" {
		t.Skip("no user config folder")
	}
	if _, err := Seed(realDir(), 0); err == nil {
		t.Error("seeded the real data folder")
	}
	if _, err := Clear(realDir()); err == nil {
		t.Error("cleared the real data folder")
	}
}
