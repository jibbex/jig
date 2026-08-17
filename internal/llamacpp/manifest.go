package llamacpp

import (
	"encoding/json"
	"fmt"
)

// parseManifestJSON parses a build manifest. The Manifest field tags
// define the wire format; nothing here needs to know it.
func parseManifestJSON(data string) (*Manifest, error) {
	m := &Manifest{}
	if err := json.Unmarshal([]byte(data), m); err != nil {
		return nil, err
	}
	if m.CMakeFlags == nil {
		m.CMakeFlags = make(map[string]string)
	}
	if m.OneAPIVersion == nil {
		m.OneAPIVersion = make(map[string]string)
	}
	return m, nil
}

// manifestToJSON serialises a manifest.
func manifestToJSON(m *Manifest) (string, error) {
	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return "", fmt.Errorf("marshal manifest: %w", err)
	}
	return string(data) + "\n", nil
}
