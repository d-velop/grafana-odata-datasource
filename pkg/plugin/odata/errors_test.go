package odata

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestErrorMessage(t *testing.T) {
	tables := []struct {
		name     string
		body     string
		expected string
	}{
		{
			name:     "V4",
			body:     `{"error":{"code":"","message":"Syntax error at position 20.","innererror":{"stacktrace":"internal"}}}`,
			expected: "Syntax error at position 20.",
		},
		{
			name:     "V2 and V3 verbose",
			body:     `{"error":{"code":"","message":{"lang":"en-US","value":"Syntax error at position 20."},"innererror":{"stacktrace":"internal"}}}`,
			expected: "Syntax error at position 20.",
		},
		{
			name:     "V3 light",
			body:     `{"odata.error":{"code":"","message":{"lang":"en-US","value":"Syntax error at position 20."}}}`,
			expected: "Syntax error at position 20.",
		},
		{
			name:     "byte order mark and line breaks",
			body:     "\xef\xbb\xbf" + `{"error":{"message":"first line\r\n  second line"}}`,
			expected: "first line second line",
		},
		{
			name:     "long message",
			body:     `{"error":{"message":"` + strings.Repeat("ä", 600) + `"}}`,
			expected: strings.Repeat("ä", 500) + "...",
		},
		{name: "HTML", body: `<!DOCTYPE html><html><body>Runtime Error</body></html>`},
		{name: "error without message", body: `{"error":{"code":"42"}}`},
		{name: "error as text", body: `{"error":"not found"}`},
		{name: "null message", body: `{"error":{"message":null}}`},
		{name: "other JSON", body: `{"value":[]}`},
		{name: "empty", body: ``},
	}
	for _, table := range tables {
		t.Run(table.name, func(t *testing.T) {
			require.Equal(t, table.expected, ErrorMessage([]byte(table.body)))
		})
	}
}
