package odata

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestDetectProtocol(t *testing.T) {
	tables := []struct {
		name     string
		header   map[string]string
		body     string
		expected Protocol
	}{
		{name: "V4 result", body: `{"@odata.context":"$metadata#Orders","value":[]}`, expected: ProtocolV4},
		{name: "V4.01 result without prefix", body: `{"@context":"$metadata#Orders","value":[]}`, expected: ProtocolV4},
		{name: "V4 result without context", body: `{"value":[{"d":1}],"@odata.nextLink":"Orders?$skiptoken=1"}`, expected: ProtocolV4},
		{name: "V4 error", body: `{"error":{"code":"","message":"Syntax error"}}`, expected: ProtocolV4},
		{name: "V3 light result", body: `{"odata.metadata":"$metadata#Orders","value":[]}`, expected: ProtocolLegacy},
		{name: "V3 light error", body: `{"odata.error":{"code":"","message":{"lang":"en","value":"Syntax error"}}}`, expected: ProtocolLegacy},
		{name: "V2 result", body: `{"d":{"results":[]}}`, expected: ProtocolLegacy},
		{name: "V2 result as array", body: `{"d":[]}`, expected: ProtocolLegacy},
		{name: "V2 error", body: `{"error":{"code":"","message":{"lang":"en","value":"Syntax error"}}}`, expected: ProtocolLegacy},
		{name: "V2 feed", body: `<?xml version="1.0"?><feed xmlns:d="http://schemas.microsoft.com/ado/2007/08/dataservices"/>`, expected: ProtocolLegacy},
		{name: "V4 feed", body: `<?xml version="1.0"?><feed xmlns:m="http://docs.oasis-open.org/odata/ns/metadata"/>`, expected: ProtocolV4},
		{name: "byte order mark", body: "\xef\xbb\xbf" + ` {"d":[]}`, expected: ProtocolLegacy},
		{name: "format wins over header", header: map[string]string{"OData-Version": "4.0"}, body: `{"d":[]}`, expected: ProtocolLegacy},
		{name: "V4 header", header: map[string]string{"OData-Version": "4.0"}, body: `{"value":[]}`, expected: ProtocolV4},
		{name: "legacy header", header: map[string]string{"DataServiceVersion": "1.0;"}, expected: ProtocolLegacy},
		{name: "result without hint", body: `{"value":[{"@odata.context":"nested"}]}`},
		{name: "error without message", body: `{"error":{"code":"42"}}`},
		{name: "error as text", body: `{"error":"not found"}`},
		{name: "HTML", body: `<html></html>`},
		{name: "array", body: `[{"d":1}]`},
		{name: "incomplete JSON", body: `{"value":[`},
		{name: "JSON cut off within a key", body: `{"val`},
		{name: "empty"},
	}
	for _, table := range tables {
		t.Run(table.name, func(t *testing.T) {
			header := http.Header{}
			for name, value := range table.header {
				header.Set(name, value)
			}
			require.Equal(t, table.expected, DetectProtocol(header, []byte(table.body)))
		})
	}
}

func TestProtocolString(t *testing.T) {
	require.Equal(t, "unknown", ProtocolUnknown.String())
	require.Equal(t, "V2/V3", ProtocolLegacy.String())
	require.Equal(t, "V4", ProtocolV4.String())
}
