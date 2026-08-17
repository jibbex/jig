package model

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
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
	out, err := MarshalRegistry(reg)
	if err != nil {
		t.Fatalf("MarshalRegistry: %v", err)
	}
	reg2, err := ParseRegistry(string(out))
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

// importFixture sets up a temp model store and a source file, and
// returns the entry plus the source path.
func importFixture(t *testing.T, entry Entry, contents string) (Entry, string) {
	t.Helper()
	t.Setenv("XDG_DATA_HOME", filepath.Join(t.TempDir(), "data"))
	xdgpathReset()

	srcPath := filepath.Join(t.TempDir(), "model.gguf")
	if err := os.WriteFile(srcPath, []byte(contents), 0o644); err != nil {
		t.Fatal(err)
	}
	return entry, srcPath
}

func TestImportRecordsTimestamp(t *testing.T) {
	entry, srcPath := importFixture(t,
		Entry{Name: "m", Publisher: "p", Repo: "r", File: "model.gguf"}, "data")

	meta, err := Import(entry, srcPath)
	if err != nil {
		t.Fatalf("Import: %v", err)
	}

	// imported_at is a timestamp, not the source filename.
	if _, err := time.Parse(time.RFC3339, meta.ImportedAt); err != nil {
		t.Errorf("imported_at = %q, want an RFC3339 timestamp: %v", meta.ImportedAt, err)
	}

	// It survives the sidecar round trip.
	reloaded, err := loadMeta(entry.MetaPath())
	if err != nil {
		t.Fatalf("loadMeta: %v", err)
	}
	if reloaded.ImportedAt != meta.ImportedAt {
		t.Errorf("reloaded imported_at = %q, want %q", reloaded.ImportedAt, meta.ImportedAt)
	}
	if reloaded.Size != meta.Size || reloaded.SHA256 != meta.SHA256 {
		t.Errorf("sidecar round trip lost fields: %+v", reloaded)
	}
}

// SHA-256 of "data".
const dataHash = "3a6eb0790f39ac87c94f3856b2dd2c5d110e6811602261a9a923d3bb23adc8b7"

func TestImportRejectsRegistryHashMismatch(t *testing.T) {
	entry, srcPath := importFixture(t,
		Entry{Name: "m", Publisher: "p", Repo: "r", File: "model.gguf",
			SHA256: "0000000000000000000000000000000000000000000000000000000000000000"}, "data")

	if _, err := Import(entry, srcPath); !errors.Is(err, ErrHashMismatch) {
		t.Fatalf("Import err = %v, want ErrHashMismatch", err)
	}
	if entry.Exists() {
		t.Error("a rejected model must not be left in the store")
	}
}

func TestImportAcceptsMatchingRegistryHash(t *testing.T) {
	entry, srcPath := importFixture(t,
		Entry{Name: "m", Publisher: "p", Repo: "r", File: "model.gguf", SHA256: dataHash}, "data")

	meta, err := Import(entry, srcPath)
	if err != nil {
		t.Fatalf("Import: %v", err)
	}
	if meta.SHA256 != dataHash {
		t.Errorf("sha256 = %q, want %q", meta.SHA256, dataHash)
	}
}

// A second import over an occupied destination must not record the
// source's hash for bytes that were never written there.
func TestImportRejectsDifferentFileAtDestination(t *testing.T) {
	entry, srcPath := importFixture(t,
		Entry{Name: "m", Publisher: "p", Repo: "r", File: "model.gguf"}, "original")

	if _, err := Import(entry, srcPath); err != nil {
		t.Fatalf("first Import: %v", err)
	}

	otherSrc := filepath.Join(t.TempDir(), "other.gguf")
	if err := os.WriteFile(otherSrc, []byte("different bytes"), 0o644); err != nil {
		t.Fatal(err)
	}

	if _, err := Import(entry, otherSrc); !errors.Is(err, ErrHashMismatch) {
		t.Fatalf("second Import err = %v, want ErrHashMismatch", err)
	}

	// The sidecar must still describe what is actually on disk.
	ok, _, err := Verify(entry)
	if err != nil {
		t.Fatalf("Verify: %v", err)
	}
	if !ok {
		t.Error("store left inconsistent after a rejected import")
	}
}

// Re-importing the identical file is a no-op that refreshes metadata.
func TestImportIdenticalFileAtDestination(t *testing.T) {
	entry, srcPath := importFixture(t,
		Entry{Name: "m", Publisher: "p", Repo: "r", File: "model.gguf"}, "data")

	if _, err := Import(entry, srcPath); err != nil {
		t.Fatalf("first Import: %v", err)
	}

	otherSrc := filepath.Join(t.TempDir(), "copy.gguf")
	if err := os.WriteFile(otherSrc, []byte("data"), 0o644); err != nil {
		t.Fatal(err)
	}

	meta, err := Import(entry, otherSrc)
	if err != nil {
		t.Fatalf("re-import of identical bytes: %v", err)
	}
	if meta.SHA256 != dataHash {
		t.Errorf("sha256 = %q, want %q", meta.SHA256, dataHash)
	}
}

// Model paths and names may contain quotes or backslashes; the sidecar
// must stay parseable rather than truncating at the first quote.
func TestMetaRoundTripEscaping(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "meta.json")

	m := &ModelMeta{
		Name:       `weird "name"`,
		Publisher:  `pub\lisher`,
		Repo:       `repo "with" quotes`,
		File:       `file\name.gguf`,
		SHA256:     dataHash,
		Size:       12345,
		Source:     "import",
		ImportedAt: time.Now().UTC().Format(time.RFC3339),
	}

	if err := writeMeta(path, m); err != nil {
		t.Fatalf("writeMeta: %v", err)
	}

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !json.Valid(raw) {
		t.Fatalf("writeMeta produced invalid JSON:\n%s", raw)
	}

	got, err := loadMeta(path)
	if err != nil {
		t.Fatalf("loadMeta: %v", err)
	}
	if *got != *m {
		t.Errorf("round trip mismatch:\n got %+v\nwant %+v", *got, *m)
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
