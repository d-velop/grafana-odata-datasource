package plugin

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/d-velop/grafana-odata-datasource/pkg/plugin/odata"
	"github.com/grafana/grafana-plugin-sdk-go/backend"
	"github.com/grafana/grafana-plugin-sdk-go/data"
	"github.com/stretchr/testify/require"
)

const measurements = `{"@odata.context":"$metadata#Measurements","value":[
	{"time":"2022-04-21T12:03:00Z","room":"Kitchen","sensor":10,"unit":"C","temperature":21.5},
	{"time":"2022-04-21T12:02:00Z","room":"Bedroom","sensor":2,"unit":"C","temperature":18},
	{"time":"2022-04-21T12:01:00Z","room":"Kitchen","sensor":10,"unit":"C","temperature":21},
	{"time":"2022-04-21T12:01:00Z","room":"Kitchen","sensor":10,"unit":"C","temperature":21.1},
	{"time":null,"room":"Bedroom","sensor":2,"unit":"C","temperature":17},
	{"time":"2022-04-21T12:00:00Z","room":null,"sensor":null,"unit":"C","temperature":7},
	{"time":"2022-04-21T12:00:00Z","sensor":2,"unit":"C","temperature":8}
]}`

type resultSeries struct {
	name   string
	labels data.Labels
	times  []string
	values []float64
}

func querySeries(t *testing.T, body string, query ...func(*queryModel)) (backend.DataResponse, url.Values) {
	t.Helper()
	var requested url.Values
	server := httptest.NewServer(&fakeService{answer: func(_ string, r *http.Request) answer {
		requested = r.URL.Query()
		return answer{body: body}
	}})
	t.Cleanup(server.Close)
	ds := aDatasourceFor(t, server.URL, `{}`)
	request := aQueryDataRequest(withDataQuery("A", withQueryModel(query...)))
	result, err := ds.QueryData(context.Background(), &request)
	require.NoError(t, err)
	require.NoError(t, result.Responses["A"].Error)
	return result.Responses["A"], requested
}

func withSeriesBy(properties ...func(*property)) func(*queryModel) {
	return func(model *queryModel) {
		for _, builder := range properties {
			model.SeriesProperties = append(model.SeriesProperties, aProperty(builder))
		}
	}
}

func seriesIn(t *testing.T, frames data.Frames) []resultSeries {
	t.Helper()
	var result []resultSeries
	for _, frame := range frames {
		require.Equal(t, "A", frame.Name)
		require.Equal(t, "time", frame.Fields[0].Name)
		require.Nil(t, frame.Fields[0].Labels)
		for _, field := range frame.Fields[1:] {
			current := resultSeries{name: field.Name, labels: field.Labels}
			for i := 0; i < field.Len(); i++ {
				timestamp := "null"
				if value, ok := frame.Fields[0].ConcreteAt(i); ok {
					timestamp = value.(time.Time).Format(time.RFC3339)
				}
				current.times = append(current.times, timestamp)
				value, err := field.FloatAt(i)
				require.NoError(t, err)
				current.values = append(current.values, value)
			}
			result = append(result, current)
		}
	}
	return result
}

func TestQuery_SeriesBy(t *testing.T) {
	room := withPropertyOfType("room", odata.EdmString)
	sensor := withPropertyOfType("sensor", odata.EdmInt32)
	temperature := withPropertyOfType("temperature", odata.EdmDouble)
	const at00, at01, at02, at03 = "2022-04-21T12:00:00Z", "2022-04-21T12:01:00Z", "2022-04-21T12:02:00Z", "2022-04-21T12:03:00Z"
	byRoom := []resultSeries{
		{name: "temperature", labels: data.Labels{"room": "Bedroom"}, times: []string{"null", at02}, values: []float64{17, 18}},
		{name: "temperature", labels: data.Labels{"room": "Kitchen"}, times: []string{at01, at01, at03}, values: []float64{21, 21.1, 21.5}},
		{name: "temperature", labels: data.Labels{"room": "null"}, times: []string{at00, at00}, values: []float64{7, 8}},
	}
	tables := []struct {
		name           string
		query          []func(*queryModel)
		expected       []resultSeries
		expectedSelect string
	}{
		{
			name:           "one series per text value, sorted by time and with missing values as null",
			query:          []func(*queryModel){withTimeProperty("time"), withProperties(temperature), withSeriesBy(room)},
			expected:       byRoom,
			expectedSelect: "temperature,time,room",
		},
		{
			name:           "a property which is also selected does not become a column",
			query:          []func(*queryModel){withTimeProperty("time"), withProperties(temperature, room), withSeriesBy(room)},
			expected:       byRoom,
			expectedSelect: "temperature,room,time",
		},
		{
			name: "incomplete, repeated and time properties are ignored",
			query: []func(*queryModel){withTimeProperty("time"), withProperties(temperature),
				withSeriesBy(withPropertyOfType("", ""), timeProp, room, room)},
			expected:       byRoom,
			expectedSelect: "temperature,time,room",
		},
		{
			name:  "numbers are sorted by value",
			query: []func(*queryModel){withTimeProperty("time"), withProperties(temperature), withSeriesBy(sensor)},
			expected: []resultSeries{
				{name: "temperature", labels: data.Labels{"sensor": "2"}, times: []string{"null", at00, at02}, values: []float64{17, 8, 18}},
				{name: "temperature", labels: data.Labels{"sensor": "10"}, times: []string{at01, at01, at03}, values: []float64{21, 21.1, 21.5}},
				{name: "temperature", labels: data.Labels{"sensor": "null"}, times: []string{at00}, values: []float64{7}},
			},
			expectedSelect: "temperature,time,sensor",
		},
		{
			name:  "one series per combination of values",
			query: []func(*queryModel){withTimeProperty("time"), withProperties(temperature), withSeriesBy(room, sensor)},
			expected: []resultSeries{
				{name: "temperature", labels: data.Labels{"room": "Bedroom", "sensor": "2"}, times: []string{"null", at02}, values: []float64{17, 18}},
				{name: "temperature", labels: data.Labels{"room": "Kitchen", "sensor": "10"}, times: []string{at01, at01, at03}, values: []float64{21, 21.1, 21.5}},
				{name: "temperature", labels: data.Labels{"room": "null", "sensor": "2"}, times: []string{at00}, values: []float64{8}},
				{name: "temperature", labels: data.Labels{"room": "null", "sensor": "null"}, times: []string{at00}, values: []float64{7}},
			},
			expectedSelect: "temperature,time,room,sensor",
		},
	}

	for _, table := range tables {
		t.Run(table.name, func(t *testing.T) {
			// Act
			response, requested := querySeries(t, measurements, table.query...)

			// Assert
			require.Equal(t, table.expected, seriesIn(t, response.Frames))
			require.Equal(t, table.expectedSelect, requested.Get(odata.Select))
		})
	}
}

func TestQuery_SeriesByKeepsNoticesAndExecutedUrl(t *testing.T) {
	// Act
	response, _ := querySeries(t, measurements, withTimeProperty("time"),
		withProperties(withPropertyOfType("temperature", odata.EdmDouble)),
		withSeriesBy(withPropertyOfType("room", odata.EdmString)),
		withFilterConditions(withFilterCondition(int32Prop, "", "5")))

	// Assert
	require.Len(t, response.Frames, 3)
	require.Equal(t, []data.Notice{IgnoredFilterConditionsNotice(1)}, response.Frames[0].Meta.Notices)
	for i, frame := range response.Frames {
		require.Contains(t, frame.Meta.ExecutedQueryString, "/Temperatures?")
		if i > 0 {
			require.Empty(t, frame.Meta.Notices)
		}
	}
}

func TestQuery_SeriesByWithoutEntities(t *testing.T) {
	temperature := withPropertyOfType("temperature", odata.EdmDouble)
	for name, body := range map[string]string{
		"empty list":             `{"@odata.context":"$metadata#Measurements","value":[]}`,
		"entries without object": `{"@odata.context":"$metadata#Measurements","value":["text"]}`,
	} {
		t.Run(name, func(t *testing.T) {
			// Act
			response, _ := querySeries(t, body, withTimeProperty("time"), withProperties(temperature),
				withSeriesBy(withPropertyOfType("room", odata.EdmString)))

			// Assert
			require.Len(t, response.Frames, 1)
			require.Len(t, response.Frames[0].Fields, 2)
			require.Zero(t, response.Frames[0].Rows())
		})
	}
}

func TestQuery_SeriesByHasNoEffect(t *testing.T) {
	room := withPropertyOfType("room", odata.EdmString)
	unit := withPropertyOfType("unit", odata.EdmString)
	tables := []struct {
		name           string
		query          []func(*queryModel)
		expectedSelect string
	}{
		{name: "without time property", query: []func(*queryModel){withProperties(unit)}, expectedSelect: "unit"},
		{
			name:           "for logs",
			query:          []func(*queryModel){withTimeProperty("time"), withProperties(unit), withLogsFormat(unit, nil)},
			expectedSelect: "unit,time",
		},
	}
	for _, table := range tables {
		t.Run(table.name, func(t *testing.T) {
			// Act
			response, requested := querySeries(t, measurements, append(table.query, withSeriesBy(room))...)

			// Assert
			require.Len(t, response.Frames, 1)
			require.Equal(t, 7, response.Frames[0].Rows())
			require.Equal(t, table.expectedSelect, requested.Get(odata.Select))
		})
	}
}

func TestQuery_SortsByTime(t *testing.T) {
	temperature := withPropertyOfType("temperature", odata.EdmDouble)
	unit := withPropertyOfType("unit", odata.EdmString)
	asReturned := []float64{21.5, 18, 21, 21.1, 17, 7, 8}
	tables := []struct {
		name     string
		query    []func(*queryModel)
		expected []float64
	}{
		{
			name:     "with time property, missing times first and entities with the same time as returned",
			query:    []func(*queryModel){withTimeProperty("time"), withProperties(temperature)},
			expected: []float64{17, 7, 8, 21, 21.1, 18, 21.5},
		},
		{
			name:     "not without time property",
			query:    []func(*queryModel){withProperties(timeProp, temperature)},
			expected: asReturned,
		},
		{
			name:     "not for logs",
			query:    []func(*queryModel){withTimeProperty("time"), withProperties(temperature), withLogsFormat(unit, nil)},
			expected: asReturned,
		},
	}
	for _, table := range tables {
		t.Run(table.name, func(t *testing.T) {
			// Act
			response, _ := querySeries(t, measurements, table.query...)

			// Assert
			require.Len(t, response.Frames, 1)
			field, _ := response.Frames[0].FieldByName("temperature")
			var values []float64
			for i := 0; i < field.Len(); i++ {
				value, err := field.FloatAt(i)
				require.NoError(t, err)
				values = append(values, value)
			}
			require.Equal(t, table.expected, values)
		})
	}
}
