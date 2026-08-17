package bench

import (
	"os"
	"path/filepath"
	"testing"
)

func TestStoreSaveLoad(t *testing.T) {
	s := &Store{dir: t.TempDir()}
	run := &Run{
		RunID:  "20260817T000000-abcdef01",
		Suite:  "system",
		Kind:   KindSystem,
		Status: StatusOK,
	}
	if err := s.Save(run); err != nil {
		t.Fatalf("Save: %v", err)
	}

	got, err := s.Load(run.RunID)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if got.RunID != run.RunID || got.Suite != "system" || got.Status != StatusOK {
		t.Errorf("loaded = %+v", got)
	}
}

func TestStoreList(t *testing.T) {
	s := &Store{dir: t.TempDir()}
	for _, id := range []string{"a", "b", "c"} {
		if err := s.Save(&Run{RunID: id, Suite: "system"}); err != nil {
			t.Fatal(err)
		}
	}

	runs, err := s.List()
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(runs) != 3 {
		t.Fatalf("len = %d, want 3", len(runs))
	}
	if runs[0].RunID != "a" || runs[2].RunID != "c" {
		t.Errorf("runs not sorted: %v", runs)
	}
}

func TestStoreListMissingDir(t *testing.T) {
	s := &Store{dir: filepath.Join(t.TempDir(), "does-not-exist")}
	runs, err := s.List()
	if err != nil {
		t.Fatalf("List on missing dir should not error: %v", err)
	}
	if len(runs) != 0 {
		t.Errorf("len = %d, want 0", len(runs))
	}
}

// Save must create its parent directory rather than assume it exists.
func TestStoreSaveCreatesDir(t *testing.T) {
	s := &Store{dir: filepath.Join(t.TempDir(), "nested", "runs")}
	if err := s.Save(&Run{RunID: "x"}); err != nil {
		t.Fatalf("Save: %v", err)
	}
	if _, err := os.Stat(filepath.Join(s.dir, "x", "run.json")); err != nil {
		t.Errorf("run.json not created: %v", err)
	}
}
