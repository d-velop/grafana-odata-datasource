package plugin

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/d-velop/grafana-odata-datasource/pkg/plugin/odata"
	"github.com/grafana/grafana-plugin-sdk-go/backend/log"
)

type compatibility struct {
	configured           odata.Protocol
	detected             atomic.Int32
	formatRequired       atomic.Bool
	serviceRootMutex     sync.Mutex
	serviceRootConsulted bool
}

type urlBuilder func(protocol odata.Protocol) (*url.URL, error)

type requester func(ctx context.Context, requestUrl *url.URL) (*queryResponse, error)

func protocolOfVersion(version string) odata.Protocol {
	switch strings.ToUpper(version) {
	case "V2", "V3":
		return odata.ProtocolLegacy
	case "V4":
		return odata.ProtocolV4
	default:
		return odata.ProtocolUnknown
	}
}

func (c *compatibility) protocol() odata.Protocol {
	if c.configured != odata.ProtocolUnknown {
		return c.configured
	}
	return odata.Protocol(c.detected.Load())
}

func (c *compatibility) adapt(ctx context.Context, client *ODataClientImpl, buildUrl urlBuilder, request requester) (*queryResponse, error) {
	assumed := c.protocol()
	assumedUrl, err := buildUrl(assumed)
	if err != nil {
		return nil, err
	}
	response, err := request(ctx, assumedUrl)
	if err != nil || c.configured != odata.ProtocolUnknown || !revealsProtocol(response.statusCode) {
		return response, err
	}

	detected := odata.DetectProtocol(response.header, response.body)
	if detected == odata.ProtocolUnknown && assumed == odata.ProtocolUnknown && mayBeSyntaxError(response.statusCode) {
		legacyUrl, err := buildUrl(odata.ProtocolLegacy)
		if err != nil {
			return nil, err
		}
		if legacyUrl.String() != assumedUrl.String() {
			detected = c.consultServiceRoot(ctx, client)
		}
	}
	if detected == odata.ProtocolUnknown || detected == assumed {
		return response, nil
	}
	c.remember(detected)

	detectedUrl, err := buildUrl(detected)
	if err != nil {
		return nil, err
	}
	if detectedUrl.String() == assumedUrl.String() {
		return response, nil
	}
	return request(ctx, detectedUrl)
}

func (c *compatibility) request(ctx context.Context, client *ODataClientImpl, requestUrl *url.URL) (*queryResponse, error) {
	formatUrl := withJsonFormat(requestUrl)
	if c.formatRequired.Load() {
		return client.query(ctx, formatUrl)
	}
	response, err := client.query(ctx, requestUrl)
	if err != nil || response.statusCode != http.StatusOK || !odata.IsMarkup(response.body) ||
		formatUrl.String() == requestUrl.String() {
		return response, err
	}
	formatResponse, err := client.query(ctx, formatUrl)
	if err != nil || formatResponse.statusCode != http.StatusOK || odata.IsMarkup(formatResponse.body) {
		return response, nil
	}
	c.formatRequired.Store(true)
	log.DefaultLogger.Info("Service requires $format=json to return JSON")
	return formatResponse, nil
}

func (c *compatibility) inspect(response *queryResponse) (configured odata.Protocol, detected odata.Protocol) {
	detected = odata.DetectProtocol(response.header, response.body)
	if detected != odata.ProtocolUnknown {
		c.remember(detected)
	}
	return c.configured, detected
}

func (c *compatibility) remember(detected odata.Protocol) {
	if c.detected.Swap(int32(detected)) != int32(detected) {
		log.DefaultLogger.Info("Detected OData protocol", "protocol", detected.String())
	}
}

func (c *compatibility) consultServiceRoot(ctx context.Context, client *ODataClientImpl) odata.Protocol {
	c.serviceRootMutex.Lock()
	defer c.serviceRootMutex.Unlock()
	if c.serviceRootConsulted {
		return c.protocol()
	}
	response, err := client.GetServiceRoot(ctx)
	if err != nil {
		log.DefaultLogger.Debug("Service root not available for protocol detection", "err", err)
		return c.protocol()
	}
	if !revealsProtocol(response.statusCode) {
		return c.protocol()
	}
	c.serviceRootConsulted = true
	c.inspect(response)
	return c.protocol()
}

func revealsProtocol(statusCode int) bool {
	return statusCode == http.StatusOK || mayBeSyntaxError(statusCode)
}

func mayBeSyntaxError(statusCode int) bool {
	return statusCode == http.StatusBadRequest || statusCode == http.StatusInternalServerError
}
