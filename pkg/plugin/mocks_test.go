package plugin

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"time"

	"github.com/d-velop/grafana-odata-datasource/pkg/plugin/odata"
	"github.com/grafana/grafana-plugin-sdk-go/backend"
	"github.com/grafana/grafana-plugin-sdk-go/backend/instancemgmt"
	"github.com/stretchr/testify/mock"
)

type clientMock struct {
	statusCode int
	body       []byte
	err        error
	mock.Mock
}

type managerMock struct {
	mock.Mock
}

type callResourceResponseSenderMock struct {
	csr *backend.CallResourceResponse
}

func (client *clientMock) GetServiceRoot(_ context.Context) (*queryResponse, error) {
	return &queryResponse{statusCode: client.statusCode, body: client.body}, client.err
}

func (client *clientMock) DateTimeLocation() *time.Location {
	return time.UTC
}

func (client *clientMock) InspectProtocol(_ *queryResponse) (configured odata.Protocol, detected odata.Protocol) {
	return odata.ProtocolUnknown, odata.ProtocolUnknown
}

func (client *clientMock) GetMetadata(_ context.Context) (*http.Response, error) {
	return &http.Response{StatusCode: client.statusCode,
		Body: io.NopCloser(bytes.NewReader(client.body))}, client.err
}

func (client *clientMock) Get(_ context.Context, _ string, _ []property, _ []filterCondition, _ queryOptions) (*queryResponse, error) {
	return &queryResponse{statusCode: client.statusCode, body: client.body}, client.err
}

func (client *clientMock) GetNextPage(_ context.Context, _ *queryResponse, _ odata.Page) (*queryResponse, error) {
	return &queryResponse{statusCode: client.statusCode, body: client.body}, client.err
}

func (client *clientMock) RowLimit() int {
	return defaultRowLimit
}

func (client *clientMock) Count(_ context.Context, _ string, _ []filterCondition) (*queryResponse, error) {
	return &queryResponse{statusCode: client.statusCode, body: client.body}, client.err
}

func (im *managerMock) Get(ctx context.Context, pluginContext backend.PluginContext) (instancemgmt.Instance, error) {
	args := im.Called(ctx, pluginContext)
	return args.Get(0), args.Error(1)
}

func (im *managerMock) Do(ctx context.Context, pluginContext backend.PluginContext, fn instancemgmt.InstanceCallbackFunc) error {
	args := im.Called(ctx, pluginContext, fn)
	return args.Error(0)
}

func (crrsm *callResourceResponseSenderMock) Send(csr *backend.CallResourceResponse) error {
	crrsm.csr = csr
	return nil
}
