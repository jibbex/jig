package bench

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	yaml "go.yaml.in/yaml/v3"
)

// LoadSuites reads every *.yaml file in dir as a suite definition.
func LoadSuites(dir string) ([]Suite, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("read suites dir %s: %w", dir, err)
	}

	var suites []Suite
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".yaml") {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", e.Name(), err)
		}
		s, err := ParseSuite(data)
		if err != nil {
			return nil, fmt.Errorf("parse %s: %w", e.Name(), err)
		}
		suites = append(suites, s)
	}

	sort.Slice(suites, func(i, j int) bool { return suites[i].Name < suites[j].Name })
	return suites, nil
}

// ParseSuite decodes one suite definition, rejecting unknown keys and
// a missing name or kind so a typo surfaces instead of silently
// producing a suite that cannot run.
func ParseSuite(data []byte) (Suite, error) {
	var s Suite

	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&s); err != nil && !errors.Is(err, io.EOF) {
		return Suite{}, fmt.Errorf("parse suite: %w", err)
	}
	if s.Name == "" {
		return Suite{}, fmt.Errorf("suite missing name")
	}
	if s.Kind == "" {
		return Suite{}, fmt.Errorf("suite %q missing kind", s.Name)
	}
	return s, nil
}
