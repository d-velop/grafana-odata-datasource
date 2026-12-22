package odata

import (
	"encoding/json"
	"fmt"
	"math"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/backend/log"
)

const DateTimeWithoutTZ = "2006-01-02T15:04:05"

var (
	v2TimePattern = regexp.MustCompile(`^/Date\((-?\d+)([+-]\d+)?\)/$`)

	firstTransferableTime = time.Unix(0, math.MinInt64)
	lastTransferableTime  = time.Unix(0, math.MaxInt64)
)

// ToArray maps OData property types to Grafana Field type
func ToArray(propertyType string) interface{} {
	switch propertyType {
	case EdmBoolean:
		return []*bool{}
	case EdmSingle:
		return []*float32{}
	case EdmDouble:
		return []*float64{}
	case EdmDecimal:
		return []*float64{}
	case EdmSByte:
		return []*int8{}
	case EdmByte:
		return []*uint8{}
	case EdmInt16:
		return []*int16{}
	case EdmInt32:
		return []*int32{}
	case EdmInt64:
		return []*int64{}
	case EdmDateTimeOffset, EdmDateTime, EdmDate:
		return []*time.Time{}
	default:
		return []*string{}
	}
}

func parseV2Time(timeString string, location *time.Location) (time.Time, error) {
	parts := v2TimePattern.FindStringSubmatch(timeString)
	if parts == nil {
		return time.Time{}, fmt.Errorf("not a V2 date: %s", timeString)
	}
	localMillis, err := strconv.ParseInt(parts[1], 10, 64)
	if err != nil {
		return time.Time{}, err
	}
	if parts[2] == "" {
		return inLocation(time.UnixMilli(localMillis).UTC(), location), nil
	}
	offsetMinutes, err := strconv.ParseInt(parts[2], 10, 32)
	if err != nil {
		return time.Time{}, err
	}
	offset := time.Duration(offsetMinutes) * time.Minute
	return time.UnixMilli(localMillis).Add(-offset).In(time.FixedZone("", int(offset.Seconds()))), nil
}

func inLocation(local time.Time, location *time.Location) time.Time {
	return time.Date(local.Year(), local.Month(), local.Day(), local.Hour(), local.Minute(), local.Second(),
		local.Nanosecond(), location)
}

func parseTime(timeString string, location *time.Location) (time.Time, error) {
	if strings.HasPrefix(timeString, "/") {
		return parseV2Time(timeString, location)
	}
	formats := []string{
		time.RFC3339Nano,
		time.DateOnly,
	}
	for _, format := range formats {
		if ts, err := time.ParseInLocation(format, timeString, location); err == nil {
			return ts, nil
		}
	}
	return time.ParseInLocation(DateTimeWithoutTZ, timeString, location)
}

// MapValue maps OData values to Grafana (Go) values, dateTimeLocation is the time zone of Edm.DateTime values
func MapValue(value interface{}, propertyType string, dateTimeLocation *time.Location) interface{} {
	if value == nil {
		return nil
	}
	switch propertyType {
	case EdmBoolean:
		boolValue, err := strconv.ParseBool(fmt.Sprint(value))
		if err != nil {
			log.DefaultLogger.Debug("Expected a boolean", "value", value)
			return nil
		}
		return &boolValue
	case EdmSingle, EdmDecimal, EdmDouble, EdmSByte, EdmByte, EdmInt16, EdmInt32, EdmInt64:
		if text, ok := value.(string); ok && propertyType == EdmInt64 {
			if intValue, err := strconv.ParseInt(text, 10, 64); err == nil {
				return &intValue
			}
		}
		floatValue, err := toFloat64(value)
		if err != nil {
			log.DefaultLogger.Debug("Expected a number", "value", value)
			return nil
		}
		return mapNumber(floatValue, propertyType)
	case EdmDateTimeOffset, EdmDateTime, EdmDate:
		location := time.UTC
		if propertyType == EdmDateTime {
			location = dateTimeLocation
		}
		timeValue, err := parseTime(fmt.Sprint(value), location)
		if err != nil || !isTransferable(timeValue) {
			return nil
		}
		return &timeValue
	default:
		x := fmt.Sprint(value)
		return &x
	}
}

// LabelValue formats an OData value for the use as label, missing values and values which do not fit the type become null
func LabelValue(value interface{}, propertyType string, dateTimeLocation *time.Location) string {
	switch v := MapValue(value, propertyType, dateTimeLocation).(type) {
	case nil:
		return "null"
	case *string:
		return *v
	case *float32:
		return strconv.FormatFloat(float64(*v), 'f', -1, 32)
	case *float64:
		return strconv.FormatFloat(*v, 'f', -1, 64)
	case *time.Time:
		if propertyType == EdmDate {
			return v.Format(time.DateOnly)
		}
		return v.Format(time.RFC3339Nano)
	default:
		return fmt.Sprint(reflect.Indirect(reflect.ValueOf(v)).Interface())
	}
}

func isTransferable(timeValue time.Time) bool {
	return !timeValue.Before(firstTransferableTime) && !timeValue.After(lastTransferableTime)
}

func toFloat64(value interface{}) (float64, error) {
	switch v := value.(type) {
	case float64:
		return v, nil
	case string:
		return strconv.ParseFloat(v, 64)
	default:
		return 0, fmt.Errorf("cannot convert %T to float64", value)
	}
}

func mapNumber(value float64, propertyType string) interface{} {
	switch propertyType {
	case EdmSingle:
		y := float32(value)
		return &y
	case EdmSByte:
		y := int8(value)
		return &y
	case EdmByte:
		y := uint8(value)
		return &y
	case EdmInt16:
		y := int16(value)
		return &y
	case EdmInt32:
		y := int32(value)
		return &y
	case EdmInt64:
		y := int64(value)
		return &y
	default:
		return &value
	}
}

func MapToPage(bodyBytes []byte) (Page, error) {
	var response pageResponse
	err := json.Unmarshal(trimStart(bodyBytes), &response)
	if err != nil {
		return Page{}, err
	}
	page := Page{
		Context:  firstText(response.Context, response.ShortContext, response.LegacyContext),
		NextLink: firstText(response.NextLink, response.ShortNextLink, response.LegacyNextLink),
	}
	if response.Value != nil {
		page.Entries = response.Value
	} else if response.D != nil {
		switch d := response.D.(type) {
		case map[string]interface{}:
			if results, ok := d["results"].([]interface{}); ok {
				page.Entries = results
				page.NextLink = firstText(d["__next"])
			}
		case []interface{}:
			page.Entries = d
		}
	} else if results, ok := response.Results.([]interface{}); ok {
		page.Entries = results
	}
	return page, nil
}

func firstText(values ...interface{}) string {
	for _, value := range values {
		if text, ok := value.(string); ok && text != "" {
			return text
		}
	}
	return ""
}
