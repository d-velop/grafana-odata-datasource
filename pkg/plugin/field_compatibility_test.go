package plugin

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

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
