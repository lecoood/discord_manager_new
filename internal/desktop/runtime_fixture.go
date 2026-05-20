package desktop

import (
	"encoding/json"
	"path/filepath"
	"strings"
)

func sanitizeRuntimeFixture(relativePath string, data []byte, fallback string) string {
	switch filepath.Ext(relativePath) {
	case ".json":
		trimmed := strings.TrimSpace(string(data))
		if trimmed == "" {
			return fallback
		}
		if json.Valid([]byte(trimmed)) {
			return string(data)
		}
		return fallback
	case ".ndjson":
		sanitized, validCount, _ := sanitizeNDJSON(string(data))
		if validCount == 0 {
			if strings.TrimSpace(string(data)) == "" {
				return ""
			}
			return fallback
		}
		return sanitized
	default:
		return string(data)
	}
}

func sanitizeNDJSON(input string) (string, int, int) {
	lines := strings.Split(strings.ReplaceAll(input, "\r\n", "\n"), "\n")
	validLines := make([]string, 0, len(lines))
	invalidCount := 0

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		if !json.Valid([]byte(trimmed)) {
			invalidCount++
			continue
		}
		validLines = append(validLines, trimmed)
	}

	return strings.Join(validLines, "\n"), len(validLines), invalidCount
}
