package toolchain

import (
	"testing"
)

func TestDiffAllMatched(t *testing.T) {
	lf := NewLockfile()
	lf.OneAPI.Packages["pkg-a"] = "1.0"
	lf.OneAPI.Packages["pkg-b"] = "2.0"

	installed := map[string]string{
		"pkg-a": "1.0",
		"pkg-b": "2.0",
	}

	diff := Diff(lf, installed)

	if len(diff.Matched) != 2 {
		t.Errorf("expected 2 matched, got %d", len(diff.Matched))
	}
	if len(diff.Missing) != 0 {
		t.Errorf("expected 0 missing, got %d", len(diff.Missing))
	}
	if len(diff.Drifted) != 0 {
		t.Errorf("expected 0 drifted, got %d", len(diff.Drifted))
	}
	if !diff.OK() {
		t.Error("diff should be OK")
	}
}

func TestDiffMissing(t *testing.T) {
	lf := NewLockfile()
	lf.OneAPI.Packages["pkg-a"] = "1.0"
	lf.OneAPI.Packages["pkg-b"] = "2.0"

	installed := map[string]string{
		"pkg-a": "1.0",
	}

	diff := Diff(lf, installed)

	if len(diff.Missing) != 1 {
		t.Fatalf("expected 1 missing, got %d", len(diff.Missing))
	}
	if diff.Missing[0].Name != "pkg-b" {
		t.Errorf("missing = %q, want pkg-b", diff.Missing[0].Name)
	}
	if diff.OK() {
		t.Error("diff should not be OK with missing packages")
	}
}

func TestDiffDrifted(t *testing.T) {
	lf := NewLockfile()
	lf.OneAPI.Packages["pkg-a"] = "1.0"

	installed := map[string]string{
		"pkg-a": "1.5",
	}

	diff := Diff(lf, installed)

	if len(diff.Drifted) != 1 {
		t.Fatalf("expected 1 drifted, got %d", len(diff.Drifted))
	}
	d := diff.Drifted[0]
	if d.Name != "pkg-a" || d.Locked != "1.0" || d.Installed != "1.5" {
		t.Errorf("drift = %+v", d)
	}
	if diff.OK() {
		t.Error("diff should not be OK with drifted packages")
	}
}

func TestDiffExtra(t *testing.T) {
	lf := NewLockfile()
	lf.OneAPI.Packages["pkg-a"] = "1.0"

	installed := map[string]string{
		"pkg-a": "1.0",
		"pkg-extra": "9.9",
	}

	diff := Diff(lf, installed)

	if len(diff.Extra) != 1 {
		t.Fatalf("expected 1 extra, got %d", len(diff.Extra))
	}
	if diff.Extra[0].Name != "pkg-extra" {
		t.Errorf("extra = %q, want pkg-extra", diff.Extra[0].Name)
	}
	// Extra packages don't make the diff not-OK
	if !diff.OK() {
		t.Error("diff should be OK with only extra packages")
	}
}

func TestDiffSummary(t *testing.T) {
	lf := NewLockfile()
	lf.OneAPI.Packages["pkg-a"] = "1.0"
	lf.OneAPI.Packages["pkg-b"] = "2.0"
	lf.OneAPI.Packages["pkg-c"] = "3.0"

	installed := map[string]string{
		"pkg-a": "1.0",    // matched
		"pkg-b": "2.5",    // drifted
		// pkg-c: missing
		"pkg-extra": "9.9", // extra
	}

	diff := Diff(lf, installed)
	summary := diff.Summary()

	if summary == "" {
		t.Error("summary should not be empty")
	}
}
