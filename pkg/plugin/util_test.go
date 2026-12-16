package plugin

import (
	"testing"
	"time"

	"github.com/d-velop/grafana-odata-datasource/pkg/plugin/odata"
	"github.com/grafana/grafana-plugin-sdk-go/backend"
	"github.com/grafana/grafana-plugin-sdk-go/data"
	"github.com/stretchr/testify/assert"
)

func TestTimeRangeToFilter(t *testing.T) {
	tables := []struct {
		name         string
		timeProperty *property
		timeRange    backend.TimeRange
		expected     []filterCondition
	}{
		{
			name: "Time property set",
			timeProperty: &property{
				Name: "time",
				Type: "Edm.DateTimeOffset",
			},
			timeRange: aOneDayTimeRange(),
			expected: someFilterConditions(
				withFilterCondition(timeProp, "ge", aOneDayTimeRange().From.Format(time.RFC3339)),
				withFilterCondition(timeProp, "le", aOneDayTimeRange().To.Format(time.RFC3339)),
			),
		},
		{
			name:         "Time property without time of day",
			timeProperty: &property{Name: "day", Type: odata.EdmDate},
			timeRange: backend.TimeRange{
				From: time.Date(2022, 4, 21, 23, 30, 0, 0, time.FixedZone("", -2*60*60)),
				To:   time.Date(2022, 4, 23, 12, 30, 0, 0, time.UTC),
			},
			expected: someFilterConditions(
				withFilterCondition(withPropertyOfType("day", odata.EdmDate), "ge", "2022-04-22"),
				withFilterCondition(withPropertyOfType("day", odata.EdmDate), "le", "2022-04-23"),
			),
		},
		{
			name:         "No time property set",
			timeProperty: nil,
			timeRange:    aOneDayTimeRange(),
			expected:     []filterCondition{},
		},
	}

	for _, table := range tables {
		t.Run(table.name, func(t *testing.T) {
			// Act
			result := TimeRangeToFilter(table.timeRange, table.timeProperty)

			// Assert
			assert.Equal(t, table.expected, result)
		})
	}
}

func TestCompleteProperties(t *testing.T) {
	tables := []struct {
		name       string
		properties []property
		expected   []property
	}{
		{
			name:       "Keeps named properties",
			properties: []property{aProperty(int32Prop), aProperty(stringProp)},
			expected:   []property{aProperty(int32Prop), aProperty(stringProp)},
		},
		{
			name:       "Drops properties without name",
			properties: []property{aProperty(), aProperty(int32Prop), aProperty()},
			expected:   []property{aProperty(int32Prop)},
		},
		{
			name:       "Only properties without name",
			properties: []property{aProperty()},
			expected:   nil,
		},
	}

	for _, table := range tables {
		t.Run(table.name, func(t *testing.T) {
			// Act
			result := CompleteProperties(table.properties)

			// Assert
			assert.Equal(t, table.expected, result)
		})
	}
}

func TestCompleteFilterConditions(t *testing.T) {
	tables := []struct {
		name       string
		conditions []filterCondition
		expected   []filterCondition
	}{
		{
			name:       "Keeps complete conditions",
			conditions: someFilterConditions(int32Eq5, withFilterCondition(stringProp, "eq", "Hello")),
			expected:   someFilterConditions(int32Eq5, withFilterCondition(stringProp, "eq", "Hello")),
		},
		{
			name:       "Drops condition without property",
			conditions: someFilterConditions(withFilterCondition(func(p *property) {}, "eq", "5"), int32Eq5),
			expected:   someFilterConditions(int32Eq5),
		},
		{
			name:       "Drops condition without operator",
			conditions: someFilterConditions(withFilterCondition(int32Prop, "", "5")),
			expected:   nil,
		},
		{
			name:       "Drops non-string condition without value",
			conditions: someFilterConditions(withFilterCondition(int32Prop, "eq", "")),
			expected:   nil,
		},
		{
			name:       "Keeps string condition without value",
			conditions: someFilterConditions(withFilterCondition(stringProp, "eq", "")),
			expected:   someFilterConditions(withFilterCondition(stringProp, "eq", "")),
		},
	}

	for _, table := range tables {
		t.Run(table.name, func(t *testing.T) {
			// Act
			result := CompleteFilterConditions(table.conditions)

			// Assert
			assert.Equal(t, table.expected, result)
		})
	}
}

func TestIgnoredFilterConditionsNotice(t *testing.T) {
	tables := []struct {
		name     string
		count    int
		expected string
	}{
		{
			name:     "One ignored condition",
			count:    1,
			expected: "1 filter condition was ignored because it is incomplete.",
		},
		{
			name:     "Several ignored conditions",
			count:    3,
			expected: "3 filter conditions were ignored because they are incomplete.",
		},
	}

	for _, table := range tables {
		t.Run(table.name, func(t *testing.T) {
			// Act
			result := IgnoredFilterConditionsNotice(table.count)

			// Assert
			assert.Equal(t, data.NoticeSeverityWarning, result.Severity)
			assert.Equal(t, table.expected, result.Text)
		})
	}
}
