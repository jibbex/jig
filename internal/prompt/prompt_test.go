package prompt

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoad(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "b.md"), []byte("b {{.x}}"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "a.md"), []byte("a"), 0o644); err != nil {
		t.Fatal(err)
	}
	// Non-markdown files are ignored.
	if err := os.WriteFile(filepath.Join(dir, "README.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}

	templates, err := Load(dir)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(templates) != 2 {
		t.Fatalf("len = %d, want 2", len(templates))
	}
	if templates[0].Name != "a" || templates[1].Name != "b" {
		t.Errorf("templates not sorted: %v", templates)
	}
}

func TestRender(t *testing.T) {
	tmpl := Template{Name: "t", Content: "task: {{.task}}; missing: [{{.missing}}]"}
	out, err := tmpl.Render(map[string]string{"task": "do it"})
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	if out != "task: do it; missing: []" {
		t.Errorf("out = %q", out)
	}
}

func TestRenderParseError(t *testing.T) {
	tmpl := Template{Name: "t", Content: "{{.unclosed"}
	if _, err := tmpl.Render(nil); err == nil {
		t.Error("expected a parse error for an unclosed action")
	}
}

func TestRenderUsesWholeTemplate(t *testing.T) {
	// A template with no actions must render verbatim.
	tmpl := Template{Name: "t", Content: "plain text\n"}
	out, err := tmpl.Render(nil)
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	if !strings.HasSuffix(out, "plain text\n") {
		t.Errorf("out = %q", out)
	}
}
