// Package bench implements the benchmark subsystem: suites defined as
// data, runners that execute them, and run records persisted as JSONL
// so historical results are never overwritten.
package bench

import (
	"crypto/rand"
	"encoding/hex"
	"time"
)

// Kind is the benchmark category a suite belongs to.
type Kind string

const (
	KindSystem Kind = "system"
	KindLLM    Kind = "llm"
	KindEmbed  Kind = "embed"
	KindRAG    Kind = "rag"
)

// Status is the terminal state of a run.
type Status string

const (
	StatusOK    Status = "ok"
	StatusError Status = "error"
)

// Suite is a benchmark definition loaded from YAML. Adding a model or
// configuration is a suite-file edit, not a source change.
type Suite struct {
	Name     string         `yaml:"name" json:"name"`
	Kind     Kind           `yaml:"kind" json:"kind"`
	Summary  string         `yaml:"summary" json:"summary"`
	Requires []string       `yaml:"requires,omitempty" json:"requires,omitempty"`
	Params   map[string]any `yaml:"params,omitempty" json:"params,omitempty"`
}

// Run is the record of one benchmark execution.
type Run struct {
	RunID     string            `json:"run_id"`
	Suite     string            `json:"suite"`
	Kind      Kind              `json:"kind"`
	StartedAt string            `json:"started_at"`
	Status    Status            `json:"status"`
	Error     string            `json:"error,omitempty"`
	System    SystemFingerprint `json:"system"`
	Results   any               `json:"results,omitempty"`
}

// Runner executes a suite and returns a run record.
type Runner interface {
	Run(s Suite) (*Run, error)
}

// Registry maps suite kinds to their runners.
type Registry struct {
	runners map[Kind]Runner
}

// NewRegistry returns an empty registry.
func NewRegistry() *Registry {
	return &Registry{runners: make(map[Kind]Runner)}
}

// DefaultRegistry registers the runners for every implemented kind.
func DefaultRegistry() *Registry {
	r := NewRegistry()
	r.Register(KindSystem, SystemRunner{})
	return r
}

// Register associates a runner with a kind.
func (r *Registry) Register(k Kind, rn Runner) {
	r.runners[k] = rn
}

// Runner returns the runner for a kind, if registered.
func (r *Registry) Runner(k Kind) (Runner, bool) {
	rn, ok := r.runners[k]
	return rn, ok
}

// NewRunID returns a sortable, unique run identifier: a UTC timestamp
// prefix plus a short random suffix.
func NewRunID() string {
	b := make([]byte, 4)
	_, _ = rand.Read(b)
	return time.Now().UTC().Format("20060102T150405") + "-" + hex.EncodeToString(b)
}
