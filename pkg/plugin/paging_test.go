package plugin

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/d-velop/grafana-odata-datasource/pkg/plugin/odata"
	"github.com/grafana/grafana-plugin-sdk-go/backend"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type pagedService struct {
	mutex    sync.Mutex
	requests []*http.Request
	answer   func(page int, r *http.Request) answer
}

func (service *pagedService) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	service.mutex.Lock()
	defer service.mutex.Unlock()
	service.requests = append(service.requests, r)
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	result := service.answer(page, r)
	for name, value := range result.header {
		w.Header().Set(name, value)
	}
	if result.status != 0 {
		w.WriteHeader(result.status)
	}
	_, _ = w.Write([]byte(result.body))
}

func (service *pagedService) requestUris() []string {
	service.mutex.Lock()
	defer service.mutex.Unlock()
	uris := make([]string, len(service.requests))
	for i, r := range service.requests {
		uris[i] = r.URL.RequestURI()
	}
	return uris
}

func v4Page(rows int, firstValue int, nextLink string) string {
	values := make([]string, rows)
	for i := range values {
		values[i] = fmt.Sprintf(`{"int32":%d}`, firstValue+i)
	}
	body := `{"@odata.context":"$metadata#Temperatures","value":[` + strings.Join(values, ",") + `]`
	if nextLink != "" {
		body += `,"@odata.nextLink":"` + nextLink + `"`
	}
	return body + "}"
}

func threeV4Pages(page int, _ *http.Request) answer {
	switch page {
	case 0:
		return answer{body: v4Page(2, 1, "Temperatures?page=1")}
	case 1:
		return answer{body: v4Page(2, 3, "Temperatures?page=2")}
	default:
		return answer{body: v4Page(1, 5, "")}
	}
}

func queryPages(t *testing.T, service *pagedService, serviceUrl func(host string) string, jsonData string,
	builders ...func(*queryModel)) backend.DataResponse {
	t.Helper()
	server := httptest.NewServer(service)
	t.Cleanup(server.Close)
	ds := aDatasourceFor(t, serviceUrl(strings.TrimPrefix(server.URL, "http://")), jsonData)
	request := aQueryDataRequest(withDataQuery("A", withQueryModel(append(builders, withProperties(int32Prop))...)))
	result, err := ds.QueryData(context.Background(), &request)
	require.NoError(t, err)
	return result.Responses["A"]
}

func atRoot(host string) string {
	return "http://" + host + "/odata"
}

func int32Values(t *testing.T, response backend.DataResponse) []int32 {
	t.Helper()
	require.Len(t, response.Frames, 1)
	field := response.Frames[0].Fields[0]
	values := make([]int32, field.Len())
	for i := range values {
		values[i] = *field.At(i).(*int32)
	}
	return values
}

func noticesOf(response backend.DataResponse) []string {
	var notices []string
	for _, frame := range response.Frames {
		for _, notice := range frame.Meta.Notices {
			notices = append(notices, notice.Text)
		}
	}
	return notices
}

func TestPaging_FollowsTheNextLinkOfEachVersion(t *testing.T) {
	tables := []struct {
		name     string
		answer   func(page int, r *http.Request) answer
		expected []string
	}{
		{
			name:   "V4 with a link relative to the context URL",
			answer: threeV4Pages,
			expected: []string{"/odata/Temperatures?%24select=int32", "/odata/Temperatures?page=1",
				"/odata/Temperatures?page=2"},
		},
		{
			name: "V4.01 without the odata prefix",
			answer: func(page int, _ *http.Request) answer {
				if page == 0 {
					return answer{body: `{"@context":"$metadata#Temperatures","value":[{"int32":1},{"int32":2}],` +
						`"@nextLink":"Temperatures?page=1"}`}
				}
				return answer{body: `{"@context":"$metadata#Temperatures","value":[{"int32":3},{"int32":4},{"int32":5}]}`}
			},
			expected: []string{"/odata/Temperatures?%24select=int32", "/odata/Temperatures?page=1"},
		},
		{
			name: "V3 with a link relative to an absolute context URL",
			answer: func(page int, r *http.Request) answer {
				if page == 0 {
					return answer{body: `{"odata.metadata":"http://` + r.Host + `/odata/$metadata#Temperatures",` +
						`"value":[{"int32":1},{"int32":2},{"int32":3}],"odata.nextLink":"../odata/Temperatures?page=1"}`}
				}
				return answer{body: `{"odata.metadata":"$metadata#Temperatures","value":[{"int32":4},{"int32":5}]}`}
			},
			expected: []string{"/odata/Temperatures?%24select=int32", "/odata/Temperatures?page=1"},
		},
		{
			name: "V2 with an absolute link",
			answer: func(page int, r *http.Request) answer {
				if page == 0 {
					return answer{body: `{"d":{"results":[{"int32":1},{"int32":2},{"int32":3},{"int32":4}],` +
						`"__next":"http://` + r.Host + `/odata/Temperatures?page=1"}}`}
				}
				return answer{body: `{"d":{"results":[{"int32":5}]}}`}
			},
			expected: []string{"/odata/Temperatures?%24select=int32", "/odata/Temperatures?page=1"},
		},
		{
			name: "links relative to the page before",
			answer: func(page int, _ *http.Request) answer {
				switch page {
				case 0:
					return answer{body: `{"value":[{"int32":1},{"int32":2}],"@odata.nextLink":"pages/Temperatures?page=1"}`}
				case 1:
					return answer{body: `{"value":[{"int32":3}],"@odata.nextLink":"Temperatures?page=2"}`}
				default:
					return answer{body: `{"value":[{"int32":4},{"int32":5}]}`}
				}
			},
			expected: []string{"/odata/Temperatures?%24select=int32", "/odata/pages/Temperatures?page=1",
				"/odata/pages/Temperatures?page=2"},
		},
		{
			name: "invalid context URL",
			answer: func(page int, _ *http.Request) answer {
				if page == 0 {
					return answer{body: `{"@odata.context":"%zz","value":[{"int32":1},{"int32":2}],` +
						`"@odata.nextLink":"Temperatures?page=1"}`}
				}
				return answer{body: v4Page(3, 3, "")}
			},
			expected: []string{"/odata/Temperatures?%24select=int32", "/odata/Temperatures?page=1"},
		},
	}
	for _, table := range tables {
		t.Run(table.name, func(t *testing.T) {
			// Arrange
			service := &pagedService{answer: table.answer}

			// Act
			response := queryPages(t, service, atRoot, `{}`)

			// Assert
			require.NoError(t, response.Error)
			assert.Equal(t, []int32{1, 2, 3, 4, 5}, int32Values(t, response))
			assert.Empty(t, noticesOf(response))
			assert.Equal(t, table.expected, service.requestUris())
			assert.Equal(t, "http://"+service.requests[0].Host+table.expected[0],
				response.Frames[0].Meta.ExecutedQueryString)
		})
	}
}

func withRowLimit(rowLimit int) func(*queryModel) {
	return func(model *queryModel) {
		model.RowLimit = rowLimit
	}
}

func TestPaging_StopsAtTheRowLimit(t *testing.T) {
	const raiseForQuery = "Narrow the time range or the filters, or raise the row limit of the query."
	const raiseForQueryOrDatasource = "Narrow the time range or the filters, " +
		"or raise the row limit of the query or the data source."
	tables := []struct {
		name             string
		jsonData         string
		queryRowLimit    int
		expectedValues   []int32
		expectedRequests int
		expectedNotices  []string
	}{
		{
			name:             "limit of the data source reached by the first page",
			jsonData:         `{"rowLimit":2}`,
			expectedValues:   []int32{1, 2},
			expectedRequests: 1,
			expectedNotices:  []string{"Only the first 2 rows were loaded. " + raiseForQueryOrDatasource},
		},
		{
			name:             "limit of the data source exceeded by the second page",
			jsonData:         `{"rowLimit":3}`,
			expectedValues:   []int32{1, 2, 3, 4},
			expectedRequests: 2,
			expectedNotices:  []string{"Only the first 4 rows were loaded. " + raiseForQueryOrDatasource},
		},
		{
			name:             "limit of the data source reached by the last page",
			jsonData:         `{"rowLimit":5}`,
			expectedValues:   []int32{1, 2, 3, 4, 5},
			expectedRequests: 3,
		},
		{
			name:             "default limit",
			jsonData:         `{"rowLimit":0}`,
			expectedValues:   []int32{1, 2, 3, 4, 5},
			expectedRequests: 3,
		},
		{
			name:             "limit of the query below the limit of the data source",
			jsonData:         `{"rowLimit":5}`,
			queryRowLimit:    3,
			expectedValues:   []int32{1, 2, 3, 4},
			expectedRequests: 2,
			expectedNotices:  []string{"Only the first 4 rows were loaded. " + raiseForQuery},
		},
		{
			name:             "limit of the query above the limit of the data source",
			jsonData:         `{"rowLimit":2}`,
			queryRowLimit:    5,
			expectedValues:   []int32{1, 2, 3, 4, 5},
			expectedRequests: 3,
		},
		{
			name:             "limit of the query reached by the first page",
			jsonData:         `{}`,
			queryRowLimit:    2,
			expectedValues:   []int32{1, 2},
			expectedRequests: 1,
			expectedNotices:  []string{"Only the first 2 rows were loaded. " + raiseForQuery},
		},
		{
			name:             "limit of the query of one row",
			jsonData:         `{}`,
			queryRowLimit:    1,
			expectedValues:   []int32{1, 2},
			expectedRequests: 1,
			expectedNotices:  []string{"Only the first 2 rows were loaded. " + raiseForQuery},
		},
		{
			name:             "negative limit of the query",
			jsonData:         `{"rowLimit":2}`,
			queryRowLimit:    -1,
			expectedValues:   []int32{1, 2},
			expectedRequests: 1,
			expectedNotices:  []string{"Only the first 2 rows were loaded. " + raiseForQueryOrDatasource},
		},
	}
	for _, table := range tables {
		t.Run(table.name, func(t *testing.T) {
			// Arrange
			service := &pagedService{answer: threeV4Pages}

			// Act
			response := queryPages(t, service, atRoot, table.jsonData, withRowLimit(table.queryRowLimit))

			// Assert
			require.NoError(t, response.Error)
			assert.Equal(t, table.expectedValues, int32Values(t, response))
			assert.Equal(t, table.expectedNotices, noticesOf(response))
			assert.Len(t, service.requests, table.expectedRequests)
		})
	}
}

func TestPaging_DoesNotFollowLinksItCannotUse(t *testing.T) {
	otherHost := &pagedService{answer: threeV4Pages}
	otherServer := httptest.NewServer(otherHost)
	t.Cleanup(otherServer.Close)
	tables := []struct {
		name     string
		nextLink func(r *http.Request) string
		expected string
	}{
		{
			name:     "other host",
			nextLink: func(*http.Request) string { return otherServer.URL + "/odata/Temperatures?page=1" },
			expected: "Only the first 2 rows were loaded, because the service links the next page to another host.",
		},
		{
			name:     "other scheme",
			nextLink: func(r *http.Request) string { return "https://" + r.Host + "/odata/Temperatures?page=1" },
			expected: "Only the first 2 rows were loaded, because the service links the next page to another host.",
		},
		{
			name:     "invalid link",
			nextLink: func(*http.Request) string { return "Temperatures%zz?page=1" },
			expected: "Only the first 2 rows were loaded, because the link of the service to the next page is invalid.",
		},
	}
	for _, table := range tables {
		t.Run(table.name, func(t *testing.T) {
			// Arrange
			service := &pagedService{answer: func(_ int, r *http.Request) answer {
				return answer{body: v4Page(2, 1, table.nextLink(r))}
			}}

			// Act
			response := queryPages(t, service, atRoot, `{}`)

			// Assert
			require.NoError(t, response.Error)
			assert.Equal(t, []int32{1, 2}, int32Values(t, response))
			assert.Equal(t, []string{table.expected}, noticesOf(response))
			assert.Len(t, service.requests, 1)
			assert.Empty(t, otherHost.requests)
		})
	}
}

func TestPaging_StopsAtAnEmptyPage(t *testing.T) {
	// Arrange
	service := &pagedService{answer: func(page int, _ *http.Request) answer {
		if page == 0 {
			return answer{body: v4Page(1, 1, "Temperatures?page=1")}
		}
		return answer{body: v4Page(0, 0, "Temperatures?page=1")}
	}}

	// Act
	response := queryPages(t, service, atRoot, `{}`)

	// Assert
	require.NoError(t, response.Error)
	assert.Equal(t, []int32{1}, int32Values(t, response))
	assert.Len(t, service.requests, 2)
}

func TestPaging_KeepsTheParametersOfTheServiceUrl(t *testing.T) {
	// Arrange
	service := &pagedService{answer: func(page int, r *http.Request) answer {
		if page == 0 {
			return answer{body: `{"d":{"results":[{"int32":1}],` +
				`"__next":"http://` + r.Host + `/odata/Temperatures?page=1&sap-client=200"}}`}
		}
		return answer{body: `{"d":{"results":[{"int32":2}]}}`}
	}}
	withParameters := func(host string) string {
		return "http://grafana:secret@" + host + "/odata?sap-client=100&apikey=a%26b&apikey=c"
	}

	// Act
	response := queryPages(t, service, withParameters, `{}`)

	// Assert
	require.NoError(t, response.Error)
	assert.Equal(t, []int32{1, 2}, int32Values(t, response))
	require.Len(t, service.requests, 2)
	next := service.requests[1]
	assert.Equal(t, "/odata/Temperatures?page=1&sap-client=200&apikey=a%26b&apikey=c", next.URL.RequestURI())
	user, password, ok := next.BasicAuth()
	assert.True(t, ok)
	assert.Equal(t, "grafana", user)
	assert.Equal(t, "secret", password)
}

func TestPaging_RequestsJsonForEachPage(t *testing.T) {
	// Arrange
	service := &pagedService{answer: func(page int, r *http.Request) answer {
		if r.URL.Query().Get(odata.Format) != "json" {
			return answer{body: atomResult}
		}
		if page == 0 {
			return answer{body: v4Page(1, 1, "Temperatures?page=1")}
		}
		return answer{body: v4Page(1, 2, "")}
	}}

	// Act
	response := queryPages(t, service, atRoot, `{}`)

	// Assert
	require.NoError(t, response.Error)
	assert.Equal(t, []int32{1, 2}, int32Values(t, response))
	assert.Equal(t, []string{"/odata/Temperatures?%24select=int32", "/odata/Temperatures?%24select=int32&%24format=json",
		"/odata/Temperatures?page=1&%24format=json"}, service.requestUris())
}

func TestPaging_ReportsAFailingPage(t *testing.T) {
	tables := []struct {
		name          string
		answer        answer
		expectedError string
	}{
		{
			name:          "error of the service",
			answer:        answer{status: http.StatusInternalServerError, body: v4Error},
			expectedError: "get failed with status code 500: Syntax error",
		},
		{
			name:          "response without JSON",
			answer:        answer{body: atomResult},
			expectedError: "the service returned XML or HTML, but only JSON is supported",
		},
		{
			name:          "invalid JSON",
			answer:        answer{body: `{"value":[`},
			expectedError: "unexpected end of JSON input",
		},
	}
	for _, table := range tables {
		t.Run(table.name, func(t *testing.T) {
			// Arrange
			service := &pagedService{answer: func(page int, r *http.Request) answer {
				if page == 0 {
					return answer{body: v4Page(1, 1, "Temperatures?page=1&%24format=json")}
				}
				return table.answer
			}}

			// Act
			response := queryPages(t, service, atRoot, `{"odataVersion":"V4"}`)

			// Assert
			require.ErrorContains(t, response.Error, table.expectedError)
			require.Len(t, response.Frames, 1)
			assert.Empty(t, response.Frames[0].Fields)
			assert.Equal(t, "http://"+service.requests[1].Host+"/odata/Temperatures?page=1&%24format=json",
				response.Frames[0].Meta.ExecutedQueryString)
		})
	}
}

func TestPaging_ReportsABrokenConnection(t *testing.T) {
	// Arrange
	service := &pagedService{answer: func(page int, r *http.Request) answer {
		return answer{body: v4Page(1, 1, "Temperatures?page=1")}
	}}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Has("page") {
			breaksOff(`{"value":[`)(w, r)
			return
		}
		service.ServeHTTP(w, r)
	}))
	t.Cleanup(server.Close)
	ds := aDatasourceFor(t, server.URL+"/odata", `{}`)
	request := aQueryDataRequest(withDataQuery("A", withQueryModel(withProperties(int32Prop))))

	// Act
	result, err := ds.QueryData(context.Background(), &request)

	// Assert
	require.NoError(t, err)
	response := result.Responses["A"]
	require.ErrorContains(t, response.Error, "unexpected EOF")
	assert.Empty(t, response.Frames)
}

func TestGetNextPage_InvalidServiceUrl(t *testing.T) {
	// Arrange
	client := &ODataClientImpl{httpClient: &http.Client{}, baseUrl: "http://localhost/odata?sap-client=%zz"}
	previous := &queryResponse{requestUrl: &url.URL{Scheme: "http", Host: "localhost", Path: "/odata/Temperatures"}}

	// Act
	_, err := client.GetNextPage(context.TODO(), previous, odata.Page{NextLink: "Temperatures?page=1"})

	// Assert
	assert.ErrorContains(t, err, "error parsing query")
}

func TestSameOrigin(t *testing.T) {
	tables := []struct {
		link     string
		expected bool
	}{
		{link: "http://host/odata", expected: true},
		{link: "http://HOST:80/other", expected: true},
		{link: "http://host:8080/odata", expected: false},
		{link: "https://host/odata", expected: false},
		{link: "http://other/odata", expected: false},
	}
	for _, table := range tables {
		t.Run(table.link, func(t *testing.T) {
			// Arrange
			service, _ := url.Parse("http://host/odata")
			link, _ := url.Parse(table.link)

			// Act
			result := sameOrigin(link, service)

			// Assert
			assert.Equal(t, table.expected, result)
		})
	}
}

func TestSameOrigin_DefaultPortOfHttps(t *testing.T) {
	// Arrange
	service, _ := url.Parse("https://host/odata")
	link, _ := url.Parse("https://host:443/odata/Temperatures")

	// Act
	result := sameOrigin(link, service)

	// Assert
	assert.True(t, result)
}

func TestRowLimit(t *testing.T) {
	for limit, expected := range map[int]int{-1: defaultRowLimit, 0: defaultRowLimit, 1: 1, 50000: 50000} {
		t.Run(strconv.Itoa(limit), func(t *testing.T) {
			// Arrange
			client := &ODataClientImpl{rowLimit: limit}

			// Act
			result := client.RowLimit()

			// Assert
			assert.Equal(t, expected, result)
		})
	}
}
