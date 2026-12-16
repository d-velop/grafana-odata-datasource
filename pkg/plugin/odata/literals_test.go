package odata

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestFilterLiteral_Legacy(t *testing.T) {
	const guid = "12345678-1234-1234-1234-123456789abc"
	tables := []struct {
		propertyType string
		value        string
		expected     string
	}{
		{EdmDateTime, "2022-04-21T12:30:50Z", "datetime'2022-04-21T12:30:50'"},
		{EdmDateTime, "2022-04-21T12:30:50+02:00", "datetime'2022-04-21T10:30:50'"},
		{EdmDateTime, "2022-04-21T12:30:50.123Z", "datetime'2022-04-21T12:30:50.123'"},
		{EdmDateTime, "2022-04-21T12:30:50", "datetime'2022-04-21T12:30:50'"},
		{EdmDateTime, "2022-04-21", "datetime'2022-04-21T00:00:00'"},
		{EdmDateTime, "datetime'2022-04-21T12:30:50'", "datetime'2022-04-21T12:30:50'"},
		{EdmDateTimeOffset, "2022-04-21T12:30:50Z", "datetimeoffset'2022-04-21T12:30:50Z'"},
		{EdmDateTimeOffset, "2022-04-21T12:30:50+02:00", "datetimeoffset'2022-04-21T12:30:50+02:00'"},
		{EdmDateTimeOffset, "datetimeoffset'2022-04-21T12:30:50Z'", "datetimeoffset'2022-04-21T12:30:50Z'"},
		{EdmInt64, "-42", "-42L"},
		{EdmInt64, "42L", "42L"},
		{EdmDecimal, "12.34", "12.34M"},
		{EdmDecimal, "12.34m", "12.34m"},
		{EdmSingle, "0.15", "0.15f"},
		{EdmSingle, "0.15f", "0.15f"},
		{EdmDouble, "1.5E+10", "1.5E+10d"},
		{EdmDouble, "INF", "INF"},
		{EdmGuid, guid, "guid'" + guid + "'"},
		{EdmGuid, "guid'" + guid + "'", "guid'" + guid + "'"},
		{EdmInt32, "5", "5"},
		{EdmBoolean, "true", "true"},
		{EdmString, "Hello", "'Hello'"},
		{EdmDateTime, "null", "null"},
		{EdmInt64, "null", "null"},
		{EdmGuid, "null", "null"},
	}
	for _, table := range tables {
		t.Run(table.propertyType+" "+table.value, func(t *testing.T) {
			require.Equal(t, table.expected, FilterLiteral(table.value, table.propertyType, FilterSyntax{ProtocolLegacy, time.UTC}))
		})
	}
}

func TestFilterLiteral_OtherProtocolsKeepTheValue(t *testing.T) {
	for _, protocol := range []Protocol{ProtocolUnknown, ProtocolV4} {
		for _, propertyType := range []string{EdmDateTime, EdmDateTimeOffset, EdmInt64, EdmDecimal, EdmSingle, EdmDouble, EdmGuid, EdmDate} {
			require.Equal(t, "any value", FilterLiteral("any value", propertyType, FilterSyntax{protocol, time.UTC}))
		}
		require.Equal(t, "'any value'", FilterLiteral("any value", EdmString, FilterSyntax{protocol, time.UTC}))
	}
}

func TestFilterLiteral_Apostrophes(t *testing.T) {
	tables := []struct {
		name     string
		value    string
		expected string
	}{
		{"single apostrophe is doubled", "B's Beverages", "'B''s Beverages'"},
		{"doubled apostrophe is kept", "B''s Beverages", "'B''s Beverages'"},
		{"even count is kept", "a' or CompanyName eq 'b", "'a' or CompanyName eq 'b'"},
		{"lone apostrophe is doubled next to a doubled one", "B''s O'Neil", "'B''s O''Neil'"},
		{"three apostrophes in a row are kept", "a'''b", "'a'''b'"},
		{"apostrophe at the start", "'s-Hertogenbosch", "'''s-Hertogenbosch'"},
		{"apostrophe at the end", "Smiths'", "'Smiths'''"},
		{"value without apostrophes", "Hello", "'Hello'"},
	}
	for _, table := range tables {
		t.Run(table.name, func(t *testing.T) {
			for _, protocol := range []Protocol{ProtocolUnknown, ProtocolLegacy, ProtocolV4} {
				require.Equal(t, table.expected, FilterLiteral(table.value, EdmString, FilterSyntax{protocol, time.UTC}))
			}
		})
	}
}

func TestFilterLiteral_TimeZoneOfDateTime(t *testing.T) {
	zurich, err := time.LoadLocation("Europe/Zurich")
	require.NoError(t, err)
	tables := []struct {
		name         string
		propertyType string
		value        string
		expected     string
	}{
		{"summer", EdmDateTime, "2020-06-02T12:30:00Z", "datetime'2020-06-02T14:30:00'"},
		{"winter", EdmDateTime, "2020-02-02T12:30:00Z", "datetime'2020-02-02T13:30:00'"},
		{"entered without time zone", EdmDateTime, "2020-06-02T12:30:00", "datetime'2020-06-02T12:30:00'"},
		{"entered without time", EdmDateTime, "2020-06-02", "datetime'2020-06-02T00:00:00'"},
		{"entered as literal", EdmDateTime, "datetime'2020-06-02T12:30:00'", "datetime'2020-06-02T12:30:00'"},
		{"DateTimeOffset", EdmDateTimeOffset, "2020-06-02T12:30:00Z", "datetimeoffset'2020-06-02T12:30:00Z'"},
		{"DateTimeOffset without time zone", EdmDateTimeOffset, "2020-06-02T12:30:00", "datetimeoffset'2020-06-02T12:30:00Z'"},
	}
	for _, table := range tables {
		t.Run(table.name, func(t *testing.T) {
			require.Equal(t, table.expected, FilterLiteral(table.value, table.propertyType, FilterSyntax{ProtocolLegacy, zurich}))
		})
	}
}
