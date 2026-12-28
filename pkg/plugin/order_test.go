package plugin

import (
	"net/http"
	"testing"
	"time"

	"github.com/d-velop/grafana-odata-datasource/pkg/plugin/odata"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func withOrderBy(keys ...orderByKey) func(*queryModel) {
	return func(model *queryModel) {
		model.OrderBy = keys
	}
}

func withTop(top int) func(*queryModel) {
	return func(model *queryModel) {
		model.Top = top
	}
}

func orderBy(name string, direction string) orderByKey {
	return orderByKey{Property: property{Name: name, Type: odata.EdmString}, Direction: direction}
}

func TestMapOrderBy(t *testing.T) {
	tables := []struct {
		name     string
		keys     []orderByKey
		expected string
	}{
		{name: "no keys", expected: ""},
		{name: "ascending", keys: []orderByKey{orderBy("Freight", "asc")}, expected: "Freight asc"},
		{name: "descending", keys: []orderByKey{orderBy("Freight", "desc")}, expected: "Freight desc"},
		{name: "ascending without direction", keys: []orderByKey{orderBy("Freight", "")}, expected: "Freight asc"},
		{name: "ascending for an unknown direction", keys: []orderByKey{orderBy("Freight", "down")}, expected: "Freight asc"},
		{
			name:     "several keys in their order",
			keys:     []orderByKey{orderBy("ShipCountry", "asc"), orderBy("Freight", "desc")},
			expected: "ShipCountry asc,Freight desc",
		},
		{
			name:     "keys without property are left out",
			keys:     []orderByKey{orderBy("", "desc"), orderBy("Freight", "desc"), orderBy("", "asc")},
			expected: "Freight desc",
		},
		{name: "only keys without property", keys: []orderByKey{orderBy("", "desc")}, expected: ""},
	}
	for _, table := range tables {
		t.Run(table.name, func(t *testing.T) {
			// Act
			result := mapOrderBy(table.keys)

			// Assert
			assert.Equal(t, table.expected, result)
		})
	}
}

func TestBuildQueryUrl_OrderByAndTop(t *testing.T) {
	tables := []struct {
		name             string
		options          queryOptions
		urlSpaceEncoding string
		expected         string
	}{
		{
			name:             "order by and top",
			options:          queryOptions{orderBy: []orderByKey{orderBy("ShipCountry", "asc"), orderBy("Freight", "desc")}, top: 10},
			urlSpaceEncoding: "+",
			expected:         "http://localhost:5000/Orders?%24orderby=ShipCountry+asc%2CFreight+desc&%24select=Freight&%24top=10",
		},
		{
			name:             "order by with percent encoded spaces",
			options:          queryOptions{orderBy: []orderByKey{orderBy("Freight", "desc")}},
			urlSpaceEncoding: "%20",
			expected:         "http://localhost:5000/Orders?%24orderby=Freight%20desc&%24select=Freight",
		},
		{
			name:             "top of one",
			options:          queryOptions{top: 1},
			urlSpaceEncoding: "+",
			expected:         "http://localhost:5000/Orders?%24select=Freight&%24top=1",
		},
		{
			name:             "no top for zero",
			options:          queryOptions{top: 0},
			urlSpaceEncoding: "+",
			expected:         "http://localhost:5000/Orders?%24select=Freight",
		},
		{
			name:             "no top for a negative number",
			options:          queryOptions{top: -5},
			urlSpaceEncoding: "+",
			expected:         "http://localhost:5000/Orders?%24select=Freight",
		},
		{
			name:             "no order by without complete keys",
			options:          queryOptions{orderBy: []orderByKey{orderBy("", "desc")}},
			urlSpaceEncoding: "+",
			expected:         "http://localhost:5000/Orders?%24select=Freight",
		},
	}
	for _, table := range tables {
		t.Run(table.name, func(t *testing.T) {
			// Arrange
			service, err := parseServiceUrl("http://localhost:5000")
			require.NoError(t, err)

			// Act
			result := buildQueryUrl(service, "Orders", []property{{Name: "Freight", Type: odata.EdmDecimal}}, nil,
				table.options, table.urlSpaceEncoding, odata.FilterSyntax{})

			// Assert
			assert.Equal(t, table.expected, result.String())
		})
	}
}

func TestQuery_SendsOrderByAndTop(t *testing.T) {
	// Arrange
	service := &pagedService{answer: func(_ int, _ *http.Request) answer { return answer{body: v4Page(2, 1, "")} }}

	// Act
	response := queryPages(t, service, atRoot, `{"stableOrder":false}`, withOrderBy(orderBy("int32", "desc")), withTop(2))

	// Assert
	require.NoError(t, response.Error)
	require.Len(t, service.requests, 1)
	query := service.requests[0].URL.Query()
	assert.Equal(t, "int32 desc", query.Get("$orderby"))
	assert.Equal(t, "2", query.Get("$top"))
	assert.Empty(t, noticesOf(response))
}

func TestQuery_CountIgnoresOrderByAndTop(t *testing.T) {
	// Arrange
	service := &pagedService{answer: func(_ int, _ *http.Request) answer {
		return answer{body: "5", header: map[string]string{"Content-Type": "text/plain"}}
	}}

	// Act
	response := queryPages(t, service, atRoot, `{}`, withCountFormat, withOrderBy(orderBy("int32", "desc")), withTop(2))

	// Assert
	require.NoError(t, response.Error)
	require.Len(t, service.requests, 1)
	assert.Equal(t, "/odata/Temperatures/$count", service.requests[0].URL.Path)
	assert.False(t, service.requests[0].URL.Query().Has("$orderby"))
	assert.False(t, service.requests[0].URL.Query().Has("$top"))
}

func TestQuery_KeepsSortingByTimeWithOrderBy(t *testing.T) {
	// Arrange
	body := `{"value":[` +
		`{"time":"2022-04-21T12:30:52Z","int32":3},` +
		`{"time":"2022-04-21T12:30:51Z","int32":2},` +
		`{"time":"2022-04-21T12:30:50Z","int32":1}]}`
	service := &pagedService{answer: func(_ int, _ *http.Request) answer { return answer{body: body} }}

	// Act
	response := queryPages(t, service, atRoot, `{}`, withTimeProperty("time"),
		withOrderBy(orderBy("time", "desc")), withTop(3))

	// Assert
	require.NoError(t, response.Error)
	require.Len(t, response.Frames, 1)
	times := response.Frames[0].Fields[0]
	require.Equal(t, 3, times.Len())
	for i, expected := range []string{"2022-04-21T12:30:50Z", "2022-04-21T12:30:51Z", "2022-04-21T12:30:52Z"} {
		assert.Equal(t, expected, times.At(i).(*time.Time).UTC().Format(time.RFC3339))
	}
	values := response.Frames[0].Fields[1]
	for i, expected := range []int32{1, 2, 3} {
		assert.Equal(t, expected, *values.At(i).(*int32))
	}
}

func TestPaging_StopsAtTop(t *testing.T) {
	const ignoredTop = "The service ignored Top. The panel shows the first 1 rows in the order of the service."
	const rowLimitReached = "Only the first 4 rows were loaded. " +
		"Narrow the time range or the filters, or raise the row limit of the query."
	tables := []struct {
		name             string
		top              int
		queryRowLimit    int
		expectedValues   []int32
		expectedRequests int
		expectedNotices  []string
	}{
		{
			name:             "top reached within a page",
			top:              3,
			expectedValues:   []int32{1, 2, 3},
			expectedRequests: 2,
		},
		{
			name:             "top reached at the end of a page",
			top:              2,
			expectedValues:   []int32{1, 2},
			expectedRequests: 1,
		},
		{
			name:             "top above all entities",
			top:              10,
			expectedValues:   []int32{1, 2, 3, 4, 5},
			expectedRequests: 3,
		},
		{
			name:             "top equal to the row limit",
			top:              4,
			queryRowLimit:    4,
			expectedValues:   []int32{1, 2, 3, 4},
			expectedRequests: 2,
		},
		{
			name:             "top above the row limit",
			top:              5,
			queryRowLimit:    3,
			expectedValues:   []int32{1, 2, 3, 4},
			expectedRequests: 2,
			expectedNotices:  []string{rowLimitReached},
		},
		{
			name:             "first page larger than top",
			top:              1,
			expectedValues:   []int32{1},
			expectedRequests: 1,
			expectedNotices:  []string{ignoredTop},
		},
		{
			name:             "negative top",
			top:              -1,
			expectedValues:   []int32{1, 2, 3, 4, 5},
			expectedRequests: 3,
		},
	}
	for _, table := range tables {
		t.Run(table.name, func(t *testing.T) {
			// Arrange
			service := &pagedService{answer: threeV4Pages}

			// Act
			response := queryPages(t, service, atRoot, `{}`, withTop(table.top), withRowLimit(table.queryRowLimit))

			// Assert
			require.NoError(t, response.Error)
			assert.Equal(t, table.expectedValues, int32Values(t, response))
			assert.Equal(t, table.expectedNotices, noticesOf(response))
			assert.Len(t, service.requests, table.expectedRequests)
		})
	}
}

func TestPaging_StopsAtTopBeforeSplittingIntoSeries(t *testing.T) {
	// Arrange
	body := func(first string, second string, next string) string {
		return `{"value":[{"time":"2022-04-21T12:30:50Z","room":"` + first + `","int32":1},` +
			`{"time":"2022-04-21T12:30:51Z","room":"` + second + `","int32":2}]` + next + `}`
	}
	service := &pagedService{answer: func(page int, _ *http.Request) answer {
		if page == 0 {
			return answer{body: body("Kitchen", "Kitchen", `,"@odata.nextLink":"Temperatures?page=1"`)}
		}
		return answer{body: body("Bathroom", "Bathroom", "")}
	}}

	// Act
	response := queryPages(t, service, atRoot, `{}`, withTimeProperty("time"),
		withSeriesBy(withPropertyOfType("room", odata.EdmString)), withTop(2))

	// Assert
	require.NoError(t, response.Error)
	require.Len(t, response.Frames, 1)
	assert.Equal(t, "Kitchen", response.Frames[0].Fields[1].Labels["room"])
	assert.Len(t, service.requests, 1)
}
