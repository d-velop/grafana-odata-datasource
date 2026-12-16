package odata

import (
	"encoding/json"
	"strings"
)

const maxErrorMessageLength = 500

type errorResponse struct {
	Error      *errorBody `json:"error"`
	ErrorLight *errorBody `json:"odata.error"`
}

type errorBody struct {
	Message json.RawMessage `json:"message"`
}

// ErrorMessage extracts the human-readable message from an OData V2, V3 or V4 error response
func ErrorMessage(bodyBytes []byte) string {
	var response errorResponse
	if err := json.Unmarshal(trimStart(bodyBytes), &response); err != nil {
		return ""
	}
	body := response.Error
	if body == nil {
		body = response.ErrorLight
	}
	if body == nil {
		return ""
	}
	return shorten(messageText(body.Message))
}

func messageText(message json.RawMessage) string {
	var text string
	if err := json.Unmarshal(message, &text); err == nil {
		return text
	}
	var localized struct {
		Value string `json:"value"`
	}
	if err := json.Unmarshal(message, &localized); err == nil {
		return localized.Value
	}
	return ""
}

func shorten(text string) string {
	runes := []rune(strings.Join(strings.Fields(text), " "))
	if len(runes) <= maxErrorMessageLength {
		return string(runes)
	}
	return string(runes[:maxErrorMessageLength]) + "..."
}
