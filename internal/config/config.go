// Package config provides configuration resolution for jig.
// The config file at $XDG_CONFIG_HOME/jig/config.yaml is the only
// file-level configuration; everything else is XDG-conventional.
package config

import (
	"fmt"
	"os"

	"github.com/jibbex/jig/internal/config/xdgpath"
)

// Config holds the resolved configuration.
type Config struct {
	// EmbeddingModel is the logical model name used for indexing.
	EmbeddingModel string `yaml:"embedding_model"`

	// PipelineVersion is the indexing pipeline version. Changing
	// it produces a new Qdrant collection rather than mutating.
	PipelineVersion int `yaml:"pipeline_version"`

	// DefaultProject is the active consumer project slug.
	DefaultProject string `yaml:"default_project"`
}

// Default returns the built-in default configuration.
func Default() Config {
	return Config{
		EmbeddingModel:  "bge-small-en-v1.5-q4_k_m",
		PipelineVersion: 1,
	}
}

// Load reads the config file. If it does not exist, defaults are returned.
func Load() (Config, error) {
	cfg := Default()

	path := xdgpath.ConfigFile()
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return cfg, nil
		}
		return cfg, fmt.Errorf("read config %s: %w", path, err)
	}

	// Minimal YAML parsing — the config is a handful of key:value lines.
	// Avoid pulling in a YAML dependency for this.
	overrides := parseSimpleYAML(string(data))
	if v, ok := overrides["embedding_model"]; ok {
		cfg.EmbeddingModel = v
	}
	if v, ok := overrides["pipeline_version"]; ok {
		if n, err := parseInt(v); err == nil {
			cfg.PipelineVersion = n
		}
	}
	if v, ok := overrides["default_project"]; ok {
		cfg.DefaultProject = v
	}

	return cfg, nil
}

func parseSimpleYAML(s string) map[string]string {
	m := make(map[string]string)
	lineNum := 0
	for _, line := range splitLines(s) {
		lineNum++
		// strip comments
		for i, c := range line {
			if c == '#' {
				line = line[:i]
				break
			}
		}
		line = trimSpace(line)
		if line == "" {
			continue
		}
		idx := indexOf(line, ':')
		if idx < 0 {
			continue
		}
		key := trimSpace(line[:idx])
		val := trimSpace(line[idx+1:])
		// strip quotes
		val = trimQuotes(val)
		if key != "" {
			m[key] = val
		}
	}
	return m
}

func parseInt(s string) (int, error) {
	n := 0
	negative := false
	i := 0
	if i < len(s) && (s[i] == '-' || s[i] == '+') {
		negative = s[i] == '-'
		i++
	}
	if i >= len(s) {
		return 0, fmt.Errorf("empty")
	}
	for ; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return 0, fmt.Errorf("not a number")
		}
		n = n*10 + int(s[i]-'0')
	}
	if negative {
		n = -n
	}
	return n, nil
}

func splitLines(s string) []string {
	var lines []string
	start := 0
	for i, c := range s {
		if c == '\n' {
			lines = append(lines, s[start:i])
			start = i + 1
		}
	}
	if start < len(s) {
		lines = append(lines, s[start:])
	}
	return lines
}

func trimSpace(s string) string {
	start, end := 0, len(s)
	for start < end && (s[start] == ' ' || s[start] == '\t' || s[start] == '\r') {
		start++
	}
	for end > start && (s[end-1] == ' ' || s[end-1] == '\t' || s[end-1] == '\r') {
		end--
	}
	return s[start:end]
}

func trimQuotes(s string) string {
	if len(s) >= 2 && ((s[0] == '"' && s[len(s)-1] == '"') || (s[0] == '\'' && s[len(s)-1] == '\'')) {
		return s[1 : len(s)-1]
	}
	return s
}

func indexOf(s string, c byte) int {
	for i := 0; i < len(s); i++ {
		if s[i] == c {
			return i
		}
	}
	return -1
}
