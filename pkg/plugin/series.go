package plugin

import (
	"cmp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/d-velop/grafana-odata-datasource/pkg/plugin/odata"
	"github.com/grafana/grafana-plugin-sdk-go/data"
)

type series struct {
	labelValues []string
	rows        [][]interface{}
}

func effectiveSeriesProperties(qm queryModel) []property {
	if qm.TimeProperty == nil || qm.Format == formatLogs {
		return nil
	}
	var result []property
	for _, prop := range CompleteProperties(qm.SeriesProperties) {
		if prop.Name != qm.TimeProperty.Name {
			result = append(result, prop)
		}
	}
	return result
}

func seriesFrames(template *data.Frame, columns []frameColumn, seriesProperties []property, entries []interface{}, dateTimeLocation *time.Location) data.Frames {
	allSeries := groupBySeries(columns, seriesProperties, entries, dateTimeLocation)
	if len(allSeries) == 0 {
		return data.Frames{template}
	}
	frames := make(data.Frames, len(allSeries))
	for i, s := range allSeries {
		labels := data.Labels{}
		for j, prop := range seriesProperties {
			labels[prop.Name] = s.labelValues[j]
		}
		frame := data.NewFrame(template.Name)
		for j, column := range columns {
			field := data.NewField(column.name, nil, odata.ToArray(column.property.Type))
			if j > 0 {
				field.Labels = labels.Copy()
			}
			frame.Fields = append(frame.Fields, field)
		}
		for _, row := range s.rows {
			frame.AppendRow(row...)
		}
		frame.Meta = &data.FrameMeta{ExecutedQueryString: template.Meta.ExecutedQueryString}
		if i == 0 {
			frame.Meta.Notices = template.Meta.Notices
		}
		frames[i] = frame
	}
	return frames
}

func groupBySeries(columns []frameColumn, seriesProperties []property, entries []interface{}, dateTimeLocation *time.Location) []*series {
	byKey := map[string]*series{}
	var result []*series
	for _, entry := range entries {
		object, ok := entry.(map[string]interface{})
		if !ok {
			continue
		}
		labelValues := make([]string, len(seriesProperties))
		for i, prop := range seriesProperties {
			labelValues[i] = odata.LabelValue(object[prop.Name], prop.Type, dateTimeLocation)
		}
		key := strings.Join(labelValues, "\x00")
		if byKey[key] == nil {
			byKey[key] = &series{labelValues: labelValues}
			result = append(result, byKey[key])
		}
		byKey[key].rows = append(byKey[key].rows, rowOf(object, columns, dateTimeLocation))
	}
	for _, s := range result {
		slices.SortStableFunc(s.rows, compareTime)
	}
	slices.SortFunc(result, func(a, b *series) int {
		return slices.CompareFunc(a.labelValues, b.labelValues, compareLabelValues)
	})
	return result
}

func compareTime(a, b []interface{}) int {
	timeOf := func(row []interface{}) time.Time {
		if value, ok := row[0].(*time.Time); ok {
			return *value
		}
		return time.Time{}
	}
	return timeOf(a).Compare(timeOf(b))
}

func compareLabelValues(a, b string) int {
	numberA, errA := strconv.ParseFloat(a, 64)
	numberB, errB := strconv.ParseFloat(b, 64)
	switch {
	case errA == nil && errB == nil:
		return cmp.Or(cmp.Compare(numberA, numberB), strings.Compare(a, b))
	case errA == nil:
		return -1
	case errB == nil:
		return 1
	default:
		return strings.Compare(a, b)
	}
}
