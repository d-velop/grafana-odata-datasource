package plugin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
	_ "time/tzdata"

	"github.com/d-velop/grafana-odata-datasource/pkg/plugin/odata"
	"github.com/grafana/grafana-plugin-sdk-go/backend"
	"github.com/grafana/grafana-plugin-sdk-go/backend/datasource"
	"github.com/grafana/grafana-plugin-sdk-go/backend/httpclient"
	"github.com/grafana/grafana-plugin-sdk-go/backend/instancemgmt"
	"github.com/grafana/grafana-plugin-sdk-go/backend/log"
	"github.com/grafana/grafana-plugin-sdk-go/backend/resource"
	"github.com/grafana/grafana-plugin-sdk-go/data"
)

var (
	_ backend.QueryDataHandler    = (*ODataSource)(nil)
	_ backend.CheckHealthHandler  = (*ODataSource)(nil)
	_ backend.CallResourceHandler = (*ODataSource)(nil)
)

type ODataSource struct {
	im instancemgmt.InstanceManager
}

type DatasourceSettings struct {
	URLSpaceEncoding        string   `json:"urlSpaceEncoding"`
	OauthPassThru           bool     `json:"oauthPassThru"`
	ODataVersion            string   `json:"odataVersion"`
	DateTimeTimezone        string   `json:"dateTimeTimezone"`
	KeepCookies             []string `json:"keepCookies"`
	OAuth2ClientCredentials bool     `json:"oauth2ClientCredentials"`
	OAuth2TokenURL          string   `json:"oauth2TokenUrl"`
	OAuth2ClientID          string   `json:"oauth2ClientId"`
	OAuth2Scopes            string   `json:"oauth2Scopes"`
	RowLimit                int      `json:"rowLimit"`
	StableOrder             *bool    `json:"stableOrder"`
}

func newDatasourceInstance(ctx context.Context, settings backend.DataSourceInstanceSettings) (instancemgmt.Instance, error) {
	var dsSettings DatasourceSettings
	if len(settings.JSONData) > 1 {
		if err := json.Unmarshal(settings.JSONData, &dsSettings); err != nil {
			return nil, err
		}
	}

	dateTimeLocation, err := loadLocation(dsSettings.DateTimeTimezone)
	if err != nil {
		return nil, fmt.Errorf("invalid time zone of Edm.DateTime: %w", err)
	}

	clientOptions, err := settings.HTTPClientOptions(ctx)
	if err != nil {
		return nil, err
	}

	if dsSettings.OauthPassThru || len(dsSettings.KeepCookies) > 0 {
		clientOptions.ForwardHTTPHeaders = true
	}

	if dsSettings.OAuth2ClientCredentials {
		middleware, err := clientCredentialsMiddleware(dsSettings, settings.DecryptedSecureJSONData[clientSecretKey],
			clientOptions)
		if err != nil {
			return nil, err
		}
		clientOptions.Middlewares = append(httpclient.DefaultMiddlewares(), middleware)
	}

	client, err := httpclient.New(clientOptions)
	if err != nil {
		return nil, err
	}

	return &ODataSourceInstance{
		&ODataClientImpl{
			httpClient:       client,
			baseUrl:          settings.URL,
			urlSpaceEncoding: dsSettings.URLSpaceEncoding,
			dateTimeLocation: dateTimeLocation,
			rowLimit:         dsSettings.RowLimit,
			stableOrder:      dsSettings.StableOrder == nil || *dsSettings.StableOrder,
			compatibility:    compatibility{configured: protocolOfVersion(dsSettings.ODataVersion)},
		},
	}, nil
}

func loadLocation(timezone string) (*time.Location, error) {
	if timezone == "" || strings.EqualFold(timezone, "utc") {
		return time.UTC, nil
	}
	return time.LoadLocation(timezone)
}

type ODataSourceInstance struct {
	client ODataClient
}

func NewODataSource(ctx context.Context, _ backend.DataSourceInstanceSettings) (instancemgmt.Instance, error) {
	im := datasource.NewInstanceManager(newDatasourceInstance)
	ds := &ODataSource{
		im: im,
	}
	return ds, nil
}

func (ds *ODataSource) getClientInstance(ctx context.Context, pluginContext backend.PluginContext) (ODataClient, error) {
	instance, err := ds.im.Get(ctx, pluginContext)
	if err != nil {
		return nil, err
	}
	clientInstance := instance.(*ODataSourceInstance).client
	return clientInstance, nil
}

func (ds *ODataSource) logTokenStatus(h http.Header) {
	if log.DefaultLogger.Level() <= log.Debug {
		auth := strings.ToLower(h.Get(backend.OAuthIdentityTokenHeaderName))
		bearerToken := strings.HasPrefix(auth, "bearer ") && strings.TrimSpace(auth[7:]) != ""
		log.DefaultLogger.Debug("bearer token", "present", bearerToken)
		idTokenPresent := h.Get(backend.OAuthIdentityIDTokenHeaderName) != ""
		log.DefaultLogger.Debug("id token", "present", idTokenPresent)
	}
}

func (ds *ODataSource) QueryData(ctx context.Context, req *backend.QueryDataRequest) (*backend.QueryDataResponse,
	error) {
	ds.logTokenStatus(req.GetHTTPHeaders())
	clientInstance, err := ds.getClientInstance(ctx, req.PluginContext)
	if err != nil {
		return nil, err
	}
	response := backend.NewQueryDataResponse()
	for _, q := range req.Queries {
		res := ds.query(ctx, clientInstance, q)
		response.Responses[q.RefID] = res
	}
	return response, nil
}

func (ds *ODataSource) CheckHealth(ctx context.Context, req *backend.CheckHealthRequest) (*backend.CheckHealthResult,
	error) {
	ds.logTokenStatus(req.GetHTTPHeaders())
	var status backend.HealthStatus
	var message string
	clientInstance, err := ds.getClientInstance(ctx, req.PluginContext)
	if err != nil {
		return &backend.CheckHealthResult{
			Status:  backend.HealthStatusError,
			Message: fmt.Sprintf("Health check failed: %s", err.Error()),
		}, nil
	}
	res, err := clientInstance.GetServiceRoot(ctx)
	if err != nil {
		status = backend.HealthStatusError
		message = fmt.Sprintf("Health check failed: %s", err.Error())
	} else {
		if res.statusCode == 200 {
			status = backend.HealthStatusOk
			message = healthMessage(clientInstance.InspectProtocol(res))
		} else {
			status = backend.HealthStatusError
			message = fmt.Sprintf("Health check failed: %s", unexpectedStatus(res.statusCode))
		}
	}
	return &backend.CheckHealthResult{
		Status:  status,
		Message: message,
	}, nil
}

func healthMessage(configured odata.Protocol, detected odata.Protocol) string {
	const success = "Data Source is working as expected."
	switch {
	case detected == odata.ProtocolUnknown || detected == configured:
		return success
	case configured == odata.ProtocolUnknown:
		return fmt.Sprintf("%s Detected OData version: %s.", success, detected)
	default:
		return fmt.Sprintf("The service is available, but it uses OData %s while %s is configured. "+
			"Filters may fail, consider changing the OData version to Auto.", detected, configured)
	}
}

func (ds *ODataSource) CallResource(ctx context.Context, req *backend.CallResourceRequest,
	sender backend.CallResourceResponseSender) error {
	ds.logTokenStatus(req.GetHTTPHeaders())
	switch req.Path {
	case "metadata":
		if err := ds.getMetadata(ctx, req, sender); err != nil {
			log.DefaultLogger.Error("Metadata could not be loaded", "err", err)
			return sendError(sender, err)
		}
		return nil
	default:
		return sender.Send(&backend.CallResourceResponse{
			Status: http.StatusNotFound,
		})
	}
}

func (ds *ODataSource) query(ctx context.Context, clientInstance ODataClient, query backend.DataQuery) backend.DataResponse {
	log.DefaultLogger.Debug("query", "query.JSON", string(query.JSON))
	response := backend.DataResponse{}
	var qm queryModel
	err := json.Unmarshal(query.JSON, &qm)
	if err != nil {
		response.Error = fmt.Errorf("error unmarshalling query json: %w", err)
		return response
	}
	qm.Properties = CompleteProperties(qm.Properties)
	filterConditionCount := len(qm.FilterConditions)
	qm.FilterConditions = CompleteFilterConditions(qm.FilterConditions)
	ignoredFilterConditions := filterConditionCount - len(qm.FilterConditions)

	if qm.Format == formatCount {
		return count(ctx, clientInstance, query, qm, ignoredFilterConditions)
	}

	qm.SeriesProperties = effectiveSeriesProperties(qm)

	// Prevent empty queries from being executed
	if qm.TimeProperty == nil && len(qm.Properties) == 0 {
		return response
	}

	frame := data.NewFrame("response")
	frame.Name = query.RefID
	if frame.Meta == nil {
		frame.Meta = &data.FrameMeta{}
	}
	if qm.Format == formatLogs {
		frame.Meta.PreferredVisualization = data.VisTypeLogs
	}
	if ignoredFilterConditions > 0 {
		frame.AppendNotices(IgnoredFilterConditionsNotice(ignoredFilterConditions))
	}

	columns := frameColumns(qm)
	for _, column := range columns {
		frame.Fields = append(frame.Fields, data.NewField(column.name, column.labels, odata.ToArray(column.property.Type)))
	}

	resp, err := clientInstance.Get(ctx, qm.EntitySet.Name, selectedProperties(qm),
		append(qm.FilterConditions, TimeRangeToFilter(query.TimeRange, qm.TimeProperty)...),
		queryOptions{orderBy: qm.OrderBy, top: qm.Top})
	if err != nil {
		response.Error = err
		return response
	}

	log.DefaultLogger.Debug("request response status", "status", resp.statusCode)
	page, err := readPage(resp)
	if err != nil {
		return failedResponse(query.RefID, resp, err)
	}
	frame.Meta.ExecutedQueryString = resp.executedUrl

	if page.Entries == nil {
		frame.AppendNotices(UnknownResponseNotice())
	}
	entries, notices, failed, err := followPages(ctx, clientInstance, resp, page, qm.RowLimit, qm.Top)
	if failed != nil {
		return failedResponse(query.RefID, failed, err)
	}
	if err != nil {
		response.Error = err
		return response
	}
	frame.AppendNotices(notices...)

	log.DefaultLogger.Debug("query complete", "noOfEntities", len(entries))

	if len(qm.SeriesProperties) > 0 {
		response.Frames = seriesFrames(frame, columns, qm.SeriesProperties, entries, clientInstance.DateTimeLocation())
		return response
	}
	var rows [][]interface{}
	for _, entry := range entries {
		object, ok := entry.(map[string]interface{})
		if !ok {
			// TODO: error handling
			continue
		}
		rows = append(rows, rowOf(object, columns, clientInstance.DateTimeLocation()))
	}
	if qm.TimeProperty != nil && qm.Format != formatLogs {
		slices.SortStableFunc(rows, compareTime)
	}
	for _, row := range rows {
		frame.AppendRow(row...)
	}
	response.Frames = append(response.Frames, frame)
	return response
}

func readPage(resp *queryResponse) (odata.Page, error) {
	if err := statusError(resp); err != nil {
		return odata.Page{}, err
	}
	if odata.IsMarkup(resp.body) {
		return odata.Page{}, errors.New("the service returned XML or HTML, but only JSON is supported")
	}
	return odata.MapToPage(resp.body)
}

func followPages(ctx context.Context, clientInstance ODataClient, resp *queryResponse,
	page odata.Page, queryRowLimit int, top int) ([]interface{}, []data.Notice, *queryResponse, error) {
	entries := page.Entries
	if top > 0 && len(entries) > top {
		return entries[:top], []data.Notice{IgnoredTopNotice(top)}, nil, nil
	}
	rowLimit := clientInstance.RowLimit()
	if queryRowLimit > 0 {
		rowLimit = queryRowLimit
	}
	limit := rowLimit
	if top > 0 && top < limit {
		limit = top
	}
	for page.NextLink != "" && len(page.Entries) > 0 && len(entries) < limit {
		next, err := clientInstance.GetNextPage(ctx, resp, page)
		var linkErr *nextLinkError
		if errors.As(err, &linkErr) {
			return entries, []data.Notice{UnfollowedNextLinkNotice(len(entries), linkErr)}, nil, nil
		}
		if err != nil {
			return nil, nil, nil, err
		}
		if page, err = readPage(next); err != nil {
			return nil, nil, next, err
		}
		resp = next
		entries = append(entries, page.Entries...)
	}
	if top > 0 && len(entries) >= top {
		return entries[:top], nil, nil, nil
	}
	if page.NextLink != "" && len(entries) >= rowLimit {
		return entries, []data.Notice{RowLimitNotice(len(entries), queryRowLimit > 0)}, nil, nil
	}
	return entries, nil, nil, nil
}

func rowOf(object map[string]interface{}, columns []frameColumn, dateTimeLocation *time.Location) []interface{} {
	values := make([]interface{}, len(columns))
	for i, column := range columns {
		values[i] = odata.MapValue(object[column.property.Name], column.property.Type, dateTimeLocation)
	}
	return values
}

func count(ctx context.Context, clientInstance ODataClient, query backend.DataQuery, qm queryModel, ignoredFilterConditions int) backend.DataResponse {
	response := backend.DataResponse{}
	if qm.EntitySet.Name == "" {
		return response
	}
	resp, err := clientInstance.Count(ctx, qm.EntitySet.Name,
		append(qm.FilterConditions, TimeRangeToFilter(query.TimeRange, qm.TimeProperty)...))
	if err != nil {
		response.Error = err
		return response
	}
	if err := statusError(resp); err != nil {
		return failedResponse(query.RefID, resp, err)
	}
	value, err := strconv.ParseInt(strings.TrimSpace(strings.TrimPrefix(string(resp.body), "\ufeff")), 10, 64)
	if err != nil {
		return failedResponse(query.RefID, resp, errors.New("the service did not return a number for $count"))
	}
	frame := data.NewFrame(query.RefID, data.NewField("count", nil, []int64{value}))
	frame.Meta = &data.FrameMeta{ExecutedQueryString: resp.executedUrl}
	if ignoredFilterConditions > 0 {
		frame.AppendNotices(IgnoredFilterConditionsNotice(ignoredFilterConditions))
	}
	response.Frames = append(response.Frames, frame)
	return response
}

func failedResponse(refId string, resp *queryResponse, err error) backend.DataResponse {
	frame := data.NewFrame(refId)
	frame.Meta = &data.FrameMeta{ExecutedQueryString: resp.executedUrl}
	return backend.DataResponse{Error: err, Frames: data.Frames{frame}}
}

func sendError(sender backend.CallResourceResponseSender, err error) error {
	body, _ := json.Marshal(map[string]string{"message": err.Error()})
	return sender.Send(&backend.CallResourceResponse{
		Status:  http.StatusBadGateway,
		Headers: map[string][]string{"Content-Type": {"application/json"}},
		Body:    body,
	})
}

func unexpectedStatus(statusCode int) error {
	switch statusCode {
	case http.StatusUnauthorized, http.StatusForbidden:
		return fmt.Errorf("the service returned status code %d, check the credentials", statusCode)
	case http.StatusNotFound:
		return fmt.Errorf("the service returned status code %d, check the URL", statusCode)
	default:
		return fmt.Errorf("the service returned status code %d", statusCode)
	}
}

func statusError(resp *queryResponse) error {
	if resp.statusCode == http.StatusOK {
		return nil
	}
	if message := odata.ErrorMessage(resp.body); message != "" {
		return fmt.Errorf("get failed with status code %d: %s", resp.statusCode, message)
	}
	return fmt.Errorf("get failed with status code %d", resp.statusCode)
}

type frameColumn struct {
	name     string
	labels   data.Labels
	property property
}

func frameColumns(qm queryModel) []frameColumn {
	var columns []frameColumn
	if qm.TimeProperty != nil {
		log.DefaultLogger.Debug("Time property configured", "name", qm.TimeProperty.Name)
		labels := data.Labels{"time": qm.TimeProperty.Name}
		columns = append(columns, frameColumn{name: qm.TimeProperty.Name, labels: labels, property: *qm.TimeProperty})
	}
	logLine, logLevel := logProperties(qm)
	if logLine != nil {
		columns = append(columns, frameColumn{name: logLine.Name, property: *logLine})
	}
	if logLevel != nil {
		columns = append(columns, frameColumn{name: logLevelFieldName, property: *logLevel})
	}
	for _, prop := range qm.Properties {
		if isLogProperty(prop, logLine) || isLogProperty(prop, logLevel) || containsProperty(qm.SeriesProperties, prop) {
			continue
		}
		columns = append(columns, frameColumn{name: prop.Name, property: prop})
	}
	return columns
}

func logProperties(qm queryModel) (*property, *property) {
	if qm.Format != formatLogs {
		return nil, nil
	}
	return namedProperty(qm.LogLineProperty), namedProperty(qm.LogLevelProperty)
}

func namedProperty(prop *property) *property {
	if prop == nil || prop.Name == "" {
		return nil
	}
	return prop
}

func isLogProperty(prop property, logProperty *property) bool {
	return logProperty != nil && prop.Name == logProperty.Name
}

func selectedProperties(qm queryModel) []property {
	props := qm.Properties
	if qm.TimeProperty != nil {
		props = append(props, *qm.TimeProperty)
	}
	logLine, logLevel := logProperties(qm)
	for _, logProperty := range []*property{logLine, logLevel} {
		if logProperty != nil && !containsProperty(props, *logProperty) {
			props = append(props, *logProperty)
		}
	}
	for _, prop := range qm.SeriesProperties {
		if !containsProperty(props, prop) {
			props = append(props, prop)
		}
	}
	return props
}

func containsProperty(props []property, prop property) bool {
	for _, candidate := range props {
		if candidate.Name == prop.Name {
			return true
		}
	}
	return false
}

func (ds *ODataSource) getMetadata(ctx context.Context, req *backend.CallResourceRequest,
	sender backend.CallResourceResponseSender) error {
	clientInstance, err := ds.getClientInstance(ctx, req.PluginContext)
	if err != nil {
		return err
	}
	edmx, err := readEdmx(clientInstance.GetMetadata(ctx))
	if err != nil {
		return err
	}

	metadata := schema{
		EntityTypes: make(map[string]entityType),
		EntitySets:  make(map[string]entitySet),
	}
	for _, ds := range edmx.DataServices {
		for _, s := range ds.Schemas {
			for _, et := range s.EntityTypes {
				qualifiedName := s.Namespace + "." + et.Name
				var properties []property
				for _, p := range et.Properties {
					prop := property{
						Name: p.Name,
						Type: p.Type,
					}
					properties = append(properties, prop)
				}
				metadata.EntityTypes[qualifiedName] = entityType{
					Name:          et.Name,
					QualifiedName: qualifiedName,
					Properties:    properties,
				}
			}
			for _, enumType := range s.EnumTypes {
				metadata.EnumTypes = append(metadata.EnumTypes, s.Namespace+"."+enumType.Name)
			}
			for _, definition := range s.TypeDefinitions {
				if metadata.TypeDefinitions == nil {
					metadata.TypeDefinitions = map[string]string{}
				}
				metadata.TypeDefinitions[s.Namespace+"."+definition.Name] = definition.UnderlyingType
			}
			for _, ec := range s.EntityContainers {
				for _, es := range ec.EntitySet {
					metadata.EntitySets[es.Name] = entitySet{
						Name:       es.Name,
						EntityType: es.EntityType,
					}
				}
			}
		}
	}

	return resource.SendJSON(sender, metadata)
}
