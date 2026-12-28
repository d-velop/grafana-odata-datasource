package plugin

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/d-velop/grafana-odata-datasource/pkg/plugin/odata"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func metadataWithKeys(keys ...string) string {
	var refs strings.Builder
	for _, key := range keys {
		refs.WriteString(`<PropertyRef Name="` + key + `"/>`)
	}
	return `<?xml version="1.0" encoding="utf-8"?>` +
		`<edmx:Edmx Version="4.0" xmlns:edmx="http://docs.oasis-open.org/odata/ns/edmx"><edmx:DataServices>` +
		`<Schema Namespace="Test" xmlns="http://docs.oasis-open.org/odata/ns/edm">` +
		`<EntityType Name="Temperature"><Key>` + refs.String() + `</Key><Property Name="int32" Type="Edm.Int32"/></EntityType>` +
		`</Schema>` +
		`<Schema Namespace="Container" xmlns="http://docs.oasis-open.org/odata/ns/edm">` +
		`<EntityContainer Name="Default"><EntitySet Name="Temperatures" EntityType="Test.Temperature"/>` +
		`<EntitySet Name="Rooms" EntityType="Test.Room"/></EntityContainer>` +
		`</Schema></edmx:DataServices></edmx:Edmx>`
}

type metadataAnswer func(r *http.Request) answer

func newServer(t *testing.T, service http.Handler) string {
	t.Helper()
	server := httptest.NewServer(service)
	t.Cleanup(server.Close)
	return strings.TrimPrefix(server.URL, "http://")
}

func bodyOf(content string) io.ReadCloser {
	return io.NopCloser(strings.NewReader(content))
}

func serviceWithMetadata(metadata metadataAnswer) *pagedService {
	return &pagedService{answer: func(_ int, r *http.Request) answer {
		if strings.HasSuffix(r.URL.Path, "/$metadata") {
			return metadata(r)
		}
		return answer{body: v4Page(1, 1, "")}
	}}
}

func metadataOf(body string) metadataAnswer {
	return func(*http.Request) answer {
		return answer{body: body, header: map[string]string{"Content-Type": "application/xml"}}
	}
}

func (service *pagedService) entityRequests() []*http.Request {
	service.mutex.Lock()
	defer service.mutex.Unlock()
	var requests []*http.Request
	for _, r := range service.requests {
		if !strings.HasSuffix(r.URL.Path, "/$metadata") {
			requests = append(requests, r)
		}
	}
	return requests
}

func (service *pagedService) metadataRequests() int {
	return len(service.requests) - len(service.entityRequests())
}

func withEntitySetNamed(name string) func(*queryModel) {
	return func(model *queryModel) {
		model.EntitySet.Name = name
	}
}

func TestQuery_AddsTheKeyPropertiesForAStableOrder(t *testing.T) {
	tables := []struct {
		name                     string
		jsonData                 string
		metadata                 metadataAnswer
		builders                 []func(*queryModel)
		expectedOrderBy          string
		expectedMetadataRequests int
	}{
		{
			name:                     "key appended to the order",
			jsonData:                 `{}`,
			metadata:                 metadataOf(metadataWithKeys("ID")),
			builders:                 []func(*queryModel){withOrderBy(orderBy("int32", "desc"))},
			expectedOrderBy:          "int32 desc,ID asc",
			expectedMetadataRequests: 1,
		},
		{
			name:                     "stable order switched on",
			jsonData:                 `{"stableOrder":true}`,
			metadata:                 metadataOf(metadataWithKeys("ID")),
			builders:                 []func(*queryModel){withOrderBy(orderBy("int32", "desc"))},
			expectedOrderBy:          "int32 desc,ID asc",
			expectedMetadataRequests: 1,
		},
		{
			name:            "stable order switched off",
			jsonData:        `{"stableOrder":false}`,
			metadata:        metadataOf(metadataWithKeys("ID")),
			builders:        []func(*queryModel){withOrderBy(orderBy("int32", "desc"))},
			expectedOrderBy: "int32 desc",
		},
		{
			name:                     "key already in the order",
			jsonData:                 `{}`,
			metadata:                 metadataOf(metadataWithKeys("ID")),
			builders:                 []func(*queryModel){withOrderBy(orderBy("ID", "desc"), orderBy("int32", "asc"))},
			expectedOrderBy:          "ID desc,int32 asc",
			expectedMetadataRequests: 1,
		},
		{
			name:                     "composite key",
			jsonData:                 `{}`,
			metadata:                 metadataOf(metadataWithKeys("room", "time")),
			builders:                 []func(*queryModel){withOrderBy(orderBy("int32", "asc"))},
			expectedOrderBy:          "int32 asc,room asc,time asc",
			expectedMetadataRequests: 1,
		},
		{
			name:                     "composite key partly in the order",
			jsonData:                 `{}`,
			metadata:                 metadataOf(metadataWithKeys("room", "time")),
			builders:                 []func(*queryModel){withOrderBy(orderBy("time", "desc"))},
			expectedOrderBy:          "time desc,room asc",
			expectedMetadataRequests: 1,
		},
		{
			name:     "no order",
			jsonData: `{}`,
			metadata: metadataOf(metadataWithKeys("ID")),
		},
		{
			name:     "order without property",
			jsonData: `{}`,
			metadata: metadataOf(metadataWithKeys("ID")),
			builders: []func(*queryModel){withOrderBy(orderBy("", "desc"))},
		},
		{
			name:                     "entity type without key",
			jsonData:                 `{}`,
			metadata:                 metadataOf(metadataWithKeys()),
			builders:                 []func(*queryModel){withOrderBy(orderBy("int32", "desc"))},
			expectedOrderBy:          "int32 desc",
			expectedMetadataRequests: 1,
		},
		{
			name:     "entity type missing in the metadata",
			jsonData: `{}`,
			metadata: metadataOf(metadataWithKeys("ID")),
			builders: []func(*queryModel){withEntitySetNamed("Rooms"),
				withOrderBy(orderBy("int32", "desc"))},
			expectedOrderBy:          "int32 desc",
			expectedMetadataRequests: 1,
		},
		{
			name:     "entity set missing in the metadata",
			jsonData: `{}`,
			metadata: metadataOf(metadataWithKeys("ID")),
			builders: []func(*queryModel){withEntitySetNamed("Devices"),
				withOrderBy(orderBy("int32", "desc"))},
			expectedOrderBy:          "int32 desc",
			expectedMetadataRequests: 1,
		},
		{
			name:     "metadata not available",
			jsonData: `{}`,
			metadata: func(*http.Request) answer {
				return answer{status: http.StatusInternalServerError}
			},
			builders:                 []func(*queryModel){withOrderBy(orderBy("int32", "desc"))},
			expectedOrderBy:          "int32 desc",
			expectedMetadataRequests: 1,
		},
		{
			name:                     "metadata not XML",
			jsonData:                 `{}`,
			metadata:                 metadataOf(`{"value":[]}`),
			builders:                 []func(*queryModel){withOrderBy(orderBy("int32", "desc"))},
			expectedOrderBy:          "int32 desc",
			expectedMetadataRequests: 1,
		},
	}
	for _, table := range tables {
		t.Run(table.name, func(t *testing.T) {
			// Arrange
			service := serviceWithMetadata(table.metadata)

			// Act
			response := queryPages(t, service, atRoot, table.jsonData, table.builders...)

			// Assert
			require.NoError(t, response.Error)
			requests := service.entityRequests()
			require.Len(t, requests, 1)
			assert.Equal(t, table.expectedOrderBy, requests[0].URL.Query().Get("$orderby"))
			assert.Equal(t, table.expectedMetadataRequests, service.metadataRequests())
		})
	}
}

func TestQuery_LoadsTheKeyPropertiesOnce(t *testing.T) {
	// Arrange
	service := serviceWithMetadata(metadataOf(metadataWithKeys("ID")))
	server := newServer(t, service)
	ds := aDatasourceFor(t, atRoot(server), `{}`)
	request := aQueryDataRequest(withDataQuery("A", withQueryModel(withProperties(int32Prop),
		withOrderBy(orderBy("int32", "desc")))))

	// Act
	for range 2 {
		_, err := ds.QueryData(context.Background(), &request)
		require.NoError(t, err)
	}

	// Assert
	assert.Equal(t, 1, service.metadataRequests())
	for _, r := range service.entityRequests() {
		assert.Equal(t, "int32 desc,ID asc", r.URL.Query().Get("$orderby"))
	}
}

func TestQuery_LoadsTheKeyPropertiesAgainAfterAFailure(t *testing.T) {
	// Arrange
	failed := false
	service := serviceWithMetadata(func(*http.Request) answer {
		if !failed {
			failed = true
			return answer{status: http.StatusServiceUnavailable}
		}
		return answer{body: metadataWithKeys("ID")}
	})
	server := newServer(t, service)
	ds := aDatasourceFor(t, atRoot(server), `{}`)
	request := aQueryDataRequest(withDataQuery("A", withQueryModel(withProperties(int32Prop),
		withOrderBy(orderBy("int32", "desc")))))

	// Act
	for range 2 {
		_, err := ds.QueryData(context.Background(), &request)
		require.NoError(t, err)
	}

	// Assert
	assert.Equal(t, 2, service.metadataRequests())
	requests := service.entityRequests()
	require.Len(t, requests, 2)
	assert.Equal(t, "int32 desc", requests[0].URL.Query().Get("$orderby"))
	assert.Equal(t, "int32 desc,ID asc", requests[1].URL.Query().Get("$orderby"))
}

func TestKeyPropertiesByEntitySet(t *testing.T) {
	// Arrange
	edmx := anOdataEdmx("4.0", withDataService(
		withSchema("Model",
			withEntityType("Order", withKey("OrderID")),
			withEntityType("Line", withKey("OrderID", withPropertyRef("LineNo"))),
			withEntityType("Log")),
		withSchema("Service",
			withEntityContainer("Default",
				withEntitySet("Orders", "Model.Order"),
				withEntitySet("Lines", "Model.Line"),
				withEntitySet("Logs", "Model.Log"),
				withEntitySet("Unknown", "Model.Unknown")))))

	// Act
	keys := keyPropertiesByEntitySet(edmx)

	// Assert
	assert.Equal(t, map[string][]string{
		"Orders":  {"OrderID"},
		"Lines":   {"OrderID", "LineNo"},
		"Logs":    nil,
		"Unknown": nil,
	}, keys)
}

func TestReadEdmx_KeepsTheEntityTypesOfAllSchemas(t *testing.T) {
	// Arrange
	response := &http.Response{StatusCode: http.StatusOK, Body: bodyOf(metadataWithKeys("ID"))}

	// Act
	edmx, err := readEdmx(response, nil)

	// Assert
	require.NoError(t, err)
	assert.Equal(t, map[string][]string{"Temperatures": {"ID"}, "Rooms": nil}, keyPropertiesByEntitySet(edmx))
	assert.Equal(t, odata.EdmInt32, edmx.DataServices[0].Schemas[0].EntityTypes[0].Properties[0].Type)
}
