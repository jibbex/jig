package index

// Chunker splits documents into size-bounded, overlapping chunks so a
// document larger than the embedding model's window is still indexable.
type Chunker struct {
	MaxChars int
	Overlap  int
}

// DefaultChunker returns a chunker sized for small embedding models.
func DefaultChunker() Chunker {
	return Chunker{MaxChars: 1500, Overlap: 150}
}

// Split partitions text into chunks of at most MaxChars characters,
// each sharing Overlap characters with its successor. A fixed window is
// used: a simple, deterministic first cut rather than a semantic split.
func (c Chunker) Split(text string) []string {
	if text == "" {
		return nil
	}
	if c.MaxChars <= 0 || len(text) <= c.MaxChars {
		return []string{text}
	}

	step := c.MaxChars - c.Overlap
	if step <= 0 {
		step = c.MaxChars
	}

	var chunks []string
	for start := 0; start < len(text); start += step {
		end := start + c.MaxChars
		if end > len(text) {
			end = len(text)
		}
		chunks = append(chunks, text[start:end])
	}
	return chunks
}
