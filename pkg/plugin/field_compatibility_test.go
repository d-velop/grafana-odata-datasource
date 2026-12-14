package plugin

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/d-velop/grafana-odata-datasource/pkg/plugin/odata"
	"github.com/grafana/grafana-plugin-sdk-go/backend"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

type recordedRequest struct {
	uri    string
	accept string
}

func aV4Service(t *testing.T) (*httptest.Server, *[]recordedRequest) {
	t.Helper()
	requests := &[]recordedRequest{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		*requests = append(*requests, recordedRequest{uri: r.URL.RequestURI(), accept: r.Header.Get("Accept")})
		w.Header().Set("OData-Version", "4.0")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"@odata.context":"$metadata#Things","value":[]}`))
	}))
	t.Cleanup(server.Close)
	return server, requests
}

func aDatasourceFor(t *testing.T, url string, jsonData string) ODataSource {
	t.Helper()
	instance, err := newDatasourceInstance(context.Background(), backend.DataSourceInstanceSettings{
		URL:      url,
		JSONData: []byte(jsonData),
	})
	require.NoError(t, err)
	im := managerMock{}
	im.On("Get", mock.Anything, mock.Anything).Return(instance, nil)
	return ODataSource{&im}
}

func withPropertyOfType(name string, propertyType string) func(*property) {
	return func(p *property) {
		p.Name = name
		p.Type = propertyType
	}
}

func TestFieldCompatibility_QueryRequestsToV4ServicesMatchRelease121(t *testing.T) {
	const timeRangePlus = "time+ge+2022-04-21T12%3A30%3A50Z+and+time+le+2022-04-21T12%3A30%3A50Z"
	const timeRangePercent = "time%20ge%202022-04-21T12%3A30%3A50Z%20and%20time%20le%202022-04-21T12%3A30%3A50Z"
	const filtersOfEveryType = "string+eq+%27Hello%27+and+int32+eq+5+and+int64+ge+42+and+decimal+gt+12.34" +
		"+and+double+lt+1.5+and+single+eq+0.15+and+guid+eq+12345678-1234-1234-1234-123456789abc" +
		"+and+date+ge+2022-04-21+and+boolean+eq+true+and+timestamp+lt+2022-04-21T00%3A00%3A00Z"

	tables := []struct {
		name     string
		path     string
		jsonData string
		query    []func(*queryModel)
		expected string
	}{
		{
			name:     "no settings",
			path:     "/odata",
			jsonData: `{}`,
			query:    []func(*queryModel){withTimeProperty("time"), withProperties(int32Prop)},
			expected: "/odata/Temperatures?%24filter=" + timeRangePlus + "&%24select=int32%2Ctime",
		},
		{
			name:     "space encoding plus",
			path:     "/odata",
			jsonData: `{"urlSpaceEncoding":"+"}`,
			query:    []func(*queryModel){withTimeProperty("time"), withProperties(int32Prop)},
			expected: "/odata/Temperatures?%24filter=" + timeRangePlus + "&%24select=int32%2Ctime",
		},
		{
			name:     "space encoding percent",
			path:     "/odata",
			jsonData: `{"urlSpaceEncoding":"%20"}`,
			query:    []func(*queryModel){withTimeProperty("time"), withProperties(int32Prop)},
			expected: "/odata/Temperatures?%24filter=" + timeRangePercent + "&%24select=int32%2Ctime",
		},
		{
			name:     "forwarded OAuth identity",
			path:     "/odata",
			jsonData: `{"oauthPassThru":true}`,
			query:    []func(*queryModel){withTimeProperty("time"), withProperties(int32Prop)},
			expected: "/odata/Temperatures?%24filter=" + timeRangePlus + "&%24select=int32%2Ctime",
		},
		{
			name:     "URL with trailing slash",
			path:     "/odata/",
			jsonData: `{}`,
			query:    []func(*queryModel){withProperties(int32Prop)},
			expected: "/odata/Temperatures?%24select=int32",
		},
		{
			name:     "URL with query parameters",
			path:     "/odata?sap-client=100",
			jsonData: `{}`,
			query:    []func(*queryModel){withProperties(int32Prop)},
			expected: "/odata/Temperatures?%24select=int32&sap-client=100",
		},
		{
			name:     "filters of every type",
			path:     "/odata",
			jsonData: `{}`,
			query: []func(*queryModel){withProperties(int32Prop), withFilterConditions(
				withFilterCondition(stringProp, "eq", "Hello"),
				withFilterCondition(int32Prop, "eq", "5"),
				withFilterCondition(withPropertyOfType("int64", odata.EdmInt64), "ge", "42"),
				withFilterCondition(withPropertyOfType("decimal", odata.EdmDecimal), "gt", "12.34"),
				withFilterCondition(withPropertyOfType("double", odata.EdmDouble), "lt", "1.5"),
				withFilterCondition(withPropertyOfType("single", odata.EdmSingle), "eq", "0.15"),
				withFilterCondition(withPropertyOfType("guid", odata.EdmGuid), "eq", "12345678-1234-1234-1234-123456789abc"),
				withFilterCondition(withPropertyOfType("date", odata.EdmDate), "ge", "2022-04-21"),
				withFilterCondition(booleanProp, "eq", "true"),
				withFilterCondition(withPropertyOfType("timestamp", odata.EdmDateTimeOffset), "lt", "2022-04-21T00:00:00Z"),
			)},
			expected: "/odata/Temperatures?%24filter=" + filtersOfEveryType + "&%24select=int32",
		},
	}

	for _, table := range tables {
		t.Run(table.name, func(t *testing.T) {
			// Arrange
			server, requests := aV4Service(t)
			ds := aDatasourceFor(t, server.URL+table.path, table.jsonData)
			request := aQueryDataRequest(withDataQuery("A", withQueryModel(table.query...)))

			// Act
			first, err := ds.QueryData(context.Background(), &request)
			require.NoError(t, err)
			second, err := ds.QueryData(context.Background(), &request)
			require.NoError(t, err)

			// Assert
			require.NoError(t, first.Responses["A"].Error)
			require.NoError(t, second.Responses["A"].Error)
			expected := recordedRequest{uri: table.expected, accept: "application/json"}
			require.Equal(t, []recordedRequest{expected, expected}, *requests)
		})
	}
}

func TestFieldCompatibility_HealthCheckRequestsConfiguredUrlUnchanged(t *testing.T) {
	for _, path := range []string{"/odata", "/odata/", "/odata/?sap-client=100"} {
		t.Run(path, func(t *testing.T) {
			// Arrange
			server, requests := aV4Service(t)
			ds := aDatasourceFor(t, server.URL+path, `{}`)

			// Act
			result, err := ds.CheckHealth(context.Background(), &backend.CheckHealthRequest{})

			// Assert
			require.NoError(t, err)
			require.Equal(t, backend.HealthStatusOk, result.Status)
			require.Equal(t, []recordedRequest{{uri: path, accept: "application/json"}}, *requests)
		})
	}
}

func TestFieldCompatibility_MetadataRequestIsUnchanged(t *testing.T) {
	for path, expected := range map[string]string{
		"/odata":                "/odata/$metadata",
		"/odata/":               "/odata/$metadata",
		"/odata?sap-client=100": "/odata/$metadata?sap-client=100",
	} {
		t.Run(path, func(t *testing.T) {
			// Arrange
			server, requests := aV4Service(t)
			ds := aDatasourceFor(t, server.URL+path, `{}`)

			// Act
			_ = ds.CallResource(context.Background(), &backend.CallResourceRequest{Path: "metadata"}, &callResourceResponseSenderMock{})

			// Assert
			require.Equal(t, []recordedRequest{{uri: expected, accept: "application/xml"}}, *requests)
		})
	}
}

func TestFieldCompatibility_ValuesOfV4ServicesMatchRelease121(t *testing.T) {
	// Arrange
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("OData-Version", "4.0")
		_, _ = w.Write([]byte(`{"@odata.context":"$metadata#Things","value":[` +
			`{"time":"2022-04-21T12:30:50.123Z","int32":5,"int64":42,"decimal":12.5,"boolean":true,"string":"Hello"},` +
			`{"time":"2022-04-21T14:30:50+02:00","int32":null,"string":"World"}]}`))
	}))
	t.Cleanup(server.Close)
	ds := aDatasourceFor(t, server.URL, `{}`)
	request := aQueryDataRequest(withDataQuery("A", withQueryModel(withTimeProperty("time"), withProperties(int32Prop,
		withPropertyOfType("int64", odata.EdmInt64), withPropertyOfType("decimal", odata.EdmDecimal), booleanProp, stringProp))))

	// Act
	result, err := ds.QueryData(context.Background(), &request)

	// Assert
	require.NoError(t, err)
	response := result.Responses["A"]
	require.NoError(t, response.Error)
	require.Len(t, response.Frames, 1)
	frame := response.Frames[0]
	require.Equal(t, 2, frame.Rows())
	first, second := frame.RowCopy(0), frame.RowCopy(1)
	require.True(t, first[0].(*time.Time).Equal(time.Date(2022, 4, 21, 12, 30, 50, 123000000, time.UTC)))
	require.Equal(t, int32(5), *first[1].(*int32))
	require.Equal(t, int64(42), *first[2].(*int64))
	require.Equal(t, 12.5, *first[3].(*float64))
	require.Equal(t, true, *first[4].(*bool))
	require.Equal(t, "Hello", *first[5].(*string))
	require.True(t, second[0].(*time.Time).Equal(time.Date(2022, 4, 21, 12, 30, 50, 0, time.UTC)))
	require.Nil(t, second[1])
	require.Equal(t, "World", *second[5].(*string))
}

func TestFieldCompatibility_FailedQueryReportsStatusCode(t *testing.T) {
	tables := []struct {
		name     string
		body     string
		expected string
	}{
		{
			name:     "unknown body as in release 1.2.1",
			body:     "<html><body>" + strings.Repeat("internal ", 1000) + "</body></html>",
			expected: "get failed with status code 400",
		},
		{
			name:     "OData error",
			body:     `{"error":{"code":"","message":"Unknown property","innererror":{"stacktrace":"internal"}}}`,
			expected: "get failed with status code 400: Unknown property",
		},
	}
	for _, table := range tables {
		t.Run(table.name, func(t *testing.T) {
			// Arrange
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("OData-Version", "4.0")
				w.WriteHeader(http.StatusBadRequest)
				_, _ = w.Write([]byte(table.body))
			}))
			t.Cleanup(server.Close)
			ds := aDatasourceFor(t, server.URL, `{}`)
			request := aQueryDataRequest(withDataQuery("A", withQueryModel(withProperties(int32Prop))))

			// Act
			result, err := ds.QueryData(context.Background(), &request)

			// Assert
			require.NoError(t, err)
			require.EqualError(t, result.Responses["A"].Error, table.expected)
		})
	}
}
