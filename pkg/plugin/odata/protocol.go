package odata

import (
	"bytes"
	"encoding/json"
	"net/http"
	"strings"
)

// Protocol tells which syntax and formats an OData service uses. V2 and V3 share the same filter syntax
type Protocol int

const (
	ProtocolUnknown Protocol = iota
	ProtocolLegacy
	ProtocolV4
)

const (
	headerVersionV4     = "OData-Version"
	headerVersionLegacy = "DataServiceVersion"
)

func (protocol Protocol) String() string {
	switch protocol {
	case ProtocolLegacy:
		return "V2/V3"
	case ProtocolV4:
		return "V4"
	default:
		return "unknown"
	}
}

// DetectProtocol derives the protocol from the format of a response and falls back to the version header
func DetectProtocol(header http.Header, bodyBytes []byte) Protocol {
	if protocol := protocolFromFormat(bodyBytes); protocol != ProtocolUnknown {
		return protocol
	}
	return protocolFromHeader(header)
}

// IsMarkup tells whether a response contains XML or HTML instead of JSON
func IsMarkup(bodyBytes []byte) bool {
	return bytes.HasPrefix(trimStart(bodyBytes), []byte("<"))
}

func protocolFromHeader(header http.Header) Protocol {
	if header.Get(headerVersionV4) != "" {
		return ProtocolV4
	}
	if header.Get(headerVersionLegacy) != "" {
		return ProtocolLegacy
	}
	return ProtocolUnknown
}

func protocolFromFormat(bodyBytes []byte) Protocol {
	content := trimStart(bodyBytes)
	if IsMarkup(content) {
		return protocolFromMarkup(content)
	}
	decoder := json.NewDecoder(bytes.NewReader(content))
	if token, err := decoder.Token(); err != nil || token != json.Delim('{') {
		return ProtocolUnknown
	}
	for decoder.More() {
		token, err := decoder.Token()
		if err != nil {
			return ProtocolUnknown
		}
		key, _ := token.(string)
		if protocol := protocolFromKey(key); protocol != ProtocolUnknown {
			return protocol
		}
		var value json.RawMessage
		if err := decoder.Decode(&value); err != nil {
			return ProtocolUnknown
		}
		if key == "error" {
			return protocolFromError(value)
		}
	}
	return ProtocolUnknown
}

func protocolFromKey(key string) Protocol {
	switch {
	case strings.HasPrefix(key, "@"):
		return ProtocolV4
	case key == "d", strings.HasPrefix(key, "odata."):
		return ProtocolLegacy
	default:
		return ProtocolUnknown
	}
}

func protocolFromError(value json.RawMessage) Protocol {
	var body errorBody
	if err := json.Unmarshal(value, &body); err != nil {
		return ProtocolUnknown
	}
	switch message := trimStart(body.Message); {
	case bytes.HasPrefix(message, []byte("{")):
		return ProtocolLegacy
	case bytes.HasPrefix(message, []byte(`"`)):
		return ProtocolV4
	default:
		return ProtocolUnknown
	}
}

func protocolFromMarkup(content []byte) Protocol {
	start := content[:min(len(content), 4096)]
	switch {
	case bytes.Contains(start, []byte("http://schemas.microsoft.com/ado/")):
		return ProtocolLegacy
	case bytes.Contains(start, []byte("http://docs.oasis-open.org/odata/")):
		return ProtocolV4
	default:
		return ProtocolUnknown
	}
}

func trimStart(bodyBytes []byte) []byte {
	return bytes.TrimLeft(bytes.TrimPrefix(bodyBytes, []byte("\xef\xbb\xbf")), " \t\r\n")
}
