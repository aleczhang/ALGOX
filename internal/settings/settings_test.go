package settings

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSaveLoadAndRefuse(t *testing.T) {
	t.Setenv("ALGOX_HOME", t.TempDir())
	if s, err := Load(); err != nil || s != Default() {
		t.Fatalf("fresh: %+v %v", s, err)
	}
	want := Settings{Theme: "dark", Lang: "zh"}
	if err := Save(want); err != nil {
		t.Fatal(err)
	}
	if s, _ := Load(); s != want {
		t.Fatalf("got %+v", s)
	}
	if err := Save(Settings{Theme: "pink", Lang: "zh"}); err == nil {
		t.Fatal("unknown theme saved")
	}
	if s, _ := Load(); s != want {
		t.Fatalf("a refused save changed the file: %+v", s)
	}
}

func TestTheReviewFloorIsCheckedAndOldFilesKeepItsDefault(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("ALGOX_HOME", dir)
	// A settings.json written before the floor existed: no review_floor, so it
	// takes the default rather than 0 (which would mean "off").
	if err := os.WriteFile(filepath.Join(dir, "settings.json"), []byte(`{"theme":"dark"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if s.Theme != "dark" || s.Lang != "auto" || s.ReviewFloor != 1 {
		t.Errorf("%+v", s)
	}
	for _, n := range []int{-1, LevelCount + 1} {
		if err := Save(Settings{Theme: "auto", Lang: "auto", ReviewFloor: n}); err == nil {
			t.Errorf("a review floor of %d was saved", n)
		}
	}
	if err := Save(Settings{Theme: "auto", Lang: "auto", ReviewFloor: 3}); err != nil {
		t.Fatal(err)
	}
	if s, _ := Load(); s.ReviewFloor != 3 {
		t.Errorf("review floor %d, want 3", s.ReviewFloor)
	}
}
