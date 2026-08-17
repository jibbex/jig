package bench

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"

	"github.com/jibbex/jig/internal/config/xdgpath"
)

// Store persists run records under the XDG benchmark directory. Each
// run is a directory named by its RunID holding run.json, so history
// is append-only and never overwritten.
type Store struct {
	dir string
}

// DefaultStore returns a store rooted at the XDG benchmark runs dir.
func DefaultStore() *Store {
	return &Store{dir: xdgpath.BenchRuns()}
}

// Save writes a run record to <dir>/<run-id>/run.json.
func (s *Store) Save(run *Run) error {
	dir := filepath.Join(s.dir, run.RunID)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("create run dir: %w", err)
	}
	data, err := json.MarshalIndent(run, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal run: %w", err)
	}
	data = append(data, '\n')
	return os.WriteFile(filepath.Join(dir, "run.json"), data, 0o644)
}

// Load reads a single run by its ID.
func (s *Store) Load(runID string) (*Run, error) {
	data, err := os.ReadFile(filepath.Join(s.dir, runID, "run.json"))
	if err != nil {
		return nil, fmt.Errorf("read run %s: %w", runID, err)
	}
	var r Run
	if err := json.Unmarshal(data, &r); err != nil {
		return nil, fmt.Errorf("parse run %s: %w", runID, err)
	}
	return &r, nil
}

// List returns every run, oldest first. A missing store is not an
// error: there are simply no runs yet.
func (s *Store) List() ([]Run, error) {
	entries, err := os.ReadDir(s.dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("read bench dir: %w", err)
	}

	var runs []Run
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		r, err := s.Load(e.Name())
		if err != nil {
			continue // skip an unreadable run dir rather than fail the list
		}
		runs = append(runs, *r)
	}

	sort.Slice(runs, func(i, j int) bool { return runs[i].RunID < runs[j].RunID })
	return runs, nil
}
