// Package config provides configuration resolution for jig.
// The config file at $XDG_CONFIG_HOME/jig/config.yaml is the only
// file-level configuration; everything else is XDG-conventional.
package config

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/jibbex/jig/internal/config/xdgpath"
	yaml "go.yaml.in/yaml/v3"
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
	path := xdgpath.ConfigFile()

	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return Default(), nil
		}
		return Default(), fmt.Errorf("read config %s: %w", path, err)
	}

	return Parse(data, path)
}

// Parse decodes configuration over the defaults: keys absent from the
// document keep their default value. Unknown and duplicate keys are
// rejected rather than ignored, so a typo surfaces as an error instead
// of silently leaving a setting at its default.
func Parse(data []byte, path string) (Config, error) {
	cfg := Default()

	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)

	// An empty document is not an error; it just selects the defaults.
	if err := dec.Decode(&cfg); err != nil && !errors.Is(err, io.EOF) {
		return Default(), fmt.Errorf("parse config %s: %w", path, err)
	}

	return cfg, nil
}
