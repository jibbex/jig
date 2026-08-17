package config

import (
	"strings"
	"testing"
)

func TestParseOverlaysDefaults(t *testing.T) {
	// Only one key is set; the rest must keep their defaults.
	cfg, err := Parse([]byte("pipeline_version: 7\n"), "test.yaml")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}

	if cfg.PipelineVersion != 7 {
		t.Errorf("pipeline_version = %d, want 7", cfg.PipelineVersion)
	}
	if want := Default().EmbeddingModel; cfg.EmbeddingModel != want {
		t.Errorf("embedding_model = %q, want the default %q", cfg.EmbeddingModel, want)
	}
}

func TestParseAllFields(t *testing.T) {
	in := `
# the indexing model
embedding_model: custom-embed   # trailing comment
pipeline_version: 3
default_project: myproj
`
	cfg, err := Parse([]byte(in), "test.yaml")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}

	if cfg.EmbeddingModel != "custom-embed" {
		t.Errorf("embedding_model = %q", cfg.EmbeddingModel)
	}
	if cfg.PipelineVersion != 3 {
		t.Errorf("pipeline_version = %d", cfg.PipelineVersion)
	}
	if cfg.DefaultProject != "myproj" {
		t.Errorf("default_project = %q", cfg.DefaultProject)
	}
}

func TestParseEmptyYieldsDefaults(t *testing.T) {
	for _, in := range []string{"", "\n", "# only a comment\n"} {
		cfg, err := Parse([]byte(in), "test.yaml")
		if err != nil {
			t.Fatalf("Parse(%q): %v", in, err)
		}
		if cfg != Default() {
			t.Errorf("Parse(%q) = %+v, want defaults %+v", in, cfg, Default())
		}
	}
}

func TestParseQuotedValues(t *testing.T) {
	cfg, err := Parse([]byte(`embedding_model: "quoted-model"`+"\n"), "test.yaml")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if cfg.EmbeddingModel != "quoted-model" {
		t.Errorf("embedding_model = %q, quotes should not survive", cfg.EmbeddingModel)
	}
}

// A misspelled key silently leaving a setting at its default is the
// failure mode strict decoding exists to prevent.
func TestParseRejectsUnknownKey(t *testing.T) {
	_, err := Parse([]byte("embeding_model: typo\n"), "test.yaml")
	if err == nil {
		t.Fatal("Parse accepted a misspelled key")
	}
	if !strings.Contains(err.Error(), "embeding_model") {
		t.Errorf("error should name the offending key, got: %v", err)
	}
}

func TestParseRejectsDuplicateKey(t *testing.T) {
	in := "pipeline_version: 1\npipeline_version: 2\n"
	if _, err := Parse([]byte(in), "test.yaml"); err == nil {
		t.Fatal("Parse accepted a duplicate key")
	}
}

func TestParseRejectsWrongType(t *testing.T) {
	if _, err := Parse([]byte("pipeline_version: not-a-number\n"), "test.yaml"); err == nil {
		t.Fatal("Parse accepted a non-numeric pipeline_version")
	}
}

// A failed parse must not hand back a half-populated config.
func TestParseReturnsDefaultsOnError(t *testing.T) {
	cfg, err := Parse([]byte("embedding_model: good\nbogus_key: x\n"), "test.yaml")
	if err == nil {
		t.Fatal("expected an error")
	}
	if cfg != Default() {
		t.Errorf("config on error = %+v, want defaults %+v", cfg, Default())
	}
}
