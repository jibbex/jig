package service

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRepoComposePath(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "docker"), 0o755); err != nil {
		t.Fatal(err)
	}
	compose := filepath.Join(dir, "docker", "compose.yaml")
	if err := os.WriteFile(compose, []byte("services: {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	sub := filepath.Join(dir, "a", "b")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	if got := repoComposePath(sub); got != compose {
		t.Errorf("repoComposePath = %q, want %q", got, compose)
	}

	if got := repoComposePath(t.TempDir()); got != "" {
		t.Errorf("repoComposePath outside a repo = %q, want empty", got)
	}
}

func TestParseQdrantStatus(t *testing.T) {
	if s := parseQdrantStatus(""); s.Running {
		t.Errorf("empty output should be not running, got %+v", s)
	}

	s := parseQdrantStatus("jig-qdrant\tUp 2 minutes")
	if !s.Running || s.Detail == "" {
		t.Errorf("expected running with detail, got %+v", s)
	}
}
