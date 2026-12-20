package plugin

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/d-velop/grafana-odata-datasource/pkg/plugin/odata"
	"github.com/stretchr/testify/require"
)

func TestQuery_ReportsTheExecutedUrl(t *testing.T) {
	selectInt32 := []func(*queryModel){withProperties(int32Prop)}
	respondWith := func(result answer) func(string, *http.Request) answer {
		return func(string, *http.Request) answer { return result }
	}
	tables := []struct {
		name          string
		userInfo      string
		serviceParams string
		jsonData      string
		answer        func(string, *http.Request) answer
		query         []func(*queryModel)
		expected      string
		expectedError string
	}{
		{
			name:     "filter and selected properties",
			answer:   respondWith(answer{body: v4Result}),
			query:    []func(*queryModel){withProperties(int32Prop), withFilterConditions(int32Eq5)},
			expected: "/Temperatures?%24filter=int32+eq+5&%24select=int32",
		},
		{
			name:     "configured space encoding",
			jsonData: `{"urlSpaceEncoding":"%20"}`,
			answer:   respondWith(answer{body: v4Result}),
			query:    []func(*queryModel){withProperties(int32Prop), withFilterConditions(int32Eq5)},
			expected: "/Temperatures?%24filter=int32%20eq%205&%24select=int32",
		},
		{
			name:   "repeated request after V2 was detected",
			answer: strictLegacyService(verboseResult, verboseError),
			query:  timeRangeQuery(),
			expected: "/Temperatures?%24filter=time+ge+datetimeoffset%272022-04-21T12%3A30%3A50Z%27+and+" +
				"time+le+datetimeoffset%272022-04-21T12%3A30%3A50Z%27&%24select=int32%2Ctime",
		},
		{
			name: "repeated request with JSON format",
			answer: func(_ string, r *http.Request) answer {
				if r.URL.Query().Get(odata.Format) == "json" {
					return answer{body: verboseResult}
				}
				return answer{body: atomResult}
			},
			query:    selectInt32,
			expected: "/Temperatures?%24select=int32&%24format=json",
		},
		{
			name:     "count",
			answer:   countService("42"),
			query:    []func(*queryModel){withCountFormat, withFilterConditions(int32Eq5)},
			expected: "/Temperatures/$count?%24filter=int32+eq+5",
		},
		{
			name:          "password and parameters of the service URL are hidden",
			userInfo:      "grafana:secret@",
			serviceParams: "?apikey=secret&sap+client=100&sap+client=200&%24format=json",
			answer:        respondWith(answer{body: v4Result}),
			query:         selectInt32,
			expected:      "/Temperatures?%24format=json&%24select=int32&apikey=xxxxx&sap+client=xxxxx&sap+client=xxxxx",
		},
		{
			name:          "error of the service",
			answer:        respondWith(answer{status: http.StatusBadRequest, body: v4Error}),
			query:         selectInt32,
			expected:      "/Temperatures?%24select=int32",
			expectedError: "get failed with status code 400: Syntax error",
		},
		{
			name:          "response without JSON",
			answer:        respondWith(answer{body: atomResult}),
			query:         selectInt32,
			expected:      "/Temperatures?%24select=int32",
			expectedError: "the service returned XML or HTML, but only JSON is supported",
		},
		{
			name:          "response with invalid JSON",
			answer:        respondWith(answer{body: `{"value":[`}),
			query:         selectInt32,
			expected:      "/Temperatures?%24select=int32",
			expectedError: "unexpected end of JSON input",
		},
		{
			name:          "error of the service for count",
			answer:        respondWith(answer{status: http.StatusBadRequest, body: v4Error}),
			query:         []func(*queryModel){withCountFormat},
			expected:      "/Temperatures/$count",
			expectedError: "get failed with status code 400: Syntax error",
		},
		{
			name:          "count response without a number",
			answer:        respondWith(answer{body: atomResult}),
			query:         []func(*queryModel){withCountFormat},
			expected:      "/Temperatures/$count",
			expectedError: "the service did not return a number for $count",
		},
	}

	for _, table := range tables {
		t.Run(table.name, func(t *testing.T) {
			// Arrange
			server := httptest.NewServer(&fakeService{answer: table.answer})
			t.Cleanup(server.Close)
			host := strings.TrimPrefix(server.URL, "http://")
			jsonData := table.jsonData
			if jsonData == "" {
				jsonData = `{}`
			}
			ds := aDatasourceFor(t, "http://"+table.userInfo+host+table.serviceParams, jsonData)
			request := aQueryDataRequest(withDataQuery("A", withQueryModel(table.query...)))

			// Act
			result, err := ds.QueryData(context.Background(), &request)

			// Assert
			require.NoError(t, err)
			response := result.Responses["A"]
			if table.expectedError == "" {
				require.NoError(t, response.Error)
			} else {
				require.ErrorContains(t, response.Error, table.expectedError)
			}
			require.Len(t, response.Frames, 1)
			userInfo := strings.Replace(table.userInfo, "secret", "xxxxx", 1)
			require.Equal(t, "http://"+userInfo+host+table.expected, response.Frames[0].Meta.ExecutedQueryString)
		})
	}
}
