package llamacpp

import (
	"fmt"
	"strings"
)

// parseManifestJSON parses a build manifest JSON. We use a simple
// recursive descent approach since the manifest has a known, flat
// structure with two nested string→string maps.
func parseManifestJSON(data string) (*Manifest, error) {
	m := &Manifest{
		CMakeFlags:    make(map[string]string),
		OneAPIVersion: make(map[string]string),
	}

	// Tokenize: find all "key": "value" and "key": { ... } pairs.
	// We process the string character by character.
	s := data
	for {
		// Find next quoted key
		keyStart := strings.Index(s, "\"")
		if keyStart < 0 {
			break
		}
		keyEnd := strings.Index(s[keyStart+1:], "\"")
		if keyEnd < 0 {
			break
		}
		key := s[keyStart+1 : keyStart+1+keyEnd]
		rest := s[keyStart+1+keyEnd+1:]

		// Skip whitespace and expect colon
		rest = strings.TrimLeft(rest, " \t\n\r")
		if len(rest) == 0 || rest[0] != ':' {
			s = rest
			continue
		}
		rest = rest[1:]
		rest = strings.TrimLeft(rest, " \t\n\r")

		if len(rest) > 0 && rest[0] == '{' {
			// Parse nested object: { "k": "v", "k2": "v2" }
			obj, consumed := parseJSONObject(rest)
			for k, v := range obj {
				switch key {
				case "cmake_flags":
					m.CMakeFlags[k] = v
				case "oneapi_version":
					m.OneAPIVersion[k] = v
				}
			}
			s = rest[consumed:]
		} else if len(rest) > 0 && rest[0] == '"' {
			// String value
			valEnd := strings.Index(rest[1:], "\"")
			if valEnd < 0 {
				break
			}
			val := rest[1 : 1+valEnd]
			s = rest[1+valEnd+1:]

			switch key {
			case "llama_cpp_rev":
				m.LlamaCppRev = val
			case "llama_cpp_tag":
				m.LlamaCppTag = val
			case "compiler_version":
				m.CompilerVer = val
			case "build_time":
				m.BuildTime = val
			case "build_hash":
				m.BuildHash = val
			case "toolchain_hash":
				m.ToolchainHash = val
			case "output_dir":
				m.OutputDir = val
			}
		} else {
			s = rest
		}
	}

	return m, nil
}

// parseJSONObject parses a { "k": "v", ... } object and returns
// the map and the number of characters consumed (including braces).
func parseJSONObject(s string) (map[string]string, int) {
	m := make(map[string]string)
	if len(s) == 0 || s[0] != '{' {
		return m, 0
	}

	i := 1
	for i < len(s) {
		// Skip whitespace
		for i < len(s) && (s[i] == ' ' || s[i] == '\t' || s[i] == '\n' || s[i] == '\r') {
			i++
		}
		if i >= len(s) || s[i] == '}' {
			i++
			break
		}

		// Expect quoted key
		if s[i] != '"' {
			i++
			continue
		}
		keyStart := i + 1
		keyEnd := strings.Index(s[keyStart:], "\"")
		if keyEnd < 0 {
			break
		}
		key := s[keyStart : keyStart+keyEnd]
		i = keyStart + keyEnd + 1

		// Skip to colon
		for i < len(s) && s[i] != ':' {
			i++
		}
		i++ // skip colon

		// Skip whitespace
		for i < len(s) && (s[i] == ' ' || s[i] == '\t' || s[i] == '\n' || s[i] == '\r') {
			i++
		}

		// Expect quoted value
		if i >= len(s) || s[i] != '"' {
			continue
		}
		valStart := i + 1
		valEnd := strings.Index(s[valStart:], "\"")
		if valEnd < 0 {
			break
		}
		val := s[valStart : valStart+valEnd]
		m[key] = val
		i = valStart + valEnd + 1

		// Skip comma
		for i < len(s) && (s[i] == ' ' || s[i] == '\t' || s[i] == '\n' || s[i] == '\r' || s[i] == ',') {
			i++
		}
	}

	return m, i
}

// manifestToJSON serializes a manifest to JSON.
func manifestToJSON(m *Manifest) string {
	var b strings.Builder
	b.WriteString("{\n")

	b.WriteString("  \"llama_cpp_rev\": ")
	b.WriteString(jsonString(m.LlamaCppRev))
	b.WriteString(",\n")

	b.WriteString("  \"llama_cpp_tag\": ")
	b.WriteString(jsonString(m.LlamaCppTag))
	b.WriteString(",\n")

	b.WriteString("  \"cmake_flags\": ")
	b.WriteString(jsonMap(m.CMakeFlags))
	b.WriteString(",\n")

	b.WriteString("  \"oneapi_version\": ")
	b.WriteString(jsonMap(m.OneAPIVersion))
	b.WriteString(",\n")

	b.WriteString("  \"compiler_version\": ")
	b.WriteString(jsonString(m.CompilerVer))
	b.WriteString(",\n")

	b.WriteString("  \"build_time\": ")
	b.WriteString(jsonString(m.BuildTime))
	b.WriteString(",\n")

	b.WriteString("  \"build_hash\": ")
	b.WriteString(jsonString(m.BuildHash))
	b.WriteString(",\n")

	b.WriteString("  \"toolchain_hash\": ")
	b.WriteString(jsonString(m.ToolchainHash))
	b.WriteString(",\n")

	b.WriteString("  \"output_dir\": ")
	b.WriteString(jsonString(m.OutputDir))
	b.WriteString("\n")

	b.WriteString("}\n")
	return b.String()
}

func jsonString(s string) string {
	return fmt.Sprintf("\"%s\"", s)
}

func jsonMap(m map[string]string) string {
	if len(m) == 0 {
		return "{}"
	}
	var b strings.Builder
	b.WriteString("{")
	first := true
	for k, v := range m {
		if !first {
			b.WriteString(", ")
		}
		first = false
		b.WriteString(fmt.Sprintf("\"%s\": \"%s\"", k, v))
	}
	b.WriteString("}")
	return b.String()
}
