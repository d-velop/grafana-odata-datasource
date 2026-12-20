package plugin

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/d-velop/grafana-odata-datasource/pkg/plugin/odata"
	"github.com/grafana/grafana-plugin-sdk-go/backend"
	"github.com/grafana/grafana-plugin-sdk-go/data"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
)

// Just test if multiple queries lead to multiple responses
func TestQueryData(t *testing.T) {
	tables := []struct {
		name     string
		query    backend.QueryDataRequest
		expected backend.QueryDataResponse
	}{
		{
			name:     "Zero queries",
			query:    aQueryDataRequest(),
			expected: aQueryDataResponse(),
		},
		{
			name:     "One query",
			query:    aQueryDataRequest(withDataQuery("one", withQueryModel())),
			expected: aQueryDataResponse(withDataResponse("one", withDefaultTestFrame())),
		},
		{
			name:  "Two queries",
			query: aQueryDataRequest(withDataQuery("one", withQueryModel()), withDataQuery("two", withQueryModel())),
			expected: aQueryDataResponse(
				withDataResponse("one", withDefaultTestFrame()),
				withDataResponse("two", withDefaultTestFrame())),
		},
	}

	for _, table := range tables {
		t.Run(table.name, func(t *testing.T) {
			// Arrange
			im := managerMock{}
			ds := ODataSource{&im}

			body, _ := json.Marshal(odata.Response{})
			client := clientMock{body: body}
			is := ODataSourceInstance{&client}
			im.On("Get", context.TODO(), mock.Anything).Return(&is, nil)

			// Act
			result, err := ds.QueryData(context.TODO(), &table.query)

			// Assert
			assert.NoError(t, err)
			assert.Equal(t, len(table.expected.Responses), len(result.Responses))
		})
	}
}

func TestQuery(t *testing.T) {
	tables := []struct {
		name              string
		mockODataResponse odata.Response
		query             backend.DataQuery
		expected          backend.DataResponse
	}{
		{
			name: "success simple",
			query: aDataQuery("defaultTestFrame", withQueryModel(withTimeProperty("time"),
				withFilterConditions(int32Eq5, withFilterCondition(stringProp, "eq", "Hello")),
				withProperties(int32Prop, booleanProp, stringProp))),
			mockODataResponse: anOdataResponse(withDefaultEntity()),
			expected:          aDataResponse(withDefaultTestFrame()),
		},
		{
			name: "success sorted by time",
			query: aDataQuery("defaultTestFrame", withQueryModel(withTimeProperty("time"),
				withProperties(int32Prop, booleanProp, stringProp))),
			mockODataResponse: anOdataResponse(
				withEntity(
					withProp("string", "Hello"),
					withProp("int32", 10.0),
					withProp("boolean", false),
					withProp("time", "2022-01-02T00:00:00Z")),
				withEntity(
					withProp("time", "2000-01-02T00:00:00Z"),
				),
				withEntity(
					withProp("time", "2010-01-02T00:00:00Z"),
					withProp("string", "World"),
				),
			),
			expected: aDataResponse(withBaseFrame("defaultTestFrame",
				withTimeField("time", true),
				withField("int32", []*int32{}),
				withField("boolean", []*bool{}),
				withField("string", []*string{}),
				withRow(
					withRowValue(time.Date(2000, 1, 2, 0, 0, 0, 0, time.UTC)),
					nil, nil, nil,
				),
				withRow(
					withRowValue(time.Date(2010, 1, 2, 0, 0, 0, 0, time.UTC)),
					nil, nil,
					withRowValue("World"),
				),
				withRow(
					withRowValue(time.Date(2022, 1, 2, 0, 0, 0, 0, time.UTC)),
					withRowValue(int32(10)),
					withRowValue(false),
					withRowValue("Hello"),
				),
			)),
		},
		{
			name:  "success select time without time property",
			query: aDataQuery("defaultTestFrame", withQueryModel(withProperties(timeProp, int32Prop, booleanProp, stringProp))),
			mockODataResponse: anOdataResponse(
				withEntity(
					withProp("string", "Hello"),
					withProp("int32", 10.0),
					withProp("boolean", false),
					withProp("time", "2022-01-02T00:00:00Z")),
			),
			expected: aDataResponse(withBaseFrame("defaultTestFrame",
				withTimeField("time", false),
				withField("int32", []*int32{}),
				withField("boolean", []*bool{}),
				withField("string", []*string{}),
				withRow(
					withRowValue(time.Date(2022, 1, 2, 0, 0, 0, 0, time.UTC)),
					withRowValue(int32(10)),
					withRowValue(false),
					withRowValue("Hello"),
				),
			)),
		},
		{
			name:  "success select no time property",
			query: aDataQuery("defaultTestFrame", withQueryModel(withProperties(int32Prop, booleanProp, stringProp))),
			mockODataResponse: anOdataResponse(
				withEntity(
					withProp("string", "Hello"),
					withProp("int32", 10.0),
					withProp("boolean", false)),
			),
			expected: aDataResponse(withBaseFrame("defaultTestFrame",
				withField("int32", []*int32{}),
				withField("boolean", []*bool{}),
				withField("string", []*string{}),
				withRow(
					withRowValue(int32(10)),
					withRowValue(false),
					withRowValue("Hello"),
				),
			)),
		},
		{
			name:  "success ignores property without name",
			query: aDataQuery("defaultTestFrame", withQueryModel(withProperties(int32Prop, func(p *property) {}))),
			mockODataResponse: anOdataResponse(
				withEntity(withProp("int32", 10.0)),
			),
			expected: aDataResponse(withBaseFrame("defaultTestFrame",
				withField("int32", []*int32{}),
				withRow(withRowValue(int32(10))),
			)),
		},
		{
			name:              "success only property without name",
			query:             aDataQuery("baseFrame", withQueryModel(withProperties(func(p *property) {}))),
			mockODataResponse: anOdataResponse(),
			expected:          aDataResponse(),
		},
		{
			name: "success warns about ignored filter conditions",
			query: aDataQuery("defaultTestFrame", withQueryModel(
				withFilterConditions(int32Eq5, withFilterCondition(int32Prop, "", "5"), withFilterCondition(int32Prop, "eq", "")),
				withProperties(int32Prop))),
			mockODataResponse: anOdataResponse(
				withEntity(withProp("int32", 5.0)),
			),
			expected: aDataResponse(withBaseFrame("defaultTestFrame",
				withNotice(data.Notice{
					Severity: data.NoticeSeverityWarning,
					Text:     "2 filter conditions were ignored because they are incomplete.",
				}),
				withField("int32", []*int32{}),
				withRow(withRowValue(int32(5))),
			)),
		},
		{
			name:              "success minimal",
			query:             aDataQuery("baseFrame", withQueryModel()),
			mockODataResponse: anOdataResponse(),
			expected:          aDataResponse(),
		},
		{
			name:  "success select time property that does not exist",
			query: aDataQuery("defaultTestFrame", withQueryModel(withProperties(timeProp, int32Prop, booleanProp, stringProp))),
			mockODataResponse: anOdataResponse(
				withEntity(
					withProp("string", "Hello"),
					withProp("int32", 10.0),
					withProp("boolean", false),
					withProp("otherTimePropName", "2022-01-02T00:00:00Z")),
			),
			expected: aDataResponse(withBaseFrame("defaultTestFrame",
				withTimeField("time", false),
				withField("int32", []*int32{}),
				withField("boolean", []*bool{}),
				withField("string", []*string{}),
				withRow(
					nil,
					withRowValue(int32(10)),
					withRowValue(false),
					withRowValue("Hello"),
				),
			)),
		},
		{
			name: "success logs with log line and log level",
			query: aDataQuery("defaultTestFrame", withQueryModel(withTimeProperty("time"),
				withLogsFormat(messageProp, severityProp),
				withProperties(int32Prop, messageProp))),
			mockODataResponse: anOdataResponse(
				withEntity(
					withProp("time", "2022-01-02T00:00:00Z"),
					withProp("message", "Started"),
					withProp("severity", "info"),
					withProp("int32", 5.0)),
			),
			expected: aDataResponse(withBaseFrame("defaultTestFrame",
				withPreferredVisualization(data.VisTypeLogs),
				withTimeField("time", true),
				withField("message", []*string{}),
				withField("level", []*string{}),
				withField("int32", []*int32{}),
				withRow(
					withRowValue(time.Date(2022, 1, 2, 0, 0, 0, 0, time.UTC)),
					withRowValue("Started"),
					withRowValue("info"),
					withRowValue(int32(5)),
				),
			)),
		},
		{
			name: "success logs without log properties",
			query: aDataQuery("defaultTestFrame", withQueryModel(withTimeProperty("time"),
				withLogsFormat(nil, nil),
				withProperties(stringProp))),
			mockODataResponse: anOdataResponse(
				withEntity(
					withProp("time", "2022-01-02T00:00:00Z"),
					withProp("string", "Hello")),
			),
			expected: aDataResponse(withBaseFrame("defaultTestFrame",
				withPreferredVisualization(data.VisTypeLogs),
				withTimeField("time", true),
				withField("string", []*string{}),
				withRow(
					withRowValue(time.Date(2022, 1, 2, 0, 0, 0, 0, time.UTC)),
					withRowValue("Hello"),
				),
			)),
		},
		{
			name: "success auto ignores log properties",
			query: aDataQuery("defaultTestFrame", withQueryModel(withTimeProperty("time"),
				withLogsFormat(messageProp, severityProp),
				func(model *queryModel) { model.Format = "Auto" },
				withProperties(int32Prop))),
			mockODataResponse: anOdataResponse(
				withEntity(
					withProp("time", "2022-01-02T00:00:00Z"),
					withProp("message", "Started"),
					withProp("int32", 5.0)),
			),
			expected: aDataResponse(withBaseFrame("defaultTestFrame",
				withTimeField("time", true),
				withField("int32", []*int32{}),
				withRow(
					withRowValue(time.Date(2022, 1, 2, 0, 0, 0, 0, time.UTC)),
					withRowValue(int32(5)),
				),
			)),
		},
		{
			name: "failure",
			query: aDataQuery("one", withQueryModel(withTimeProperty("time"),
				withFilterConditions(int32Eq5, withFilterCondition(stringProp, "eq", "Hello")),
				withProperties(int32Prop, booleanProp, stringProp))),
			mockODataResponse: anOdataResponse(),
			expected:          aDataResponse(withErrorResponse(errors.New("something went wrong"))),
		},
	}

	for _, table := range tables {
		t.Run(table.name, func(t *testing.T) {
			// Arrange
			im := managerMock{}
			ds := ODataSource{&im}

			body, _ := json.Marshal(table.mockODataResponse)
			client := clientMock{
				body:       body,
				err:        table.expected.Error,
				statusCode: 200,
			}
			is := ODataSourceInstance{&client}
			im.On("Get", context.TODO(), mock.Anything).Return(&is, nil)

			// Act
			resp := ds.query(context.TODO(), &client, table.query)

			// Assert
			assert.Equal(t, table.expected, resp)
		})
	}
}

func TestSelectedProperties(t *testing.T) {
	tables := []struct {
		name     string
		model    *queryModel
		expected []string
	}{
		{
			name:     "time property after properties",
			model:    aQueryModel(withTimeProperty("time"), withProperties(int32Prop, stringProp)),
			expected: []string{"int32", "string", "time"},
		},
		{
			name:     "log properties after time property",
			model:    aQueryModel(withTimeProperty("time"), withLogsFormat(messageProp, severityProp), withProperties(int32Prop)),
			expected: []string{"int32", "time", "message", "severity"},
		},
		{
			name:     "log property selected once",
			model:    aQueryModel(withTimeProperty("time"), withLogsFormat(messageProp, nil), withProperties(messageProp)),
			expected: []string{"message", "time"},
		},
		{
			name: "log properties ignored without logs format",
			model: aQueryModel(withTimeProperty("time"), withLogsFormat(messageProp, severityProp),
				func(model *queryModel) { model.Format = "" }, withProperties(int32Prop)),
			expected: []string{"int32", "time"},
		},
	}

	for _, table := range tables {
		t.Run(table.name, func(t *testing.T) {
			// Act
			props := selectedProperties(*table.model)

			// Assert
			names := make([]string, len(props))
			for i, prop := range props {
				names[i] = prop.Name
			}
			assert.Equal(t, table.expected, names)
		})
	}
}

func TestInvalidQueryModels(t *testing.T) {
	tables := []struct {
		name             string
		query            backend.DataQuery
		expectedErrorMsg string
	}{
		{
			name: "Invalid json",
			query: backend.DataQuery{
				JSON: []byte(`{`),
			},
			expectedErrorMsg: "error unmarshalling query json",
		},
	}

	for _, table := range tables {
		t.Run(table.name, func(t *testing.T) {
			// Arrange
			im := managerMock{}
			ds := ODataSource{&im}

			client := clientMock{}
			is := ODataSourceInstance{&client}
			im.On("Get", context.TODO(), mock.Anything).Return(&is, nil)

			// Act
			resp := ds.query(context.TODO(), &client, table.query)

			// Assert
			assert.NotNil(t, resp.Error)
			assert.Contains(t, resp.Error.Error(), table.expectedErrorMsg)
		})
	}
}

func TestQuery_SkipsEntriesWhichAreNoObjects(t *testing.T) {
	// Arrange
	client := clientMock{body: []byte(`{"value":[42,{"int32":5}]}`), statusCode: 200}
	query := aDataQuery("defaultTestFrame", withQueryModel(withProperties(int32Prop)))

	// Act
	resp := (&ODataSource{}).query(context.TODO(), &client, query)

	// Assert
	assert.Equal(t, aDataResponse(withBaseFrame("defaultTestFrame",
		withField("int32", []*int32{}),
		withRow(withRowValue(int32(5))))), resp)
}
