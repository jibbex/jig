// Package prompt loads and renders the workflow prompt templates in
// prompts/. Prompts encode the human-in-the-loop development workflow and
// are reusable by external coding agents, so none of that text is
// hard-coded in Go.
package prompt

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"text/template"
)

// Template is a named prompt template.
type Template struct {
	Name    string `json:"name"`
	Content string `json:"-"`
}

// Load reads every .md file in dir as a template, named by its base name.
func Load(dir string) ([]Template, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("read prompts dir %s: %w", dir, err)
	}

	var out []Template
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".md") {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", e.Name(), err)
		}
		out = append(out, Template{
			Name:    strings.TrimSuffix(e.Name(), ".md"),
			Content: string(data),
		})
	}

	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

// Render executes the template with the given data. Missing keys render
// as empty strings rather than "<no value>".
func (t Template) Render(data any) (string, error) {
	tmpl, err := template.New(t.Name).Option("missingkey=zero").Parse(t.Content)
	if err != nil {
		return "", fmt.Errorf("parse template %s: %w", t.Name, err)
	}
	var buf strings.Builder
	if err := tmpl.Execute(&buf, data); err != nil {
		return "", fmt.Errorf("render %s: %w", t.Name, err)
	}
	return buf.String(), nil
}
