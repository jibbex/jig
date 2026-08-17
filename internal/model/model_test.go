package model

import (
	"os"
	"path/filepath"
	"testing"
)

func TestParseRegistry(t *testing.T) {
	yaml := `models:
  - name: llama-3.2-1b-q4_0
    publisher: meta-llama
    repo: Llama-3.2-1B-Instruct
    file: Llama-3.2-1B-Instruct-Q4_0.gguf
    quant: q4_0
    role: llm
    sha256: ""
    source: huggingface
  - name: bge-small-en-v1.5-q4_k_m
    publisher: CompendiumLabs
    repo: bge-small-en-v1.5-gguf
    file: bge-small-en-v1.5-q4_k_m.gguf
    quant: q4_k_m
    role: embed
    sha256: ""
    source: huggingface
`
	reg, err := ParseRegistry(yaml)
	if err != nil {
		t.Fatalf("ParseRegistry: %v", err)
	}
	if len(reg.Entries) != 2 {
		t.Fatalf("expected 2 entries, got %d", len(reg.Entries))
	}

	e, ok := reg.Lookup("llama-3.2-1b-q4_0")
	if !ok {
		t.Fatal("lookup failed for llama-3.2-1b-q4_0")
	}
	if e.Publisher != "meta-llama" || e.Repo != "Llama-3.2-1B-Instruct" {
		t.Errorf("entry = %+v", e)
	}
	if e.Role != RoleLLM {
		t.Errorf("role = %q, want llm", e.Role)
	}

	e2, ok := reg.Lookup("bge-small-en-v1.5-q4_k_m")
	if !ok {
		t.Fatal("lookup failed for bge-small-en-v1.5-q4_k_m")
	}
	if e2.Role != RoleEmbed {
		t.Errorf("role = %q, want embed", e2.Role)
	}
}

func TestParseRegistryWithComments(t *testing.T) {
	yaml := `# model registry
models:
  - name: test-model  # the test model
    publisher: test
    repo: test-repo
    file: test.gguf
    quant: q4_0
    role: llm
    sha256: "abc123"  # hash
    source: huggingface
`
	reg, err := ParseRegistry(yaml)
	if err != nil {
		t.Fatalf("ParseRegistry: %v", err)
	}
	if len(reg.Entries) != 1 {
		t.Fatalf("expected 1 entry, got %d", len(reg.Entries))
	}
	e := reg.Entries[0]
	if e.Name != "test-model" {
		t.Errorf("name = %q", e.Name)
	}
	if e.SHA256 != "abc123" {
		t.Errorf("sha256 = %q", e.SHA256)
	}
}

func TestLookupByRole(t *testing.T) {
	reg := Registry{Entries: []Entry{
		{Name: "a", Role: RoleLLM},
		{Name: "b", Role: RoleEmbed},
		{Name: "c", Role: RoleLLM},
	}}

	llms := reg.LookupByRole(RoleLLM)
	if len(llms) != 2 {
		t.Errorf("expected 2 LLMs, got %d", len(llms))
	}
	embeds := reg.LookupByRole(RoleEmbed)
	if len(embeds) != 1 {
		t.Errorf("expected 1 embed, got %d", len(embeds))
	}
}

func TestMarshalRoundTrip(t *testing.T) {
	reg := Registry{Entries: []Entry{
		{Name: "test", Publisher: "p", Repo: "r", File: "f.gguf", Quant: "q4_0", Role: RoleLLM, SHA256: "abc", Source: "huggingface"},
	}}
	out := reg.MarshalYAML()
	reg2, err := ParseRegistry(out)
	if err != nil {
		t.Fatalf("re-parse: %v", err)
	}
	if len(reg2.Entries) != 1 {
		t.Fatalf("round-trip lost entries")
	}
	e := reg2.Entries[0]
	if e.Name != "test" || e.Publisher != "p" || e.SHA256 != "abc" {
		t.Errorf("round-trip mismatch: %+v", e)
	}
}

func TestHashFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "test.txt")
	if err := os.WriteFile(path, []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	hash, err := HashFile(path)
	if err != nil {
		t.Fatalf("HashFile: %v", err)
	}
	// SHA-256 of "hello"
	if hash != "2cf24dba5fb0a30e26e83b2ac5b9e29e1b161e5c1fa7425e73043362938b9824" {
		t.Errorf("hash = %q", hash)
	}
}

func TestImportAndVerify(t *testing.T) {
	// Use temp XDG
	dir := t.TempDir()
	t.Setenv("XDG_DATA_HOME", filepath.Join(dir, "data"))
	xdgpathReset()

	// Create a source file
	srcDir := t.TempDir()
	srcPath := filepath.Join(srcDir, "model.gguf")
	if err := os.WriteFile(srcPath, []byte("model data here"), 0o644); err != nil {
		t.Fatal(err)
	}

	entry := Entry{
		Name:      "test-model",
		Publisher: "test-pub",
		Repo:      "test-repo",
		File:      "model.gguf",
		Role:      RoleLLM,
	}

	meta, err := Import(entry, srcPath)
	if err != nil {
		t.Fatalf("Import: %v", err)
	}
	if meta.SHA256 == "" {
		t.Error("meta has empty sha256")
	}

	// Verify
	ok, hash, err := Verify(entry)
	if err != nil {
		t.Fatalf("Verify: %v", err)
	}
	if !ok {
		t.Errorf("Verify failed, hash=%s", hash)
	}
	if hash != meta.SHA256 {
		t.Errorf("hash mismatch: %s != %s", hash, meta.SHA256)
	}
}

func TestImportCorruptFailsVerify(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_DATA_HOME", filepath.Join(dir, "data"))
	xdgpathReset()

	srcDir := t.TempDir()
	srcPath := filepath.Join(srcDir, "model.gguf")
	if err := os.WriteFile(srcPath, []byte("original data"), 0o644); err != nil {
		t.Fatal(err)
	}

	entry := Entry{
		Name:      "corrupt-model",
		Publisher: "pub",
		Repo:      "repo",
		File:      "model.gguf",
		Role:      RoleLLM,
	}

	_, err := Import(entry, srcPath)
	if err != nil {
		t.Fatalf("Import: %v", err)
	}

	// Corrupt the file
	dst := entry.ResolvePath()
	if err := os.WriteFile(dst, []byte("corrupted"), 0o644); err != nil {
		t.Fatal(err)
	}

	ok, _, err := Verify(entry)
	if err != nil {
		t.Fatalf("Verify error: %v", err)
	}
	if ok {
		t.Error("Verify should fail for corrupted file")
	}
}

func TestListInstalled(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_DATA_HOME", filepath.Join(dir, "data"))
	xdgpathReset()

	// Create one model on disk
	entry := Entry{Name: "installed", Publisher: "p", Repo: "r", File: "f.gguf"}
	dst := entry.ResolvePath()
	os.MkdirAll(filepath.Dir(dst), 0o755)
	os.WriteFile(dst, []byte("data"), 0o644)

	reg := Registry{Entries: []Entry{
		entry,
		{Name: "not-installed", Publisher: "p", Repo: "r", File: "other.gguf"},
	}}

	installed := ListInstalled(reg)
	if len(installed) != 1 {
		t.Errorf("expected 1 installed, got %d", len(installed))
	}
	if installed[0].Name != "installed" {
		t.Errorf("installed[0].Name = %q", installed[0].Name)
	}
}
