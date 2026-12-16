package odata

import (
	"regexp"
	"strings"
	"time"
)

var (
	integerPattern  = regexp.MustCompile(`^[+-]?\d+$`)
	decimalPattern  = regexp.MustCompile(`^[+-]?\d+(\.\d+)?$`)
	floatingPattern = regexp.MustCompile(`^[+-]?\d+(\.\d+)?([eE][+-]?\d+)?$`)
	guidPattern     = regexp.MustCompile(`^[0-9a-fA-F]{8}(-[0-9a-fA-F]{4}){3}-[0-9a-fA-F]{12}$`)
)

// FilterSyntax describes how values have to be written in a $filter expression
type FilterSyntax struct {
	Protocol         Protocol
	DateTimeLocation *time.Location
}

// FilterLiteral formats a value for the use in a $filter expression. Values which are not plain values of the given type,
// e.g. null or an already formatted literal, are used as they are. In text values with an odd number of apostrophes, the
// apostrophes which stand alone are doubled
func FilterLiteral(value string, propertyType string, syntax FilterSyntax) string {
	if propertyType == EdmString {
		return "'" + escapeLoneApostrophes(value) + "'"
	}
	if syntax.Protocol == ProtocolLegacy {
		return legacyLiteral(value, propertyType, syntax.DateTimeLocation)
	}
	return value
}

func escapeLoneApostrophes(value string) string {
	if strings.Count(value, "'")%2 == 0 {
		return value
	}
	var escaped strings.Builder
	for i := 0; i < len(value); i++ {
		escaped.WriteByte(value[i])
		if value[i] == '\'' && !isApostropheAt(value, i-1) && !isApostropheAt(value, i+1) {
			escaped.WriteByte('\'')
		}
	}
	return escaped.String()
}

func isApostropheAt(value string, index int) bool {
	return index >= 0 && index < len(value) && value[index] == '\''
}

func legacyLiteral(value string, propertyType string, dateTimeLocation *time.Location) string {
	switch propertyType {
	case EdmDateTime:
		if timestamp, ok := parseTimestamp(value, dateTimeLocation); ok {
			return "datetime'" + timestamp.In(dateTimeLocation).Format("2006-01-02T15:04:05.9999999") + "'"
		}
	case EdmDateTimeOffset:
		if timestamp, ok := parseTimestamp(value, time.UTC); ok {
			return "datetimeoffset'" + timestamp.Format("2006-01-02T15:04:05.9999999Z07:00") + "'"
		}
	case EdmInt64:
		if integerPattern.MatchString(value) {
			return value + "L"
		}
	case EdmDecimal:
		if decimalPattern.MatchString(value) {
			return value + "M"
		}
	case EdmSingle:
		if floatingPattern.MatchString(value) {
			return value + "f"
		}
	case EdmDouble:
		if floatingPattern.MatchString(value) {
			return value + "d"
		}
	case EdmGuid:
		if guidPattern.MatchString(value) {
			return "guid'" + value + "'"
		}
	}
	return value
}

func parseTimestamp(value string, location *time.Location) (time.Time, bool) {
	for _, layout := range []string{time.RFC3339Nano, DateTimeWithoutTZ, "2006-01-02T15:04", time.DateOnly} {
		if timestamp, err := time.ParseInLocation(layout, value, location); err == nil {
			return timestamp, true
		}
	}
	return time.Time{}, false
}
