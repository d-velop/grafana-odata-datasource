package plugin

import (
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/url"
	"path"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/d-velop/grafana-odata-datasource/pkg/plugin/odata"
	"github.com/grafana/grafana-plugin-sdk-go/backend/log"
)

const (
	maxInspectedBodySize = 64 * 1024
	defaultRowLimit      = 10000
)

type nextLinkError struct {
	reason string
}

func (err *nextLinkError) Error() string {
	return err.reason
}

type queryOptions struct {
	orderBy []orderByKey
	top     int
}

type ODataClient interface {
	GetServiceRoot(ctx context.Context) (*queryResponse, error)
	GetMetadata(ctx context.Context) (*http.Response, error)
	Get(ctx context.Context, entitySet string, properties []property,
		filterConditions []filterCondition, options queryOptions) (*queryResponse, error)
	Count(ctx context.Context, entitySet string, filterConditions []filterCondition) (*queryResponse, error)
	GetNextPage(ctx context.Context, previous *queryResponse, page odata.Page) (*queryResponse, error)
	RowLimit() int
	DateTimeLocation() *time.Location
	InspectProtocol(response *queryResponse) (configured odata.Protocol, detected odata.Protocol)
}

type ODataClientImpl struct {
	httpClient       *http.Client
	baseUrl          string
	urlSpaceEncoding string
	dateTimeLocation *time.Location
	rowLimit         int
	compatibility    compatibility
	stableOrder      bool
	keyMutex         sync.Mutex
	keyProperties    map[string][]string
}

type queryResponse struct {
	statusCode  int
	header      http.Header
	body        []byte
	requestUrl  *url.URL
	executedUrl string
}

func (client *ODataClientImpl) get(ctx context.Context, requestUrl string, mimeType string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, requestUrl, nil)
	if err != nil {
		return nil, fmt.Errorf("error creating new request with context: %w", err)
	}
	req.Header.Set("Accept", mimeType)
	response, err := client.httpClient.Do(req)
	var urlErr *url.Error
	if errors.As(err, &urlErr) {
		if service, err := parseServiceUrl(client.baseUrl); err == nil {
			urlErr.URL = service.redact(req.URL)
		}
	}
	return response, err
}

func (client *ODataClientImpl) GetServiceRoot(ctx context.Context) (*queryResponse, error) {
	response, err := client.get(ctx, client.baseUrl, "application/json")
	if err != nil {
		return nil, err
	}
	defer func() { _ = response.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(response.Body, maxInspectedBodySize))
	if err != nil {
		log.DefaultLogger.Debug("Service root could not be read completely", "err", err)
	}
	return &queryResponse{statusCode: response.StatusCode, header: response.Header, body: body}, nil
}

func (client *ODataClientImpl) DateTimeLocation() *time.Location {
	if client.dateTimeLocation == nil {
		return time.UTC
	}
	return client.dateTimeLocation
}

func (client *ODataClientImpl) RowLimit() int {
	if client.rowLimit <= 0 {
		return defaultRowLimit
	}
	return client.rowLimit
}

func (client *ODataClientImpl) InspectProtocol(response *queryResponse) (configured odata.Protocol, detected odata.Protocol) {
	return client.compatibility.inspect(response)
}

func (client *ODataClientImpl) GetMetadata(ctx context.Context) (*http.Response, error) {
	requestUrl, err := url.Parse(client.baseUrl)
	if err != nil {
		return nil, err
	}
	requestUrl.Path = path.Join(requestUrl.Path, odata.Metadata)
	return client.get(ctx, requestUrl.String(), "application/xml")
}

func (client *ODataClientImpl) Get(ctx context.Context, entitySet string, properties []property, filterConditions []filterCondition, options queryOptions) (*queryResponse, error) {
	if client.stableOrder {
		options.orderBy = client.withKeyProperties(ctx, entitySet, options.orderBy)
	}
	return client.execute(ctx, entitySet, properties, filterConditions, options, func(ctx context.Context, requestUrl *url.URL) (*queryResponse, error) {
		return client.compatibility.request(ctx, client, requestUrl)
	})
}

func (client *ODataClientImpl) withKeyProperties(ctx context.Context, entitySet string, orderBy []orderByKey) []orderByKey {
	if mapOrderBy(orderBy) == "" {
		return orderBy
	}
	keyProperties, err := client.keyPropertiesOf(ctx, entitySet)
	if err != nil {
		log.DefaultLogger.Warn("Key properties for a stable order could not be loaded", "err", err)
		return orderBy
	}
	result := slices.Clone(orderBy)
	for _, name := range keyProperties {
		if !slices.ContainsFunc(orderBy, func(key orderByKey) bool { return key.Property.Name == name }) {
			result = append(result, orderByKey{Property: property{Name: name}, Direction: "asc"})
		}
	}
	return result
}

func (client *ODataClientImpl) keyPropertiesOf(ctx context.Context, entitySet string) ([]string, error) {
	client.keyMutex.Lock()
	defer client.keyMutex.Unlock()
	if client.keyProperties == nil {
		edmx, err := readEdmx(client.GetMetadata(ctx))
		if err != nil {
			return nil, err
		}
		client.keyProperties = keyPropertiesByEntitySet(edmx)
	}
	return client.keyProperties[entitySet], nil
}

func (client *ODataClientImpl) Count(ctx context.Context, entitySet string, filterConditions []filterCondition) (*queryResponse, error) {
	return client.execute(ctx, path.Join(entitySet, odata.Count), nil, filterConditions, queryOptions{}, func(ctx context.Context, requestUrl *url.URL) (*queryResponse, error) {
		return client.send(ctx, requestUrl, "text/plain, application/json")
	})
}

func (client *ODataClientImpl) GetNextPage(ctx context.Context, previous *queryResponse, page odata.Page) (*queryResponse, error) {
	service, err := parseServiceUrl(client.baseUrl)
	if err != nil {
		return nil, err
	}
	nextUrl, err := service.nextPageUrl(previous.requestUrl, page)
	if err != nil {
		return nil, err
	}
	if client.compatibility.formatRequired.Load() {
		nextUrl = withJsonFormat(nextUrl)
	}
	response, err := client.query(ctx, nextUrl)
	if err != nil {
		return nil, err
	}
	response.executedUrl = service.redact(response.requestUrl)
	return response, nil
}

func (client *ODataClientImpl) execute(ctx context.Context, resourcePath string, properties []property, filterConditions []filterCondition, options queryOptions, request requester) (*queryResponse, error) {
	service, err := parseServiceUrl(client.baseUrl)
	if err != nil {
		return nil, err
	}
	response, err := client.compatibility.adapt(ctx, client, func(protocol odata.Protocol) *url.URL {
		syntax := odata.FilterSyntax{Protocol: protocol, DateTimeLocation: client.DateTimeLocation()}
		return buildQueryUrl(service, resourcePath, properties, filterConditions, options, client.urlSpaceEncoding, syntax)
	}, request)
	if err != nil {
		return nil, err
	}
	response.executedUrl = service.redact(response.requestUrl)
	return response, nil
}

func (client *ODataClientImpl) query(ctx context.Context, requestUrl *url.URL) (*queryResponse, error) {
	return client.send(ctx, requestUrl, "application/json")
}

func (client *ODataClientImpl) send(ctx context.Context, requestUrl *url.URL, mimeType string) (*queryResponse, error) {
	log.DefaultLogger.Debug("Constructed request url", "url", requestUrl.String())
	response, err := readResponse(client.get(ctx, requestUrl.String(), mimeType))
	if err != nil {
		return nil, err
	}
	response.requestUrl = requestUrl
	return response, nil
}

func readResponse(response *http.Response, err error) (*queryResponse, error) {
	if err != nil {
		return nil, err
	}
	defer func() { _ = response.Body.Close() }()
	var reader io.Reader = response.Body
	if response.StatusCode != http.StatusOK {
		reader = io.LimitReader(response.Body, maxInspectedBodySize)
	}
	body, err := io.ReadAll(reader)
	if err != nil && response.StatusCode == http.StatusOK {
		return nil, err
	}
	return &queryResponse{statusCode: response.StatusCode, header: response.Header, body: body}, nil
}

type serviceUrl struct {
	url    url.URL
	params url.Values
}

func parseServiceUrl(baseUrl string) (serviceUrl, error) {
	parsedUrl, err := url.Parse(baseUrl)
	if err != nil {
		return serviceUrl{}, err
	}
	params, err := url.ParseQuery(parsedUrl.RawQuery)
	if err != nil {
		return serviceUrl{}, fmt.Errorf("error parsing query: %w", err)
	}
	return serviceUrl{url: *parsedUrl, params: params}, nil
}

func (service serviceUrl) redact(requestUrl *url.URL) string {
	redacted := *requestUrl
	parameters := strings.Split(redacted.RawQuery, "&")
	for i, parameter := range parameters {
		encodedName, _, _ := strings.Cut(parameter, "=")
		name, _ := url.QueryUnescape(encodedName)
		if service.params.Has(name) && !strings.HasPrefix(name, "$") {
			parameters[i] = encodedName + "=xxxxx"
		}
	}
	redacted.RawQuery = strings.Join(parameters, "&")
	return redacted.Redacted()
}

func (service serviceUrl) nextPageUrl(requestUrl *url.URL, page odata.Page) (*url.URL, error) {
	base := requestUrl
	if contextUrl, err := url.Parse(page.Context); err == nil {
		base = requestUrl.ResolveReference(contextUrl)
	}
	link, err := url.Parse(page.NextLink)
	if err != nil {
		return nil, &nextLinkError{reason: "the link of the service to the next page is invalid"}
	}
	nextUrl := base.ResolveReference(link)
	if !sameOrigin(nextUrl, &service.url) {
		return nil, &nextLinkError{reason: "the service links the next page to another host"}
	}
	if nextUrl.User == nil {
		nextUrl.User = service.url.User
	}
	nextUrl.RawQuery = withMissingParams(nextUrl, service.params)
	return nextUrl, nil
}

func sameOrigin(a *url.URL, b *url.URL) bool {
	return a.Scheme == b.Scheme && strings.EqualFold(a.Hostname(), b.Hostname()) && portOf(a) == portOf(b)
}

func portOf(u *url.URL) string {
	if port := u.Port(); port != "" {
		return port
	}
	if u.Scheme == "https" {
		return "443"
	}
	return "80"
}

func withMissingParams(requestUrl *url.URL, params url.Values) string {
	present := requestUrl.Query()
	parameters := []string{}
	if requestUrl.RawQuery != "" {
		parameters = append(parameters, requestUrl.RawQuery)
	}
	for _, name := range slices.Sorted(maps.Keys(params)) {
		if present.Has(name) {
			continue
		}
		for _, value := range params[name] {
			parameters = append(parameters, url.QueryEscape(name)+"="+url.QueryEscape(value))
		}
	}
	return strings.Join(parameters, "&")
}

func buildQueryUrl(service serviceUrl, entitySet string, properties []property, filterConditions []filterCondition, options queryOptions, urlSpaceEncoding string, syntax odata.FilterSyntax) *url.URL {
	requestUrl := service.url
	requestUrl.Path = path.Join(requestUrl.Path, entitySet)
	params := url.Values{}
	for key, values := range service.params {
		params[key] = slices.Clone(values)
	}
	filterParam := mapFilter(filterConditions, syntax)
	if len(filterParam) > 0 {
		params.Add(odata.Filter, filterParam)
	}
	selectParam := mapSelect(properties)
	if len(selectParam) > 0 {
		params.Add(odata.Select, selectParam)
	}
	orderByParam := mapOrderBy(options.orderBy)
	if len(orderByParam) > 0 {
		params.Add(odata.OrderBy, orderByParam)
	}
	if options.top > 0 {
		params.Add(odata.Top, strconv.Itoa(options.top))
	}
	encodedUrl := params.Encode()
	if urlSpaceEncoding == "%20" {
		encodedUrl = strings.ReplaceAll(encodedUrl, "+", "%20")
	}
	requestUrl.RawQuery = encodedUrl
	return &requestUrl
}

func withJsonFormat(requestUrl *url.URL) *url.URL {
	result := *requestUrl
	if result.Query().Has(odata.Format) {
		return &result
	}
	parameter := url.QueryEscape(odata.Format) + "=json"
	if result.RawQuery != "" {
		parameter = "&" + parameter
	}
	result.RawQuery += parameter
	return &result
}

func mapOrderBy(keys []orderByKey) string {
	var result []string
	for _, key := range keys {
		if key.Property.Name == "" {
			continue
		}
		direction := "asc"
		if key.Direction == "desc" {
			direction = "desc"
		}
		result = append(result, key.Property.Name+" "+direction)
	}
	return strings.Join(result, ",")
}

func mapSelect(properties []property) string {
	var result []string
	if len(properties) > 0 {
		for _, selectProp := range properties {
			result = append(result, selectProp.Name)
		}
	}
	return strings.Join(result[:], ",")
}

func mapFilter(filterConditions []filterCondition, syntax odata.FilterSyntax) string {
	conditions := make([]string, len(filterConditions))
	for i, condition := range filterConditions {
		conditions[i] = mapFilterCondition(condition, syntax)
	}
	return strings.Join(conditions, " and ")
}

func mapFilterCondition(condition filterCondition, syntax odata.FilterSyntax) string {
	if len(condition.Values) == 0 {
		return mapComparison(condition, condition.Value, syntax)
	}
	comparisons := make([]string, len(condition.Values))
	for i, value := range condition.Values {
		comparisons[i] = mapComparison(condition, value, syntax)
	}
	if condition.Operator == "ne" {
		return "(" + strings.Join(comparisons, " and ") + ")"
	}
	return "(" + strings.Join(comparisons, " or ") + ")"
}

func mapComparison(condition filterCondition, value string, syntax odata.FilterSyntax) string {
	switch condition.Operator {
	case "matchesPattern":
		return fmt.Sprintf("matchesPattern(%s,%s)", condition.Property.Name,
			odata.FilterLiteral(value, odata.EdmString, syntax))
	case "notMatchesPattern":
		return fmt.Sprintf("not matchesPattern(%s,%s)", condition.Property.Name,
			odata.FilterLiteral(value, odata.EdmString, syntax))
	}
	return fmt.Sprintf("%s %s %s", condition.Property.Name, condition.Operator,
		odata.FilterLiteral(value, condition.Property.Type, syntax))
}
