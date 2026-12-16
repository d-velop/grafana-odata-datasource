package plugin

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/d-velop/grafana-odata-datasource/pkg/plugin/odata"
	"github.com/grafana/grafana-plugin-sdk-go/backend"
	"github.com/grafana/grafana-plugin-sdk-go/backend/httpclient"
	"github.com/stretchr/testify/require"
)

const (
	plainTimeRange  = "time ge 2022-04-21T12:30:50Z and time le 2022-04-21T12:30:50Z"
	legacyTimeRange = "time ge datetimeoffset'2022-04-21T12:30:50Z' and time le datetimeoffset'2022-04-21T12:30:50Z'"

	verboseResult = `{"d":{"results":[{"__metadata":{"type":"Temperature"},"time":"/Date(1650544250000)/","int32":5}]}}`
	verboseArray  = `{"d":[{"__metadata":{"type":"Temperature"},"time":"/Date(1650544250000)/","int32":5}]}`
	verboseError  = `{"error":{"code":"","message":{"lang":"en-US","value":"Syntax error"}}}`
	lightResult   = `{"odata.metadata":"$metadata#Temperatures","value":[{"time":"2022-04-21T12:30:50Z","int32":5}]}`
	lightError    = `{"odata.error":{"code":"","message":{"lang":"en-US","value":"Syntax error"}}}`
	v4Result      = `{"@odata.context":"$metadata#Temperatures","value":[{"time":"2022-04-21T12:30:50Z","int32":5}]}`
	v4Error       = `{"error":{"code":"","message":"Syntax error"}}`
	bareResult    = `{"value":[{"time":"2022-04-21T12:30:50Z","int32":5}]}`
	atomResult    = `<?xml version="1.0"?><feed xmlns:d="http://schemas.microsoft.com/ado/2007/08/dataservices"></feed>`
)

type answer struct {
	status int
	header map[string]string
	body   string
}

type fakeService struct {
	mutex    sync.Mutex
	requests []string
	answer   func(filter string, r *http.Request) answer
}

func (service *fakeService) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	service.mutex.Lock()
	defer service.mutex.Unlock()
	entry := r.URL.Path
	for _, parameter := range []string{odata.Filter, odata.Format} {
		if value := r.URL.Query().Get(parameter); value != "" {
			entry += " | " + value
		}
	}
	service.requests = append(service.requests, entry)
	result := service.answer(r.URL.Query().Get(odata.Filter), r)
	for name, value := range result.header {
		w.Header().Set(name, value)
	}
	if result.status != 0 {
		w.WriteHeader(result.status)
	}
	_, _ = w.Write([]byte(result.body))
}

func strictLegacyService(result string, error string) func(string, *http.Request) answer {
	return func(filter string, _ *http.Request) answer {
		if strings.Contains(filter, "ge 2022") {
			return answer{status: http.StatusBadRequest, body: error}
		}
		return answer{body: result}
	}
}

func strictV4Service(filter string, _ *http.Request) answer {
	if strings.Contains(filter, "datetimeoffset'") {
		return answer{status: http.StatusBadRequest, body: v4Error}
	}
	return answer{body: v4Result}
}

func timeRangeQuery() []func(*queryModel) {
	return []func(*queryModel){withTimeProperty("time"), withProperties(int32Prop)}
}

func TestCompatibility(t *testing.T) {
	const entitySet = "/Temperatures"
	tables := []struct {
		name          string
		jsonData      string
		path          string
		answer        func(string, *http.Request) answer
		query         []func(*queryModel)
		expected      []string
		expectedError string
	}{
		{
			name:     "V2 is learned from the error format and remembered",
			answer:   strictLegacyService(verboseResult, verboseError),
			query:    timeRangeQuery(),
			expected: []string{entitySet + " | " + plainTimeRange, entitySet + " | " + legacyTimeRange, entitySet + " | " + legacyTimeRange},
		},
		{
			name:     "V2 with an array as result",
			answer:   strictLegacyService(verboseArray, verboseError),
			query:    timeRangeQuery(),
			expected: []string{entitySet + " | " + plainTimeRange, entitySet + " | " + legacyTimeRange, entitySet + " | " + legacyTimeRange},
		},
		{
			name:     "V3 is learned from the error format and remembered",
			answer:   strictLegacyService(lightResult, lightError),
			query:    timeRangeQuery(),
			expected: []string{entitySet + " | " + plainTimeRange, entitySet + " | " + legacyTimeRange, entitySet + " | " + legacyTimeRange},
		},
		{
			name: "error without format is resolved by the header",
			answer: func(filter string, _ *http.Request) answer {
				if strings.Contains(filter, "ge 2022") {
					return answer{status: http.StatusBadRequest, header: map[string]string{"DataServiceVersion": "1.0;"}}
				}
				return answer{body: lightResult}
			},
			query:    timeRangeQuery(),
			expected: []string{entitySet + " | " + plainTimeRange, entitySet + " | " + legacyTimeRange, entitySet + " | " + legacyTimeRange},
		},
		{
			name:     "error without any hint is resolved by the service root",
			answer:   strictLegacyService(lightResult, ""),
			query:    timeRangeQuery(),
			expected: []string{entitySet + " | " + plainTimeRange, "/", entitySet + " | " + legacyTimeRange, entitySet + " | " + legacyTimeRange},
		},
		{
			name: "service root is consulted only once",
			answer: func(string, *http.Request) answer {
				return answer{status: http.StatusBadRequest}
			},
			query:         timeRangeQuery(),
			expected:      []string{entitySet + " | " + plainTimeRange, "/", entitySet + " | " + plainTimeRange},
			expectedError: "get failed with status code 400",
		},
		{
			name: "successful answer of a legacy service is repeated if the filter differs",
			answer: func(string, *http.Request) answer {
				return answer{body: lightResult}
			},
			query: []func(*queryModel){withProperties(int32Prop), withFilterConditions(
				withFilterCondition(withPropertyOfType("single", odata.EdmSingle), "eq", "0.15"))},
			expected: []string{entitySet + " | single eq 0.15", entitySet + " | single eq 0.15f", entitySet + " | single eq 0.15f"},
		},
		{
			name: "successful answer of a legacy service is kept if the filter is the same",
			answer: func(string, *http.Request) answer {
				return answer{body: verboseResult}
			},
			query:    []func(*queryModel){withProperties(int32Prop), withFilterConditions(int32Eq5)},
			expected: []string{entitySet + " | int32 eq 5", entitySet + " | int32 eq 5"},
		},
		{
			name:     "V4 needs no additional request",
			answer:   strictV4Service,
			query:    timeRangeQuery(),
			expected: []string{entitySet + " | " + plainTimeRange, entitySet + " | " + plainTimeRange},
		},
		{
			name: "V4 error is not repeated",
			answer: func(string, *http.Request) answer {
				return answer{status: http.StatusBadRequest, body: v4Error}
			},
			query:         timeRangeQuery(),
			expected:      []string{entitySet + " | " + plainTimeRange, entitySet + " | " + plainTimeRange},
			expectedError: "get failed with status code 400: Syntax error",
		},
		{
			name: "service without any hint is used like V4",
			answer: func(string, *http.Request) answer {
				return answer{body: bareResult}
			},
			query:    timeRangeQuery(),
			expected: []string{entitySet + " | " + plainTimeRange, entitySet + " | " + plainTimeRange},
		},
		{
			name: "errors of a gateway do not reveal the protocol",
			answer: func(string, *http.Request) answer {
				return answer{status: http.StatusServiceUnavailable, body: verboseError}
			},
			query:         timeRangeQuery(),
			expected:      []string{entitySet + " | " + plainTimeRange, entitySet + " | " + plainTimeRange},
			expectedError: "get failed with status code 503: Syntax error",
		},
		{
			name:     "configured V2 is used from the first request",
			jsonData: `{"odataVersion":"V2"}`,
			answer:   strictLegacyService(verboseResult, verboseError),
			query:    timeRangeQuery(),
			expected: []string{entitySet + " | " + legacyTimeRange, entitySet + " | " + legacyTimeRange},
		},
		{
			name:     "configured V3 is used from the first request",
			jsonData: `{"odataVersion":"V3"}`,
			answer:   strictLegacyService(lightResult, lightError),
			query:    timeRangeQuery(),
			expected: []string{entitySet + " | " + legacyTimeRange, entitySet + " | " + legacyTimeRange},
		},
		{
			name:          "configured V4 disables the detection",
			jsonData:      `{"odataVersion":"V4"}`,
			answer:        strictLegacyService(lightResult, lightError),
			query:         timeRangeQuery(),
			expected:      []string{entitySet + " | " + plainTimeRange, entitySet + " | " + plainTimeRange},
			expectedError: "get failed with status code 400: Syntax error",
		},
		{
			name:     "configured Auto behaves like a missing setting",
			jsonData: `{"odataVersion":"Auto"}`,
			answer:   strictLegacyService(verboseResult, verboseError),
			query:    timeRangeQuery(),
			expected: []string{entitySet + " | " + plainTimeRange, entitySet + " | " + legacyTimeRange, entitySet + " | " + legacyTimeRange},
		},
		{
			name: "JSON is requested explicitly if the service returns XML",
			answer: func(_ string, r *http.Request) answer {
				if r.URL.Query().Get(odata.Format) == "json" {
					return answer{body: verboseResult}
				}
				return answer{body: atomResult}
			},
			query:    []func(*queryModel){withProperties(int32Prop)},
			expected: []string{entitySet, entitySet + " | json", entitySet + " | json"},
		},
		{
			name: "service without JSON support",
			answer: func(_ string, r *http.Request) answer {
				if r.URL.Query().Has(odata.Format) {
					return answer{status: http.StatusBadRequest}
				}
				return answer{body: atomResult}
			},
			query:         []func(*queryModel){withProperties(int32Prop)},
			expected:      []string{entitySet, entitySet + " | json", entitySet, entitySet + " | json"},
			expectedError: "the service returned XML or HTML, but only JSON is supported",
		},
		{
			name: "format of the configured URL is kept",
			path: "/?$format=verbosejson",
			answer: func(string, *http.Request) answer {
				return answer{body: atomResult}
			},
			query:         []func(*queryModel){withProperties(int32Prop)},
			expected:      []string{entitySet + " | verbosejson", entitySet + " | verbosejson"},
			expectedError: "the service returned XML or HTML, but only JSON is supported",
		},
	}

	for _, table := range tables {
		t.Run(table.name, func(t *testing.T) {
			// Arrange
			service := &fakeService{answer: table.answer}
			server := httptest.NewServer(service)
			t.Cleanup(server.Close)
			jsonData := table.jsonData
			if jsonData == "" {
				jsonData = `{}`
			}
			ds := aDatasourceFor(t, server.URL+table.path, jsonData)
			request := aQueryDataRequest(withDataQuery("A", withQueryModel(table.query...)))

			// Act
			_, err := ds.QueryData(context.Background(), &request)
			require.NoError(t, err)
			result, err := ds.QueryData(context.Background(), &request)

			// Assert
			require.NoError(t, err)
			require.Equal(t, table.expected, service.requests)
			response := result.Responses["A"]
			if table.expectedError != "" {
				require.EqualError(t, response.Error, table.expectedError)
				return
			}
			require.NoError(t, response.Error)
			requireSingleValue(t, response)
		})
	}
}

func requireSingleValue(t *testing.T, response backend.DataResponse) {
	t.Helper()
	require.Len(t, response.Frames, 1)
	frame := response.Frames[0]
	require.Equal(t, 1, frame.Rows())
	row := frame.RowCopy(0)
	require.Equal(t, int32(5), *row[len(row)-1].(*int32))
	if len(row) > 1 {
		require.True(t, row[0].(*time.Time).Equal(time.Date(2022, 4, 21, 12, 30, 50, 0, time.UTC)))
	}
}

func TestCompatibility_FollowsChangedService(t *testing.T) {
	// Arrange
	service := &fakeService{answer: strictLegacyService(verboseResult, verboseError)}
	server := httptest.NewServer(service)
	t.Cleanup(server.Close)
	ds := aDatasourceFor(t, server.URL, `{}`)
	request := aQueryDataRequest(withDataQuery("A", withQueryModel(timeRangeQuery()...)))
	_, err := ds.QueryData(context.Background(), &request)
	require.NoError(t, err)
	service.answer = strictV4Service
	service.requests = nil

	// Act
	first, err := ds.QueryData(context.Background(), &request)
	require.NoError(t, err)
	second, err := ds.QueryData(context.Background(), &request)
	require.NoError(t, err)

	// Assert
	requireSingleValue(t, first.Responses["A"])
	requireSingleValue(t, second.Responses["A"])
	require.Equal(t, []string{
		"/Temperatures | " + legacyTimeRange,
		"/Temperatures | " + plainTimeRange,
		"/Temperatures | " + plainTimeRange,
	}, service.requests)
}

func TestQuery_ReportsResponsesWithoutEntities(t *testing.T) {
	for name, table := range map[string]struct {
		body     string
		expected int
	}{
		"single entity":  {body: `{"@odata.context":"$metadata#Me","int32":5}`, expected: 1},
		"empty V4 list":  {body: `{"@odata.context":"$metadata#Temperatures","value":[]}`},
		"empty V2 list":  {body: `{"d":{"results":[]}}`},
		"empty V2 array": {body: `{"d":[]}`},
	} {
		t.Run(name, func(t *testing.T) {
			// Arrange
			server := httptest.NewServer(&fakeService{answer: func(string, *http.Request) answer {
				return answer{body: table.body}
			}})
			t.Cleanup(server.Close)
			ds := aDatasourceFor(t, server.URL, `{}`)
			request := aQueryDataRequest(withDataQuery("A", withQueryModel(withProperties(int32Prop))))

			// Act
			result, err := ds.QueryData(context.Background(), &request)

			// Assert
			require.NoError(t, err)
			response := result.Responses["A"]
			require.NoError(t, response.Error)
			require.Len(t, response.Frames, 1)
			require.Len(t, response.Frames[0].Meta.Notices, table.expected)
		})
	}
}

func TestCheckHealth_ReportsVersion(t *testing.T) {
	const (
		success    = "Data Source is working as expected."
		v4Root     = `{"@odata.context":"$metadata","value":[]}`
		legacyRoot = `{"d":{"EntitySets":["Temperatures"]}}`
	)
	tables := []struct {
		name     string
		jsonData string
		root     answer
		expected string
	}{
		{name: "V4 detected", jsonData: `{}`, root: answer{body: v4Root}, expected: success + " Detected OData version: V4."},
		{name: "V2 detected", jsonData: `{"odataVersion":"Auto"}`, root: answer{body: legacyRoot}, expected: success + " Detected OData version: V2/V3."},
		{name: "detected by header", jsonData: `{}`, root: answer{header: map[string]string{"OData-Version": "4.0"}, body: "<service/>"}, expected: success + " Detected OData version: V4."},
		{name: "nothing detected", jsonData: `{}`, root: answer{body: `{"value":[]}`}, expected: success},
		{name: "configured version matches", jsonData: `{"odataVersion":"V3"}`, root: answer{body: legacyRoot}, expected: success},
		{name: "configured version, nothing detected", jsonData: `{"odataVersion":"V2"}`, root: answer{}, expected: success},
		{
			name: "V4 configured for a V2 service", jsonData: `{"odataVersion":"V4"}`, root: answer{body: legacyRoot},
			expected: "The service is available, but it uses OData V2/V3 while V4 is configured. Filters may fail, consider changing the OData version to Auto.",
		},
		{
			name: "V2 configured for a V4 service", jsonData: `{"odataVersion":"V2"}`, root: answer{body: v4Root},
			expected: "The service is available, but it uses OData V4 while V2/V3 is configured. Filters may fail, consider changing the OData version to Auto.",
		},
	}
	for _, table := range tables {
		t.Run(table.name, func(t *testing.T) {
			// Arrange
			server := httptest.NewServer(&fakeService{answer: func(string, *http.Request) answer { return table.root }})
			t.Cleanup(server.Close)
			ds := aDatasourceFor(t, server.URL, table.jsonData)

			// Act
			result, err := ds.CheckHealth(context.Background(), &backend.CheckHealthRequest{})

			// Assert
			require.NoError(t, err)
			require.Equal(t, backend.HealthStatusOk, result.Status)
			require.Equal(t, table.expected, result.Message)
		})
	}
}

func TestQuery_UsesConfiguredTimeZoneOfDateTime(t *testing.T) {
	for jsonData, expected := range map[string]struct {
		filter string
		time   time.Time
	}{
		`{}`:                                   {"2022-04-21T12:30:50", time.Date(2022, 4, 21, 12, 30, 50, 0, time.UTC)},
		`{"dateTimeTimezone":""}`:              {"2022-04-21T12:30:50", time.Date(2022, 4, 21, 12, 30, 50, 0, time.UTC)},
		`{"dateTimeTimezone":"utc"}`:           {"2022-04-21T12:30:50", time.Date(2022, 4, 21, 12, 30, 50, 0, time.UTC)},
		`{"dateTimeTimezone":"Europe/Zurich"}`: {"2022-04-21T14:30:50", time.Date(2022, 4, 21, 10, 30, 50, 0, time.UTC)},
	} {
		t.Run(jsonData, func(t *testing.T) {
			// Arrange
			service := &fakeService{answer: func(filter string, _ *http.Request) answer {
				if strings.Contains(filter, "ge 2022") {
					return answer{status: http.StatusBadRequest, body: verboseError}
				}
				return answer{body: verboseResult}
			}}
			server := httptest.NewServer(service)
			t.Cleanup(server.Close)
			ds := aDatasourceFor(t, server.URL, jsonData)
			request := aQueryDataRequest(withDataQuery("A", withQueryModel(func(model *queryModel) {
				model.TimeProperty = &property{Name: "time", Type: odata.EdmDateTime}
			}, withProperties(int32Prop))))

			// Act
			result, err := ds.QueryData(context.Background(), &request)

			// Assert
			require.NoError(t, err)
			require.NoError(t, result.Responses["A"].Error)
			require.Equal(t, "/Temperatures | time ge datetime'"+expected.filter+"' and time le datetime'"+expected.filter+"'",
				service.requests[len(service.requests)-1])
			value := result.Responses["A"].Frames[0].RowCopy(0)[0].(*time.Time)
			require.Equal(t, expected.time, value.UTC())
		})
	}
}

func TestNewDatasourceInstance_RejectsUnknownTimeZone(t *testing.T) {
	_, err := newDatasourceInstance(context.Background(), backend.DataSourceInstanceSettings{
		URL:      "http://localhost",
		JSONData: []byte(`{"dateTimeTimezone":"Europe/Nowhere"}`),
	})
	require.EqualError(t, err, "invalid time zone of Edm.DateTime: unknown time zone Europe/Nowhere")
}

func silentLegacyService(filter string, r *http.Request) answer {
	switch {
	case r.URL.Path == "/":
		return answer{body: `{"d":{"EntitySets":["Temperatures"]}}`}
	case strings.Contains(filter, "ge 2022"):
		return answer{status: http.StatusBadRequest}
	case r.URL.Query().Get(odata.Format) != "json":
		return answer{body: atomResult}
	default:
		return answer{body: verboseResult}
	}
}

func TestCompatibility_CombinesAllFallbacks(t *testing.T) {
	// Arrange
	service := &fakeService{answer: silentLegacyService}
	server := httptest.NewServer(service)
	t.Cleanup(server.Close)
	ds := aDatasourceFor(t, server.URL, `{}`)
	request := aQueryDataRequest(withDataQuery("A", withQueryModel(timeRangeQuery()...)), withDataQuery("B", withQueryModel(timeRangeQuery()...)))

	// Act
	result, err := ds.QueryData(context.Background(), &request)

	// Assert
	require.NoError(t, err)
	requireSingleValue(t, result.Responses["A"])
	requireSingleValue(t, result.Responses["B"])
	require.Equal(t, []string{
		"/Temperatures | " + plainTimeRange,
		"/",
		"/Temperatures | " + legacyTimeRange,
		"/Temperatures | " + legacyTimeRange + " | json",
		"/Temperatures | " + legacyTimeRange + " | json",
	}, service.requests)
}

func TestCompatibility_ParallelQueriesShareTheDetection(t *testing.T) {
	// Arrange
	const parallelQueries = 50
	service := &fakeService{answer: silentLegacyService}
	server := httptest.NewServer(service)
	t.Cleanup(server.Close)
	ds := aDatasourceFor(t, server.URL, `{}`)
	errs := make(chan error, parallelQueries)

	// Act
	for range parallelQueries {
		go func() {
			request := aQueryDataRequest(withDataQuery("A", withQueryModel(timeRangeQuery()...)))
			result, err := ds.QueryData(context.Background(), &request)
			if err == nil {
				err = result.Responses["A"].Error
			}
			errs <- err
		}()
	}

	// Assert
	for range parallelQueries {
		require.NoError(t, <-errs)
	}
	serviceRootRequests := 0
	for _, request := range service.requests {
		if request == "/" {
			serviceRootRequests++
		}
	}
	require.Equal(t, 1, serviceRootRequests)
}

func withMiddleware(roundTrip func(r *http.Request, next http.RoundTripper) (*http.Response, error)) context.Context {
	return httpclient.WithContextualMiddleware(context.Background(),
		httpclient.MiddlewareFunc(func(_ httpclient.Options, next http.RoundTripper) http.RoundTripper {
			return httpclient.RoundTripperFunc(func(r *http.Request) (*http.Response, error) {
				return roundTrip(r, next)
			})
		}))
}

func TestCompatibility_UnavailableServiceRootIsRequestedAgain(t *testing.T) {
	// Arrange
	server := httptest.NewServer(&fakeService{answer: silentLegacyService})
	t.Cleanup(server.Close)
	ds := aDatasourceFor(t, server.URL, `{}`)
	request := aQueryDataRequest(withDataQuery("A", withQueryModel(timeRangeQuery()...)))
	unavailableServiceRoot := withMiddleware(func(r *http.Request, next http.RoundTripper) (*http.Response, error) {
		if r.URL.Path == "" || r.URL.Path == "/" {
			return nil, errors.New("connection refused")
		}
		return next.RoundTrip(r)
	})

	// Act
	first, err := ds.QueryData(unavailableServiceRoot, &request)
	require.NoError(t, err)
	second, err := ds.QueryData(context.Background(), &request)
	require.NoError(t, err)

	// Assert
	require.EqualError(t, first.Responses["A"].Error, "get failed with status code 400")
	requireSingleValue(t, second.Responses["A"])
}

func TestCompatibility_ServiceRootIsRequestedAgainAfterGatewayError(t *testing.T) {
	for name, gatewayError := range map[string]answer{
		"unauthorized":        {status: http.StatusUnauthorized, body: `{"error":{"message":"Unauthorized"}}`},
		"service unavailable": {status: http.StatusServiceUnavailable},
	} {
		t.Run(name, func(t *testing.T) {
			// Arrange
			gatewayFails := true
			server := httptest.NewServer(&fakeService{answer: func(filter string, r *http.Request) answer {
				if r.URL.Path == "/" && gatewayFails {
					gatewayFails = false
					return gatewayError
				}
				return silentLegacyService(filter, r)
			}})
			t.Cleanup(server.Close)
			ds := aDatasourceFor(t, server.URL, `{}`)
			request := aQueryDataRequest(withDataQuery("A", withQueryModel(timeRangeQuery()...)))

			// Act
			first, err := ds.QueryData(context.Background(), &request)
			require.NoError(t, err)
			second, err := ds.QueryData(context.Background(), &request)
			require.NoError(t, err)

			// Assert
			require.EqualError(t, first.Responses["A"].Error, "get failed with status code 400")
			requireSingleValue(t, second.Responses["A"])
		})
	}
}

func TestCompatibility_RepeatedRequestsKeepForwardedHeaders(t *testing.T) {
	// Arrange
	const token = "Bearer forwarded"
	var tokens []string
	service := &fakeService{answer: func(filter string, r *http.Request) answer {
		tokens = append(tokens, r.Header.Get("Authorization"))
		return silentLegacyService(filter, r)
	}}
	server := httptest.NewServer(service)
	t.Cleanup(server.Close)
	ds := aDatasourceFor(t, server.URL, `{"oauthPassThru":true}`)
	request := aQueryDataRequest(withDataQuery("A", withQueryModel(timeRangeQuery()...)))
	ctx := withForwardedIdentity(context.Background(), token)

	// Act
	result, err := ds.QueryData(ctx, &request)

	// Assert
	require.NoError(t, err)
	requireSingleValue(t, result.Responses["A"])
	require.Equal(t, []string{token, token, token, token}, tokens)
}
