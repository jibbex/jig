package index

import (
	"strings"
	"testing"
)

func TestChunkerNoSplit(t *testing.T) {
	c := Chunker{MaxChars: 100, Overlap: 10}
	if got := c.Split("short"); len(got) != 1 || got[0] != "short" {
		t.Errorf("Split(short) = %v", got)
	}
	if got := c.Split(""); got != nil {
		t.Errorf("Split(empty) = %v, want nil", got)
	}
}

func TestChunkerBounds(t *testing.T) {
	c := Chunker{MaxChars: 10, Overlap: 3}
	text := strings.Repeat("abcdefghij", 10) // 100 chars
	chunks := c.Split(text)

	if chunks[0] != text[:10] {
		t.Errorf("first chunk = %q, want %q", chunks[0], text[:10])
	}
	if !strings.HasSuffix(text, chunks[len(chunks)-1]) {
		t.Errorf("last chunk %q is not a suffix of text", chunks[len(chunks)-1])
	}
	for _, ch := range chunks {
		if len(ch) > c.MaxChars {
			t.Errorf("chunk len %d exceeds %d", len(ch), c.MaxChars)
		}
	}
}

func TestChunkerOverlap(t *testing.T) {
	c := Chunker{MaxChars: 10, Overlap: 4}
	chunks := c.Split("0123456789ABCDEFGHIJ") // 20 chars, step 6
	if len(chunks) != 4 {
		t.Fatalf("len = %d, want 4: %v", len(chunks), chunks)
	}
	if chunks[0] != "0123456789" || chunks[1] != "6789ABCDEF" {
		t.Errorf("chunks = %v", chunks)
	}
}
