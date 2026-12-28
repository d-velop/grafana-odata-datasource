package plugin

import (
	"fmt"
	"time"

	"github.com/d-velop/grafana-odata-datasource/pkg/plugin/odata"
	"github.com/grafana/grafana-plugin-sdk-go/backend"
	"github.com/grafana/grafana-plugin-sdk-go/data"
)

func TimeRangeToFilter(timeRange backend.TimeRange, timeProperty *property) []filterCondition {
	if timeProperty == nil {
		return []filterCondition{}
	}

	layout := time.RFC3339
	if timeProperty.Type == odata.EdmDate {
		layout = time.DateOnly
	}
	return []filterCondition{
		{
			Property: *timeProperty,
			Operator: "ge",
			Value:    timeRange.From.UTC().Format(layout),
		},
		{
			Property: *timeProperty,
			Operator: "le",
			Value:    timeRange.To.UTC().Format(layout),
		},
	}
}

func CompleteProperties(properties []property) []property {
	var result []property
	for _, p := range properties {
		if p.Name != "" {
			result = append(result, p)
		}
	}
	return result
}

func CompleteFilterConditions(conditions []filterCondition) []filterCondition {
	var result []filterCondition
	for _, c := range conditions {
		if c.Property.Name == "" || c.Operator == "" {
			continue
		}
		if c.Value == "" && c.Property.Type != odata.EdmString {
			continue
		}
		result = append(result, c)
	}
	return result
}

func IgnoredFilterConditionsNotice(count int) data.Notice {
	text := "1 filter condition was ignored because it is incomplete."
	if count > 1 {
		text = fmt.Sprintf("%d filter conditions were ignored because they are incomplete.", count)
	}
	return data.Notice{Severity: data.NoticeSeverityWarning, Text: text}
}

func RowLimitNotice(count int, limitedByQuery bool) data.Notice {
	limitOwner := "the query or the data source"
	if limitedByQuery {
		limitOwner = "the query"
	}
	return data.Notice{Severity: data.NoticeSeverityWarning, Text: fmt.Sprintf("Only the first %d rows were loaded. "+
		"Narrow the time range or the filters, or raise the row limit of %s.", count, limitOwner)}
}

func IgnoredTopNotice(top int) data.Notice {
	return data.Notice{Severity: data.NoticeSeverityWarning,
		Text: fmt.Sprintf("The service ignored Top. The panel shows the first %d rows in the order of the service.", top)}
}

func UnfollowedNextLinkNotice(count int, err error) data.Notice {
	return data.Notice{Severity: data.NoticeSeverityWarning,
		Text: fmt.Sprintf("Only the first %d rows were loaded, because %s.", count, err)}
}

func UnknownResponseNotice() data.Notice {
	return data.Notice{Severity: data.NoticeSeverityWarning, Text: "The response does not contain a list of OData entities."}
}
