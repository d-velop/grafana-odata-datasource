package odata

import (
	"math"
	"testing"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/data"
	"github.com/stretchr/testify/require"
)

func TestParseTime(t *testing.T) {
	defaultTime := time.Date(2023, time.January, 1, 0, 0, 0, 0, time.UTC)
	testCases := []struct {
		name          string
		input         string
		expectedError error
		expectedTime  time.Time
	}{
		{
			name:         "OData V2",
			input:        "/Date(1672531200000)/",
			expectedTime: defaultTime,
		},
		{
			name:         "OData V2 with positive offset minutes",
			input:        "/Date(1672531200000+0060)/",
			expectedTime: defaultTime.Add(-1 * time.Hour),
		},
		{
			name:         "OData V2 with negative offset minutes",
			input:        "/Date(1672531200000-0060)/",
			expectedTime: defaultTime.Add(1 * time.Hour),
		},
		{
			name:         "OData V2 of a real service (Atom shows 2020-06-02T14:30:37.97+02:00)",
			input:        "/Date(1591108237970+0120)/",
			expectedTime: time.Date(2020, time.June, 2, 12, 30, 37, 970000000, time.UTC),
		},
		{
			name:         "OData V2 before 1970",
			input:        "/Date(-664761600000)/",
			expectedTime: time.Date(1948, time.December, 8, 0, 0, 0, 0, time.UTC),
		},
		{
			name:         "OData V2 before 1970 with offset",
			input:        "/Date(-664761600000-0120)/",
			expectedTime: time.Date(1948, time.December, 8, 2, 0, 0, 0, time.UTC),
		},
		{
			name:         "OData V3 without time zone but with fractional second",
			input:        "2014-09-30T14:56:24.6733333",
			expectedTime: time.Date(2014, time.September, 30, 14, 56, 24, 673333300, time.UTC),
		},
		{
			name:         "minimum date of .NET services",
			input:        "0001-01-01T00:00:00Z",
			expectedTime: time.Date(1, time.January, 1, 0, 0, 0, 0, time.UTC),
		},
		{
			name:         "OData V2 minimum date of .NET services",
			input:        "/Date(-62135596800000)/",
			expectedTime: time.Date(1, time.January, 1, 0, 0, 0, 0, time.UTC),
		},
		{
			name:         "RFC3389 base",
			input:        "2023-01-01T00:00:00Z",
			expectedTime: defaultTime,
		},
		{
			name:         "RFC3389 with fractional second",
			input:        "2023-01-01T00:00:00.000Z",
			expectedTime: defaultTime,
		},
		{
			name:         "RFC3389 with offset +01:00",
			input:        "2023-01-01T00:00:00+01:00",
			expectedTime: defaultTime.Add(-1 * time.Hour),
		},
		{
			name:         "RFC3389 with offset -01:00",
			input:        "2023-01-01T00:00:00-01:00",
			expectedTime: defaultTime.Add(1 * time.Hour),
		},
		{
			name:         "Datetime without time zone",
			input:        "2023-01-01T00:00:00",
			expectedTime: defaultTime,
		},
		{
			name:         "Date only",
			input:        "2023-01-01",
			expectedTime: defaultTime,
		},
	}
	for _, tc := range testCases {
		t.Run(tc.name+": "+tc.input, func(t *testing.T) {
			ts, err := parseTime(tc.input, time.UTC)
			require.NoError(t, err)
			require.Equal(t, tc.expectedTime.UTC(), ts.UTC())
		})
	}
}

func TestResponseMapping(t *testing.T) {
	testCases := []struct {
		name  string
		input string
	}{
		{
			name: "",
			input: `{
				"value": [
					{"test": "test"}
				]
			}`,
		},
		{
			name: "",
			input: `{
				"d": {
					"results": [
						{"test": "test"}
					]
				}
			}`,
		},
		{
			name: "",
			input: `{
				"d": [
					{"test": "test"}
				]
			}`,
		},
		{
			name: "",
			input: `{
				"results": [
					{"test": "test"}
				]
			}`,
		},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			page, err := MapToPage([]byte(tc.input))
			require.NoError(t, err)
			for _, entry := range page.Entries {
				object, ok := entry.(map[string]interface{})
				require.Equal(t, true, ok)
				require.Equal(t, "test", object["test"])
			}
		})
	}
}

func TestMapToPage_ReadsTheNextLinkOfEachVersion(t *testing.T) {
	testCases := []struct {
		name             string
		input            string
		expectedEntries  int
		expectedNextLink string
		expectedContext  string
	}{
		{
			name:             "V4",
			input:            `{"@odata.context":"$metadata#Orders","value":[{},{}],"@odata.nextLink":"Orders?$skiptoken=2"}`,
			expectedEntries:  2,
			expectedNextLink: "Orders?$skiptoken=2",
			expectedContext:  "$metadata#Orders",
		},
		{
			name:             "V4.01 without the odata prefix",
			input:            `{"@context":"$metadata#Orders","value":[{}],"@nextLink":"Orders?$skiptoken=1"}`,
			expectedEntries:  1,
			expectedNextLink: "Orders?$skiptoken=1",
			expectedContext:  "$metadata#Orders",
		},
		{
			name:             "V3",
			input:            `{"odata.metadata":"http://host/svc/$metadata#Orders","value":[{}],"odata.nextLink":"../svc/Orders?$skiptoken=1"}`,
			expectedEntries:  1,
			expectedNextLink: "../svc/Orders?$skiptoken=1",
			expectedContext:  "http://host/svc/$metadata#Orders",
		},
		{
			name:             "V2",
			input:            `{"d":{"results":[{},{},{}],"__next":"http://host/svc/Orders?$skiptoken=3"}}`,
			expectedEntries:  3,
			expectedNextLink: "http://host/svc/Orders?$skiptoken=3",
		},
		{
			name:            "last page",
			input:           `{"@odata.context":"$metadata#Orders","value":[{}]}`,
			expectedEntries: 1,
			expectedContext: "$metadata#Orders",
		},
		{
			name:             "empty link before a filled one",
			input:            `{"value":[],"@odata.nextLink":"","@nextLink":"Orders?$skiptoken=0"}`,
			expectedNextLink: "Orders?$skiptoken=0",
		},
		{
			name:  "link which is no text",
			input: `{"value":[],"@odata.nextLink":42,"@odata.context":true}`,
		},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			page, err := MapToPage([]byte(tc.input))

			// Assert
			require.NoError(t, err)
			require.Len(t, page.Entries, tc.expectedEntries)
			require.Equal(t, tc.expectedNextLink, page.NextLink)
			require.Equal(t, tc.expectedContext, page.Context)
		})
	}
}

func TestParseTime_InvalidValues(t *testing.T) {
	for _, input := range []string{"", "null", "/Date()/", "/Date(abc)/", "/Date(1672531200000+)/", "/Date(99999999999999999999)/", "/Date(0+99999999999)/"} {
		t.Run(input, func(t *testing.T) {
			_, err := parseTime(input, time.UTC)
			require.Error(t, err)
		})
	}
}

func TestMapValue(t *testing.T) {
	pointer := func(value interface{}) interface{} {
		switch v := value.(type) {
		case bool:
			return &v
		case float64:
			return &v
		case float32:
			return &v
		case int64:
			return &v
		case int32:
			return &v
		case int16:
			return &v
		case int8:
			return &v
		case uint8:
			return &v
		case string:
			return &v
		default:
			t.Fatalf("unexpected type %T", value)
			return nil
		}
	}
	testCases := []struct {
		name         string
		propertyType string
		value        interface{}
		expected     interface{}
	}{
		{"boolean", EdmBoolean, true, pointer(true)},
		{"boolean as text", EdmBoolean, "false", pointer(false)},
		{"invalid boolean", EdmBoolean, 5.0, nil},
		{"int32", EdmInt32, 5.0, pointer(int32(5))},
		{"int16", EdmInt16, -5.0, pointer(int16(-5))},
		{"byte", EdmByte, 200.0, pointer(uint8(200))},
		{"signed byte", EdmSByte, -5.0, pointer(int8(-5))},
		{"single", EdmSingle, 0.15, pointer(float32(0.15))},
		{"decimal", EdmDecimal, 12.5, pointer(12.5)},
		{"int64 as number", EdmInt64, 42.0, pointer(int64(42))},
		{"int64 as text keeps every digit", EdmInt64, "9007199254740993", pointer(int64(9007199254740993))},
		{"decimal as text", EdmDecimal, "148.3300", pointer(148.33)},
		{"double as text", EdmDouble, "0.3090169943749474", pointer(0.3090169943749474)},
		{"positive infinity", EdmDouble, "INF", pointer(math.Inf(1))},
		{"negative infinity", EdmDouble, "-INF", pointer(math.Inf(-1))},
		{"invalid number", EdmDecimal, "many", nil},
		{"boolean as number", EdmInt32, true, nil},
		{"string", EdmString, "Hello", pointer("Hello")},
		{"null", EdmInt32, nil, nil},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			require.Equal(t, tc.expected, MapValue(tc.value, tc.propertyType, time.UTC))
		})
	}
}

func TestMapValue_NotANumber(t *testing.T) {
	value := MapValue("NaN", EdmDouble, time.UTC).(*float64)
	require.True(t, math.IsNaN(*value))
}

func TestMapValue_TimeZoneOfDateTime(t *testing.T) {
	zurich, err := time.LoadLocation("Europe/Zurich")
	require.NoError(t, err)
	testCases := []struct {
		name         string
		propertyType string
		value        string
		expected     time.Time
	}{
		{"V2 in summer", EdmDateTime, "/Date(1591108237971)/", time.Date(2020, time.June, 2, 12, 30, 37, 971000000, time.UTC)},
		{"V2 in winter", EdmDateTime, "/Date(1580653837000)/", time.Date(2020, time.February, 2, 13, 30, 37, 0, time.UTC)},
		{"V3 in summer", EdmDateTime, "2020-06-02T14:30:37.971", time.Date(2020, time.June, 2, 12, 30, 37, 971000000, time.UTC)},
		{"V3 in winter", EdmDateTime, "2020-02-02T14:30:37", time.Date(2020, time.February, 2, 13, 30, 37, 0, time.UTC)},
		{"date only", EdmDateTime, "2020-06-02", time.Date(2020, time.June, 1, 22, 0, 0, 0, time.UTC)},
		{"explicit UTC", EdmDateTime, "2020-06-02T14:30:37Z", time.Date(2020, time.June, 2, 14, 30, 37, 0, time.UTC)},
		{"explicit offset", EdmDateTime, "/Date(1591108237970+0120)/", time.Date(2020, time.June, 2, 12, 30, 37, 970000000, time.UTC)},
		{"DateTimeOffset", EdmDateTimeOffset, "/Date(1591108237970+0120)/", time.Date(2020, time.June, 2, 12, 30, 37, 970000000, time.UTC)},
		{"DateTimeOffset without offset", EdmDateTimeOffset, "/Date(1591108237970)/", time.Date(2020, time.June, 2, 14, 30, 37, 970000000, time.UTC)},
		{"Date", EdmDate, "2020-06-02", time.Date(2020, time.June, 2, 0, 0, 0, 0, time.UTC)},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			value := MapValue(tc.value, tc.propertyType, zurich).(*time.Time)
			require.Equal(t, tc.expected, value.UTC())
		})
	}
}

func TestMapValue_TimesAfterTransferToGrafana(t *testing.T) {
	testCases := []struct {
		name         string
		propertyType string
		value        string
		expected     string
	}{
		{"V2 maximum date", EdmDateTime, "/Date(253402214400000)/", ""},
		{"V2 minimum date", EdmDateTime, "/Date(-62135596800000)/", ""},
		{"V3 maximum date", EdmDateTime, "9999-12-31T23:59:59.9999999", ""},
		{"V3 minimum date", EdmDateTime, "0001-01-01T00:00:00", ""},
		{"maximum Date", EdmDate, "9999-12-31", ""},
		{"minimum Date", EdmDate, "0001-01-01", ""},
		{"maximum DateTimeOffset", EdmDateTimeOffset, "9999-12-31T23:59:59.9999999Z", ""},
		{"minimum DateTimeOffset", EdmDateTimeOffset, "0001-01-01T00:00:00Z", ""},
		{"before the first supported time", EdmDateTimeOffset, "1677-09-21T00:12:43.145224191Z", ""},
		{"first supported time", EdmDateTimeOffset, "1677-09-21T00:12:43.145224192Z", "1677-09-21T00:12:43.145224192Z"},
		{"last supported time", EdmDateTimeOffset, "2262-04-11T23:47:16.854775807Z", "2262-04-11T23:47:16.854775807Z"},
		{"after the last supported time", EdmDateTimeOffset, "2262-04-11T23:47:16.854775808Z", ""},
		{"usual time", EdmDateTime, "2022-04-21T12:30:50", "2022-04-21T12:30:50Z"},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			frame := data.NewFrame("response", data.NewField("time", nil, ToArray(tc.propertyType)))
			frame.AppendRow(MapValue(tc.value, tc.propertyType, time.UTC))

			// Act
			content, err := frame.MarshalArrow()
			require.NoError(t, err)
			transferred, err := data.UnmarshalArrowFrame(content)
			require.NoError(t, err)

			// Assert
			value := transferred.Fields[0].At(0).(*time.Time)
			if tc.expected == "" {
				require.Nil(t, value)
				return
			}
			require.NotNil(t, value)
			require.Equal(t, tc.expected, value.UTC().Format(time.RFC3339Nano))
		})
	}
}

func TestLabelValue(t *testing.T) {
	tables := []struct {
		propertyType string
		value        interface{}
		expected     string
	}{
		{propertyType: EdmString, value: "Children's room", expected: "Children's room"},
		{propertyType: EdmString, value: "", expected: ""},
		{propertyType: "Edm.Guid", value: "0f8fad5b-d9cb-469f-a165-70867728950e", expected: "0f8fad5b-d9cb-469f-a165-70867728950e"},
		{propertyType: EdmBoolean, value: true, expected: "true"},
		{propertyType: EdmByte, value: 255.0, expected: "255"},
		{propertyType: EdmInt32, value: 1234567.0, expected: "1234567"},
		{propertyType: EdmInt64, value: "9007199254740993", expected: "9007199254740993"},
		{propertyType: EdmSingle, value: 0.1, expected: "0.1"},
		{propertyType: EdmDouble, value: 1234567890.5, expected: "1234567890.5"},
		{propertyType: EdmDecimal, value: "12.50", expected: "12.5"},
		{propertyType: EdmDate, value: "2022-04-21", expected: "2022-04-21"},
		{propertyType: EdmDateTimeOffset, value: "2022-04-21T12:30:50.5Z", expected: "2022-04-21T12:30:50.5Z"},
		{propertyType: EdmInt32, value: "no number", expected: "null"},
		{propertyType: EdmString, value: nil, expected: "null"},
	}
	for _, table := range tables {
		t.Run(table.propertyType+" "+table.expected, func(t *testing.T) {
			// Act
			result := LabelValue(table.value, table.propertyType, time.UTC)

			// Assert
			require.Equal(t, table.expected, result)
		})
	}
}
