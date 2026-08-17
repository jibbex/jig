package model

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

// progressStep is the download-progress report interval.
const progressStep = 64 << 20 // 64 MiB

// hfBase returns the Hugging Face base URL, overridable through
// HF_ENDPOINT for mirrors and reproducible, network-isolated pulls.
func hfBase() string {
	if e := os.Getenv("HF_ENDPOINT"); e != "" {
		return strings.TrimRight(e, "/")
	}
	return "https://huggingface.co"
}

// downloadURL builds the resolve URL for an entry's declared source.
func downloadURL(entry Entry) (string, error) {
	switch entry.Source {
	case "huggingface", "":
		return fmt.Sprintf("%s/%s/%s/resolve/main/%s", hfBase(), entry.Publisher, entry.Repo, entry.File), nil
	default:
		return "", fmt.Errorf("unsupported source %q for model %q", entry.Source, entry.Name)
	}
}

// Pull downloads a model from its declared source and imports it. The
// download lands in a temporary file beside the final path so Import
// can hard-link instead of copy; the temporary file is removed
// afterwards. progress, when non-nil, receives byte-count reports as
// the download streams.
func Pull(entry Entry, progress io.Writer) (*ModelMeta, error) {
	url, err := downloadURL(entry)
	if err != nil {
		return nil, err
	}

	tmp := entry.ResolvePath() + ".download"
	if err := os.MkdirAll(filepath.Dir(tmp), 0o755); err != nil {
		return nil, fmt.Errorf("create model dir: %w", err)
	}
	if err := download(url, tmp, progress); err != nil {
		os.Remove(tmp)
		return nil, err
	}
	defer os.Remove(tmp)

	// Import hashes the downloaded bytes and rejects a mismatch with the
	// registry's declared sha256 before linking, so a corrupt download
	// never enters the store.
	return Import(entry, tmp)
}

// download streams url to dst, creating dst only after a successful
// response, and reports progress to progress (nil = silent).
func download(url, dst string, progress io.Writer) error {
	resp, err := http.Get(url)
	if err != nil {
		return fmt.Errorf("download %s: %w", url, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("download %s: HTTP %d", url, resp.StatusCode)
	}

	f, err := os.Create(dst)
	if err != nil {
		return fmt.Errorf("create %s: %w", dst, err)
	}
	defer f.Close()

	if progress == nil {
		_, err = io.Copy(f, resp.Body)
	} else {
		_, err = copyProgress(f, resp.Body, progress)
	}
	if err != nil {
		return fmt.Errorf("download %s: %w", url, err)
	}
	return nil
}

// copyProgress copies src to dst, writing a report to progress every
// progressStep bytes.
func copyProgress(dst io.Writer, src io.Reader, progress io.Writer) (int64, error) {
	var written int64
	next := int64(progressStep)
	buf := make([]byte, 32<<10)

	for {
		n, rerr := src.Read(buf)
		if n > 0 {
			if _, werr := dst.Write(buf[:n]); werr != nil {
				return written, werr
			}
			written += int64(n)
			if written >= next {
				fmt.Fprintf(progress, "  %d MiB\n", written>>20)
				next += progressStep
			}
		}
		if rerr == io.EOF {
			return written, nil
		}
		if rerr != nil {
			return written, rerr
		}
	}
}
