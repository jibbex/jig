// Package project manages consumer projects: a registry mapping slug to
// path, and the minimal .jig/ scaffolding a consumer project needs to
// use jig. It never copies models, llama.cpp, Qdrant data, or benchmark
// infrastructure into a consumer project.
package project

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/jibbex/jig/internal/config/xdgpath"
	yaml "go.yaml.in/yaml/v3"
)

// Config is the .jig/project.yaml a consumer project carries.
type Config struct {
	Slug  string      `yaml:"slug" json:"slug"`
	Name  string      `yaml:"name" json:"name"`
	Index IndexConfig `yaml:"index" json:"index"`
}

// IndexConfig declares which paths hold indexable knowledge.
type IndexConfig struct {
	Paths []string `yaml:"paths" json:"paths"`
}

// Entry is one registered project in projects.json.
type Entry struct {
	Slug    string `json:"slug"`
	Path    string `json:"path"`
	Name    string `json:"name"`
	AddedAt string `json:"added_at"`
}

// Registry is the projects.json store keyed by slug.
type Registry struct {
	Projects []Entry `json:"projects"`
}

// Init scaffolds a consumer project and registers it. The slug defaults
// to a sanitised directory name.
func Init(dir, slug, name string) (*Entry, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return nil, fmt.Errorf("resolve dir: %w", err)
	}
	if _, err := os.Stat(abs); err != nil {
		return nil, fmt.Errorf("project dir %s: %w", abs, err)
	}

	if slug == "" {
		slug = defaultSlug(filepath.Base(abs))
	}
	if name == "" {
		name = slug
	}

	cfg := Config{
		Slug:  slug,
		Name:  name,
		Index: IndexConfig{Paths: []string{"docs", "src"}},
	}
	if err := writeConfig(abs, cfg); err != nil {
		return nil, err
	}

	entry := Entry{Slug: slug, Path: abs, Name: name, AddedAt: time.Now().UTC().Format(time.RFC3339)}
	reg, err := LoadRegistry()
	if err != nil {
		return nil, err
	}
	if err := reg.Add(entry); err != nil {
		return nil, err
	}
	return &entry, nil
}

// defaultSlug maps a directory name to a URL-safe identifier.
func defaultSlug(base string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(base) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9', r == '-', r == '_':
			b.WriteRune(r)
		default:
			b.WriteByte('-')
		}
	}
	return strings.Trim(b.String(), "-")
}

// writeConfig writes .jig/project.yaml, creating the directory.
func writeConfig(dir string, cfg Config) error {
	jigDir := filepath.Join(dir, ".jig")
	if err := os.MkdirAll(jigDir, 0o755); err != nil {
		return fmt.Errorf("create .jig: %w", err)
	}

	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(cfg); err != nil {
		return fmt.Errorf("marshal project config: %w", err)
	}
	if err := enc.Close(); err != nil {
		return fmt.Errorf("marshal project config: %w", err)
	}

	return os.WriteFile(filepath.Join(jigDir, "project.yaml"), buf.Bytes(), 0o644)
}

// LoadRegistry reads projects.json, treating a missing file as empty.
func LoadRegistry() (Registry, error) {
	data, err := os.ReadFile(xdgpath.ProjectsFile())
	if err != nil {
		if os.IsNotExist(err) {
			return Registry{}, nil
		}
		return Registry{}, fmt.Errorf("read projects: %w", err)
	}
	var reg Registry
	if err := json.Unmarshal(data, &reg); err != nil {
		return Registry{}, fmt.Errorf("parse projects: %w", err)
	}
	return reg, nil
}

// Lookup finds a registered project by slug.
func (r Registry) Lookup(slug string) (Entry, bool) {
	for _, e := range r.Projects {
		if e.Slug == slug {
			return e, true
		}
	}
	return Entry{}, false
}

// Add inserts or replaces an entry and persists the registry.
func (r *Registry) Add(entry Entry) error {
	for i, e := range r.Projects {
		if e.Slug == entry.Slug {
			r.Projects[i] = entry
			return r.save()
		}
	}
	r.Projects = append(r.Projects, entry)
	return r.save()
}

// Remove deletes an entry by slug and persists the registry.
func (r *Registry) Remove(slug string) error {
	for i, e := range r.Projects {
		if e.Slug == slug {
			r.Projects = append(r.Projects[:i], r.Projects[i+1:]...)
			return r.save()
		}
	}
	return fmt.Errorf("project %q not registered", slug)
}

func (r *Registry) save() error {
	path := xdgpath.ProjectsFile()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("create data dir: %w", err)
	}
	data, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal projects: %w", err)
	}
	data = append(data, '\n')
	return os.WriteFile(path, data, 0o644)
}
