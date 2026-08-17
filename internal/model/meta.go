package model

import (
	"fmt"
	"strings"
)

func metaToJSON(m *ModelMeta) string {
	var b strings.Builder
	b.WriteString("{\n")
	b.WriteString(fmt.Sprintf("  \"name\": \"%s\",\n", m.Name))
	b.WriteString(fmt.Sprintf("  \"publisher\": \"%s\",\n", m.Publisher))
	b.WriteString(fmt.Sprintf("  \"repo\": \"%s\",\n", m.Repo))
	b.WriteString(fmt.Sprintf("  \"file\": \"%s\",\n", m.File))
	b.WriteString(fmt.Sprintf("  \"sha256\": \"%s\",\n", m.SHA256))
	b.WriteString(fmt.Sprintf("  \"size\": %d,\n", m.Size))
	b.WriteString(fmt.Sprintf("  \"source\": \"%s\",\n", m.Source))
	b.WriteString(fmt.Sprintf("  \"imported_at\": \"%s\"\n", m.ImportedAt))
	b.WriteString("}\n")
	return b.String()
}

func loadMeta(path string) (*ModelMeta, error) {
	data, err := readFile(path)
	if err != nil {
		return nil, err
	}
	return parseMetaJSON(data), nil
}

func parseMetaJSON(data string) *ModelMeta {
	m := &ModelMeta{}
	for _, line := range strings.Split(data, "\n") {
		line = strings.TrimSpace(line)
		if line == "{" || line == "}" || line == "" {
			continue
		}
		if idx := strings.Index(line, "\":"); idx > 0 {
			key := strings.Trim(line[:idx+1], "\"")
			val := strings.TrimSpace(line[idx+2:])
			val = strings.TrimSuffix(val, ",")
			val = strings.Trim(val, "\"")
			switch key {
			case "name":
				m.Name = val
			case "publisher":
				m.Publisher = val
			case "repo":
				m.Repo = val
			case "file":
				m.File = val
			case "sha256":
				m.SHA256 = val
			case "size":
				m.Size = parseInt64(val)
			case "source":
				m.Source = val
			case "imported_at":
				m.ImportedAt = val
			}
		}
	}
	return m
}

func parseInt64(s string) int64 {
	var n int64
	for _, c := range s {
		if c < '0' || c > '9' {
			break
		}
		n = n*10 + int64(c-'0')
	}
	return n
}
