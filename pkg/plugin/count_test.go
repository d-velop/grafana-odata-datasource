package plugin

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/d-velop/grafana-odata-datasource/pkg/plugin/odata"
	"github.com/grafana/grafana-plugin-sdk-go/data"
	"github.com/stretchr/testify/require"
)

func withCountFormat(model *queryModel) {
	model.Format = formatCount
}

func countService(count string) func(string, *http.Request) answer {
	return func(_ string, r *http.Request) answer {
		if r.Header.Get("Accept") != "text/plain, application/json" {
			return answer{status: http.StatusNotAcceptable}
		}
		return answer{body: count}
	}
}

func TestCount(t *testing.T) {
	const countPath = "/Temperatures/$count"
	tables := []struct {
		name           string
		answer         func(string, *http.Request) answer
		queries        [][]func(*queryModel)
		expected       []string
		expectedCount  int64
		expectedNotice string
		expectedError  string
	}{
		{
			name:          "counts with the filter conditions and the time range",
			answer:        countService("42"),
			queries:       [][]func(*queryModel){{withCountFormat, withTimeProperty("time"), withFilterConditions(int32Eq5)}},
			expected:      []string{countPath + " | int32 eq 5 and " + plainTimeRange},
			expectedCount: 42,
		},
		{
			name:          "counts all entities without filter",
			answer:        countService("1000"),
			queries:       [][]func(*queryModel){{withCountFormat}},
			expected:      []string{countPath},
			expectedCount: 1000,
		},
		{
			name:          "ignores the selected properties",
			answer:        countService("3"),
			queries:       [][]func(*queryModel){{withCountFormat, withProperties(int32Prop, stringProp)}},
			expected:      []string{countPath},
			expectedCount: 3,
		},
		{
			name:          "accepts a byte order mark and a line break",
			answer:        countService("\ufeff12\r\n"),
			queries:       [][]func(*queryModel){{withCountFormat}},
			expected:      []string{countPath},
			expectedCount: 12,
		},
		{
			name: "V2 is learned from the error format and remembered",
			answer: func(filter string, r *http.Request) answer {
				if strings.Contains(filter, "ge 2022") {
					return answer{status: http.StatusBadRequest, body: verboseError}
				}
				return countService("7")(filter, r)
			},
			queries: [][]func(*queryModel){{withCountFormat, withTimeProperty("time")}, {withCountFormat, withTimeProperty("time")}},
			expected: []string{
				countPath + " | " + plainTimeRange,
				countPath + " | " + legacyTimeRange,
				countPath + " | " + legacyTimeRange,
			},
			expectedCount: 7,
		},
		{
			name: "does not request JSON even if entity sets require it",
			answer: func(filter string, r *http.Request) answer {
				switch {
				case strings.HasSuffix(r.URL.Path, odata.Count):
					return countService("5")(filter, r)
				case r.URL.Query().Get(odata.Format) == "json":
					return answer{body: verboseResult}
				default:
					return answer{body: atomResult}
				}
			},
			queries:       [][]func(*queryModel){{withProperties(int32Prop)}, {withCountFormat}},
			expected:      []string{"/Temperatures", "/Temperatures | json", countPath},
			expectedCount: 5,
		},
		{
			name:           "warns about ignored filter conditions",
			answer:         countService("2"),
			queries:        [][]func(*queryModel){{withCountFormat, withFilterConditions(withFilterCondition(int32Prop, "", "5"))}},
			expected:       []string{countPath},
			expectedCount:  2,
			expectedNotice: "1 filter condition was ignored because it is incomplete.",
		},
		{
			name:          "shows the error message of the service",
			answer:        func(string, *http.Request) answer { return answer{status: http.StatusBadRequest, body: v4Error} },
			queries:       [][]func(*queryModel){{withCountFormat}},
			expected:      []string{countPath},
			expectedError: "get failed with status code 400: Syntax error",
		},
		{
			name:          "rejects a response which is no number",
			answer:        func(string, *http.Request) answer { return answer{body: atomResult} },
			queries:       [][]func(*queryModel){{withCountFormat}},
			expected:      []string{countPath},
			expectedError: "the service did not return a number for $count",
		},
	}

	for _, table := range tables {
		t.Run(table.name, func(t *testing.T) {
			// Arrange
			service := &fakeService{answer: table.answer}
			server := httptest.NewServer(service)
			t.Cleanup(server.Close)
			ds := aDatasourceFor(t, server.URL, `{}`)

			// Act
			var response = aDataResponse()
			for _, query := range table.queries {
				request := aQueryDataRequest(withDataQuery("A", withQueryModel(query...)))
				result, err := ds.QueryData(context.Background(), &request)
				require.NoError(t, err)
				response = result.Responses["A"]
			}

			// Assert
			require.Equal(t, table.expected, service.requests)
			if table.expectedError != "" {
				require.EqualError(t, response.Error, table.expectedError)
				return
			}
			require.NoError(t, response.Error)
			expected := data.NewFrame("A", data.NewField("count", nil, []int64{table.expectedCount}))
			expected.Meta = &data.FrameMeta{ExecutedQueryString: response.Frames[0].Meta.ExecutedQueryString}
			if table.expectedNotice != "" {
				expected.AppendNotices(data.Notice{Severity: data.NoticeSeverityWarning, Text: table.expectedNotice})
			}
			require.Equal(t, data.Frames{expected}, response.Frames)
		})
	}
}

func TestCount_WithoutEntitySet(t *testing.T) {
	// Arrange
	service := &fakeService{answer: countService("1")}
	server := httptest.NewServer(service)
	t.Cleanup(server.Close)
	ds := aDatasourceFor(t, server.URL, `{}`)
	request := aQueryDataRequest(withDataQuery("A", withQueryModel(withCountFormat, func(model *queryModel) {
		model.EntitySet = entitySet{}
	})))

	// Act
	result, err := ds.QueryData(context.Background(), &request)

	// Assert
	require.NoError(t, err)
	require.NoError(t, result.Responses["A"].Error)
	require.Empty(t, result.Responses["A"].Frames)
	require.Empty(t, service.requests)
}

func TestCount_ServiceUnreachable(t *testing.T) {
	// Arrange
	ds := aDatasourceFor(t, unreachableServiceUrl(), `{}`)
	request := aQueryDataRequest(withDataQuery("A", withQueryModel(withCountFormat)))

	// Act
	result, err := ds.QueryData(context.Background(), &request)

	// Assert
	require.NoError(t, err)
	var urlErr *url.Error
	require.ErrorAs(t, result.Responses["A"].Error, &urlErr)
	require.Empty(t, result.Responses["A"].Frames)
}
