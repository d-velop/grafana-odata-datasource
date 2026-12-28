package plugin

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/d-velop/grafana-odata-datasource/pkg/plugin/odata"
	"github.com/grafana/grafana-plugin-sdk-go/backend"
	"github.com/grafana/grafana-plugin-sdk-go/backend/httpclient"
	"github.com/grafana/grafana-plugin-sdk-go/backend/proxy"
	"github.com/grafana/grafana-plugin-sdk-go/config"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func TestGetClientInstance(t *testing.T) {
	// Arrange
	client := &clientMock{}
	im := managerMock{}
	ds := ODataSource{&im}

	is := ODataSourceInstance{client}
	im.On("Get", context.TODO(), mock.Anything).Return(&is, nil)

	// Act
	odataClient, err := ds.getClientInstance(context.TODO(), backend.PluginContext{})

	// Assert
	require.NoError(t, err)
	require.Equal(t, client, odataClient)
}

func TestNewODataSourceInstanceSuccess(t *testing.T) {
	// Arrange
	url := "http://localhost:8080"

	// Act
	dsi, err := newDatasourceInstance(context.TODO(), backend.DataSourceInstanceSettings{
		URL: url,
	})

	// Assert
	require.NoError(t, err)

	odsi := dsi.(*ODataSourceInstance)
	odsic := odsi.client.(*ODataClientImpl)

	require.Equal(t, url, odsic.baseUrl)
}

func TestNewODataSourceInstanceForwardsHeaders(t *testing.T) {
	tests := []struct {
		name     string
		jsonData string
		expected bool
	}{
		{name: "no forwarding configured", jsonData: `{}`, expected: false},
		{name: "empty allowed cookies", jsonData: `{"keepCookies":[]}`, expected: false},
		{name: "allowed cookies", jsonData: `{"keepCookies":["session"]}`, expected: true},
		{name: "forward OAuth identity", jsonData: `{"oauthPassThru":true}`, expected: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(http.StatusOK)
			}))
			defer server.Close()
			dsi, err := newDatasourceInstance(context.TODO(), backend.DataSourceInstanceSettings{
				URL:      server.URL,
				JSONData: []byte(tt.jsonData),
			})
			require.NoError(t, err)
			var forwardsHeaders bool
			ctx := httpclient.WithContextualMiddleware(context.TODO(),
				httpclient.MiddlewareFunc(func(opts httpclient.Options, next http.RoundTripper) http.RoundTripper {
					forwardsHeaders = opts.ForwardHTTPHeaders
					return next
				}))

			// Act
			_, err = dsi.(*ODataSourceInstance).client.GetServiceRoot(ctx)

			// Assert
			require.NoError(t, err)
			require.Equal(t, tt.expected, forwardsHeaders)
		})
	}
}

func TestNewODataSourceInstanceInvalidJSON(t *testing.T) {
	// Act
	dsi, err := newDatasourceInstance(context.TODO(), backend.DataSourceInstanceSettings{
		URL:      "http://localhost:8080",
		JSONData: []byte(`this is no json`),
	})

	// Assert
	require.Error(t, err)
	require.Nil(t, dsi)
}

func TestCallResource(t *testing.T) {
	tables := []struct {
		name        string
		req         *backend.CallResourceRequest
		expRespCode int
	}{
		{
			name: "Call not found absolute",
			req: &backend.CallResourceRequest{
				Path: "http://localhost:8080/path/does/not/exist",
			},
			expRespCode: 404,
		},
		{
			name: "Call not found",
			req: &backend.CallResourceRequest{
				Path: "/path/does/not/exist",
			},
			expRespCode: 404,
		},
		{
			name: "Call metadata, success",
			req: &backend.CallResourceRequest{
				Path: "metadata",
			},
			expRespCode: 200,
		},
	}

	for _, table := range tables {
		t.Run(table.name, func(t *testing.T) {
			// Arrange
			body := "<?xml version=\"1.0\" encoding=\"utf-8\"?><edmx:Edmx Version=\"4.0\" xmlns:edmx=\"https://docs.oasis-open.org/odata/ns/edmx\"></edmx:Edmx>"
			client := &clientMock{
				statusCode: table.expRespCode,
				body:       []byte(body),
			}
			im := managerMock{}
			ds := ODataSource{&im}

			is := ODataSourceInstance{client}
			im.On("Get", context.TODO(), mock.Anything).Return(&is, nil)
			crs := callResourceResponseSenderMock{}

			// Act
			err := ds.CallResource(context.TODO(), table.req, &crs)

			// Assert
			require.NoError(t, err)
			require.Equal(t, table.expRespCode, crs.csr.Status)
		})
	}
}

func TestCallResourceMetadata(t *testing.T) {
	tables := []struct {
		name        string
		respXml     odata.Edmx
		respErr     error
		expRespCode int
		expResponse schema
	}{
		{
			name:        "Minimal metadata response",
			respXml:     anOdataEdmx("4.0"),
			respErr:     nil,
			expRespCode: 200,
			expResponse: aSchema(),
		},
		{
			name: "Full metadata response",
			respXml: anOdataEdmx("4.0",
				withDataService(
					withSchema("some-namespace",
						withEntityType("entity-type-name",
							withKey("key-name",
								withPropertyRef("property-name")),
							withProperty("property-name", "property-type")),
						withEntityContainer("entity-container-name",
							withEntitySet("entity-set-name", "some-namespace.entity-set-name"))))),
			respErr:     nil,
			expRespCode: 200,
			expResponse: aSchema(
				withEntityTypeResource("entity-type-name", "some-namespace",
					withPropertyResource("property-name", "property-type")),
				withEntitySetResource("entity-set-name", "some-namespace.entity-set-name")),
		},
		{
			name: "Enumeration types and type definitions",
			respXml: anOdataEdmx("4.0",
				withDataService(
					withSchema("first",
						withEnumType("Gender"),
						withTypeDefinition("Weight", "Edm.Decimal")),
					withSchema("second",
						withEnumType("Level"),
						withEnumType("Color"),
						withTypeDefinition("Code", "Edm.String")))),
			expRespCode: 200,
			expResponse: aSchema(func(resource *schema) {
				resource.EnumTypes = []string{"first.Gender", "second.Level", "second.Color"}
				resource.TypeDefinitions = map[string]string{"first.Weight": "Edm.Decimal", "second.Code": "Edm.String"}
			}),
		},
	}

	for _, table := range tables {
		t.Run(table.name, func(t *testing.T) {
			// Arrange
			body, _ := xml.Marshal(table.respXml)
			client := &clientMock{
				body:       body,
				err:        table.respErr,
				statusCode: table.expRespCode,
			}
			im := managerMock{}
			ds := ODataSource{&im}

			is := ODataSourceInstance{client}
			im.On("Get", context.TODO(), mock.Anything).Return(&is, nil)
			crs := callResourceResponseSenderMock{}

			// Act
			err := ds.getMetadata(context.TODO(), &backend.CallResourceRequest{Path: "metadata"}, &crs)

			// Assert
			require.NoError(t, err)
			require.Equal(t, table.expRespCode, crs.csr.Status)

			// Parse crs.csr.Body into a metadataResponse struct
			var resp schema
			err = json.Unmarshal(crs.csr.Body, &resp)
			require.NoError(t, err)

			require.Equal(t, table.expResponse, resp)
		})
	}
}

func TestNewODataSource_QueriesTheConfiguredService(t *testing.T) {
	// Arrange
	service := &fakeService{answer: func(string, *http.Request) answer { return answer{body: v4Result} }}
	server := httptest.NewServer(service)
	t.Cleanup(server.Close)
	instance, err := NewODataSource(context.Background(), backend.DataSourceInstanceSettings{})
	require.NoError(t, err)
	request := aQueryDataRequest(withDataQuery("A", withQueryModel(timeRangeQuery()...)))
	request.PluginContext = backend.PluginContext{
		DataSourceInstanceSettings: &backend.DataSourceInstanceSettings{URL: server.URL, JSONData: []byte(`{}`)},
	}

	// Act
	result, err := instance.(*ODataSource).QueryData(context.Background(), &request)

	// Assert
	require.NoError(t, err)
	require.NoError(t, result.Responses["A"].Error)
	requireSingleValue(t, result.Responses["A"])
	require.Equal(t, []string{"/Temperatures | " + plainTimeRange}, service.requests)
}

func TestNewODataSourceInstanceInvalidCACertificate(t *testing.T) {
	tests := []struct {
		name     string
		jsonData string
	}{
		{name: "without client credentials", jsonData: `{"tlsAuthWithCACert":true}`},
		{name: "with client credentials", jsonData: `{"tlsAuthWithCACert":true,"oauth2ClientCredentials":true,` +
			`"oauth2TokenUrl":"http://localhost/token","oauth2ClientId":"grafana"}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			dsi, err := newDatasourceInstance(context.TODO(), backend.DataSourceInstanceSettings{
				URL:                     "http://localhost:8080",
				JSONData:                []byte(tt.jsonData),
				DecryptedSecureJSONData: map[string]string{"tlsCACert": "no certificate"},
			})

			// Assert
			require.ErrorContains(t, err, "failed to parse TLS CA PEM certificate")
			require.Nil(t, dsi)
		})
	}
}

func TestNewODataSourceInstanceInvalidProxyConfiguration(t *testing.T) {
	// Arrange
	ctx := config.WithGrafanaConfig(context.TODO(), config.NewGrafanaCfg(map[string]string{
		proxy.PluginSecureSocksProxyEnabled:       "true",
		proxy.PluginSecureSocksProxyAllowInsecure: "maybe",
	}))

	// Act
	dsi, err := newDatasourceInstance(ctx, backend.DataSourceInstanceSettings{URL: "http://localhost:8080"})

	// Assert
	require.ErrorContains(t, err, "value must be a boolean")
	require.Nil(t, dsi)
}

func TestNewODataSource_ReportsADataSourceWhichCannotBeCreated(t *testing.T) {
	// Arrange
	instance, err := NewODataSource(context.Background(), backend.DataSourceInstanceSettings{})
	require.NoError(t, err)
	ds := instance.(*ODataSource)
	pluginContext := backend.PluginContext{
		DataSourceInstanceSettings: &backend.DataSourceInstanceSettings{
			URL:      "http://localhost:8080",
			JSONData: []byte(`{"dateTimeTimezone":"Mars/Olympus_Mons"}`),
		},
	}
	const expected = "invalid time zone of Edm.DateTime"

	t.Run("query", func(t *testing.T) {
		// Act
		_, err := ds.QueryData(context.Background(), &backend.QueryDataRequest{PluginContext: pluginContext})

		// Assert
		require.ErrorContains(t, err, expected)
	})
	t.Run("health check", func(t *testing.T) {
		// Act
		result, err := ds.CheckHealth(context.Background(), &backend.CheckHealthRequest{PluginContext: pluginContext})

		// Assert
		require.NoError(t, err)
		require.Equal(t, backend.HealthStatusError, result.Status)
		require.Contains(t, result.Message, expected)
	})
	t.Run("metadata", func(t *testing.T) {
		// Arrange
		sender := callResourceResponseSenderMock{}

		// Act
		err := ds.CallResource(context.Background(),
			&backend.CallResourceRequest{PluginContext: pluginContext, Path: "metadata"}, &sender)

		// Assert
		require.NoError(t, err)
		require.Contains(t, sentMessage(t, sender), expected)
	})
}

func sentMessage(t *testing.T, sender callResourceResponseSenderMock) string {
	t.Helper()
	require.Equal(t, http.StatusBadGateway, sender.csr.Status)
	require.Equal(t, []string{"application/json"}, sender.csr.Headers["Content-Type"])
	var body struct {
		Message string `json:"message"`
	}
	require.NoError(t, json.Unmarshal(sender.csr.Body, &body))
	return body.Message
}

func TestCallResourceMetadataFailures(t *testing.T) {
	respondWith := func(status int, body string) func(t *testing.T) ODataClient {
		return func(t *testing.T) ODataClient {
			return GetOC(t, "*", func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(status)
				_, _ = w.Write([]byte(body))
			})
		}
	}
	tests := []struct {
		name     string
		client   func(t *testing.T) ODataClient
		expected string
	}{
		{
			name: "service unreachable",
			client: func(*testing.T) ODataClient {
				return &ODataClientImpl{httpClient: &http.Client{}, baseUrl: unreachableServiceUrl()}
			},
			expected: "connection refused",
		},
		{name: "unauthorized", client: respondWith(401, ""), expected: "the service returned status code 401, check the credentials"},
		{name: "forbidden", client: respondWith(403, ""), expected: "the service returned status code 403, check the credentials"},
		{name: "not found", client: respondWith(404, ""), expected: "the service returned status code 404, check the URL"},
		{name: "error of the service", client: respondWith(500, ""), expected: "the service returned status code 500"},
		{
			name:     "metadata as JSON",
			client:   respondWith(200, `{"$Version":"4.0"}`),
			expected: "the service did not return its metadata as XML: EOF",
		},
		{
			name:     "response breaks off",
			client:   func(t *testing.T) ODataClient { return GetOC(t, "*", breaksOff("<edmx:Edmx")) },
			expected: "unexpected EOF",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			im := managerMock{}
			ds := ODataSource{&im}
			im.On("Get", context.TODO(), mock.Anything).Return(&ODataSourceInstance{tt.client(t)}, nil)
			sender := callResourceResponseSenderMock{}

			// Act
			err := ds.CallResource(context.TODO(), &backend.CallResourceRequest{Path: "metadata"}, &sender)

			// Assert
			require.NoError(t, err)
			message := sentMessage(t, sender)
			require.True(t, strings.HasSuffix(message, tt.expected), message)
		})
	}
}

func TestUnreachableService_HidesSecretsOfTheUrl(t *testing.T) {
	// Arrange
	host := strings.TrimPrefix(unreachableServiceUrl(), "http://")
	ds := aDatasourceFor(t, "http://grafana:secret@"+host+"/odata?apikey=secret", `{}`)
	sender := callResourceResponseSenderMock{}
	request := aQueryDataRequest(withDataQuery("A", withQueryModel(withProperties(int32Prop))))

	// Act
	health, err := ds.CheckHealth(context.Background(), &backend.CheckHealthRequest{})
	require.NoError(t, err)
	require.NoError(t, ds.CallResource(context.Background(), &backend.CallResourceRequest{Path: "metadata"}, &sender))
	result, err := ds.QueryData(context.Background(), &request)
	require.NoError(t, err)

	// Assert
	for path, message := range map[string]string{
		"/odata?apikey=xxxxx":                              health.Message,
		"/odata/$metadata?apikey=xxxxx":                    sentMessage(t, sender),
		"/odata/Temperatures?%24select=int32&apikey=xxxxx": result.Responses["A"].Error.Error(),
	} {
		require.Contains(t, message, "http://grafana:xxxxx@"+host+path)
		require.NotContains(t, message, "secret")
	}
}
