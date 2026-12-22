package plugin

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/d-velop/grafana-odata-datasource/pkg/plugin/odata"
	"github.com/grafana/grafana-plugin-sdk-go/backend"
	"github.com/grafana/grafana-plugin-sdk-go/backend/httpclient"
	"github.com/grafana/grafana-plugin-sdk-go/data"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

const compatibilityDirectory = "testdata/compatibility"

type compatibilityCase struct {
	Name          string            `json:"name"`
	Path          string            `json:"path"`
	Config        json.RawMessage   `json:"config"`
	SecureConfig  map[string]string `json:"secureConfig"`
	BasicAuthUser string            `json:"basicAuthUser"`
	Query         json.RawMessage   `json:"query"`
	Response      struct {
		Status  int               `json:"status"`
		Headers map[string]string `json:"headers"`
		Body    string            `json:"body"`
	} `json:"response"`
}

type compatibilityOutcome struct {
	Requests []string             `json:"requests"`
	Error    string               `json:"error,omitempty"`
	Notices  []string             `json:"notices,omitempty"`
	Fields   []compatibilityField `json:"fields,omitempty"`
}

type compatibilityField struct {
	Name   string            `json:"name"`
	Type   string            `json:"type"`
	Labels map[string]string `json:"labels,omitempty"`
	Values []string          `json:"values"`
}

type intendedChange struct {
	Reason  string               `json:"reason"`
	Outcome compatibilityOutcome `json:"outcome"`
}

func TestCompatibilityWithRelease121(t *testing.T) {
	var cases []compatibilityCase
	readCompatibilityFile(t, "cases.json", &cases)

	if recordingFile := os.Getenv("RECORD_COMPATIBILITY"); recordingFile != "" {
		recordOutcomes(t, cases, recordingFile)
		return
	}

	released := map[string]compatibilityOutcome{}
	readCompatibilityFile(t, "release-1.2.1.json", &released)
	changes := map[string]intendedChange{}
	readCompatibilityFile(t, "changes-since-1.2.1.json", &changes)
	require.Len(t, released, len(cases))

	for _, c := range cases {
		t.Run(c.Name, func(t *testing.T) {
			expected, recorded := released[c.Name]
			require.True(t, recorded)
			if change, changed := changes[c.Name]; changed {
				require.NotEmpty(t, change.Reason)
				require.NotEqual(t, expected, change.Outcome)
				expected = change.Outcome
			}
			require.Equal(t, sortedByTime(t, expected), execute(t, c))
			delete(changes, c.Name)
		})
	}
	require.Empty(t, changes)
}

func sortedByTime(t *testing.T, outcome compatibilityOutcome) compatibilityOutcome {
	t.Helper()
	if len(outcome.Fields) == 0 || outcome.Fields[0].Labels["time"] == "" {
		return outcome
	}
	times := make([]time.Time, len(outcome.Fields[0].Values))
	rows := make([]int, len(times))
	for i, value := range outcome.Fields[0].Values {
		rows[i] = i
		if value != "null" {
			timestamp, err := time.Parse(time.RFC3339Nano, value)
			require.NoError(t, err)
			times[i] = timestamp
		}
	}
	slices.SortStableFunc(rows, func(a, b int) int { return times[a].Compare(times[b]) })
	fields := slices.Clone(outcome.Fields)
	for i, field := range fields {
		fields[i].Values = make([]string, len(rows))
		for j, row := range rows {
			fields[i].Values[j] = field.Values[row]
		}
	}
	outcome.Fields = fields
	return outcome
}

func readCompatibilityFile(t *testing.T, name string, target any) {
	t.Helper()
	content, err := os.ReadFile(filepath.Join(compatibilityDirectory, name))
	require.NoError(t, err)
	require.NoError(t, json.Unmarshal(content, target))
}

func recordOutcomes(t *testing.T, cases []compatibilityCase, file string) {
	t.Helper()
	outcomes := map[string]compatibilityOutcome{}
	for _, c := range cases {
		outcomes[c.Name] = execute(t, c)
	}
	content, err := json.MarshalIndent(outcomes, "", "  ")
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(file, append(content, '\n'), 0o600))
}

func execute(t *testing.T, c compatibilityCase) (outcome compatibilityOutcome) {
	t.Helper()
	var requests []string
	lastPage := lastPageAfter(c.Response.Body)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests = append(requests, describeRequest(r))
		for name, value := range c.Response.Headers {
			w.Header().Set(name, value)
		}
		if lastPage != "" && strings.HasSuffix(r.URL.RequestURI(), lastPage) {
			_, _ = w.Write([]byte(`{"value":[]}`))
			return
		}
		w.WriteHeader(c.Response.Status)
		_, _ = w.Write([]byte(c.Response.Body))
	}))
	defer server.Close()
	defer func() {
		if cause := recover(); cause != nil {
			outcome = compatibilityOutcome{Requests: requests, Error: fmt.Sprintf("panic: %v", cause)}
		}
	}()

	instance, err := newDatasourceInstance(context.Background(), backend.DataSourceInstanceSettings{
		URL:                     server.URL + c.Path,
		JSONData:                c.Config,
		DecryptedSecureJSONData: c.SecureConfig,
		BasicAuthEnabled:        c.BasicAuthUser != "",
		BasicAuthUser:           c.BasicAuthUser,
	})
	require.NoError(t, err)
	im := managerMock{}
	im.On("Get", mock.Anything, mock.Anything).Return(instance, nil)
	ds := ODataSource{&im}
	request := &backend.QueryDataRequest{Queries: []backend.DataQuery{{
		RefID: "A",
		JSON:  c.Query,
		TimeRange: backend.TimeRange{
			From: time.Date(2022, 4, 21, 12, 0, 0, 0, time.UTC),
			To:   time.Date(2022, 4, 21, 18, 0, 0, 0, time.UTC),
		},
	}}}

	ctx := withForwardedIdentity(context.Background(), "Bearer forwarded")
	_, err = ds.QueryData(ctx, request)
	require.NoError(t, err)
	result, err := ds.QueryData(ctx, request)
	require.NoError(t, err)
	outcome = describeResponse(result.Responses["A"])
	outcome.Requests = requests
	return outcome
}

func lastPageAfter(body string) string {
	page, err := odata.MapToPage([]byte(body))
	if err != nil || page.NextLink == "" {
		return ""
	}
	return "/" + page.NextLink
}

func withForwardedIdentity(ctx context.Context, token string) context.Context {
	return httpclient.WithContextualMiddleware(ctx,
		httpclient.MiddlewareFunc(func(options httpclient.Options, next http.RoundTripper) http.RoundTripper {
			return httpclient.RoundTripperFunc(func(r *http.Request) (*http.Response, error) {
				if options.ForwardHTTPHeaders {
					r.Header.Set("Authorization", token)
				}
				return next.RoundTrip(r)
			})
		}))
}

func describeRequest(r *http.Request) string {
	description := r.Method + " " + r.URL.RequestURI()
	for _, name := range []string{"Accept", "Authorization", "X-Custom"} {
		if value := r.Header.Get(name); value != "" {
			description += " | " + name + ": " + value
		}
	}
	return description
}

func describeResponse(response backend.DataResponse) compatibilityOutcome {
	outcome := compatibilityOutcome{}
	if response.Error != nil {
		outcome.Error = response.Error.Error()
	}
	for _, frame := range response.Frames {
		for _, notice := range frame.Meta.Notices {
			outcome.Notices = append(outcome.Notices, notice.Text)
		}
		for _, field := range frame.Fields {
			outcome.Fields = append(outcome.Fields, describeField(field))
		}
	}
	return outcome
}

func describeField(field *data.Field) compatibilityField {
	description := compatibilityField{Name: field.Name, Type: field.Type().String(), Labels: field.Labels, Values: []string{}}
	for i := range field.Len() {
		description.Values = append(description.Values, describeValue(field.At(i)))
	}
	return description
}

func describeValue(value any) string {
	pointer := reflect.ValueOf(value)
	if pointer.IsNil() {
		return "null"
	}
	if timestamp, ok := value.(*time.Time); ok {
		return timestamp.UTC().Format(time.RFC3339Nano)
	}
	return fmt.Sprint(pointer.Elem().Interface())
}
