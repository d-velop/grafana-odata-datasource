package plugin

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/grafana/grafana-plugin-sdk-go/backend"
	"github.com/stretchr/testify/require"
)

type tokenRequest struct {
	clientID     string
	clientSecret string
	grantType    string
	scope        string
}

func newTokenServer(t *testing.T, status int, body string) (*httptest.Server, *[]tokenRequest) {
	t.Helper()
	var requests []tokenRequest
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.NoError(t, r.ParseForm())
		clientID, clientSecret, _ := r.BasicAuth()
		requests = append(requests, tokenRequest{
			clientID:     clientID,
			clientSecret: clientSecret,
			grantType:    r.PostForm.Get("grant_type"),
			scope:        r.PostForm.Get("scope"),
		})
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(server.Close)
	return server, &requests
}

func newODataServer(t *testing.T) (*httptest.Server, *[]string) {
	t.Helper()
	var authorizations []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		authorizations = append(authorizations, r.Header.Get("Authorization"))
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(server.Close)
	return server, &authorizations
}

func clientCredentialsSettings(t *testing.T, url string, tokenURL string, scopes string) backend.DataSourceInstanceSettings {
	t.Helper()
	jsonData, err := json.Marshal(map[string]any{
		"oauth2ClientCredentials": true,
		"oauth2TokenUrl":          tokenURL,
		"oauth2ClientId":          "grafana",
		"oauth2Scopes":            scopes,
	})
	require.NoError(t, err)
	return backend.DataSourceInstanceSettings{
		URL:                     url,
		JSONData:                jsonData,
		DecryptedSecureJSONData: map[string]string{clientSecretKey: "secret"},
	}
}

func getServiceRoot(t *testing.T, settings backend.DataSourceInstanceSettings, times int) error {
	t.Helper()
	dsi, err := newDatasourceInstance(context.TODO(), settings)
	require.NoError(t, err)
	client := dsi.(*ODataSourceInstance).client
	for i := 0; i < times; i++ {
		resp, err := client.GetServiceRoot(context.TODO())
		if err != nil {
			return err
		}
		_ = resp.Body.Close()
	}
	return nil
}

func TestClientCredentialsAuthorizeRequestsWithToken(t *testing.T) {
	// Arrange
	tokenServer, tokenRequests := newTokenServer(t, http.StatusOK,
		`{"access_token":"token-1","token_type":"Bearer","expires_in":3600}`)
	odataServer, authorizations := newODataServer(t)
	settings := clientCredentialsSettings(t, odataServer.URL, tokenServer.URL, "api://odata/.default  other")

	// Act
	err := getServiceRoot(t, settings, 2)

	// Assert
	require.NoError(t, err)
	require.Equal(t, []string{"Bearer token-1", "Bearer token-1"}, *authorizations)
	require.Equal(t, []tokenRequest{{
		clientID:     "grafana",
		clientSecret: "secret",
		grantType:    "client_credentials",
		scope:        "api://odata/.default other",
	}}, *tokenRequests)
}

func TestClientCredentialsReplaceBasicAuth(t *testing.T) {
	// Arrange
	tokenServer, _ := newTokenServer(t, http.StatusOK, `{"access_token":"token-1","token_type":"Bearer"}`)
	odataServer, authorizations := newODataServer(t)
	settings := clientCredentialsSettings(t, odataServer.URL, tokenServer.URL, "")
	settings.BasicAuthEnabled = true
	settings.BasicAuthUser = "user"
	settings.DecryptedSecureJSONData["basicAuthPassword"] = "password"

	// Act
	err := getServiceRoot(t, settings, 1)

	// Assert
	require.NoError(t, err)
	require.Equal(t, []string{"Bearer token-1"}, *authorizations)
}

func TestClientCredentialsReportRejectedClient(t *testing.T) {
	// Arrange
	tokenServer, _ := newTokenServer(t, http.StatusUnauthorized,
		`{"error":"invalid_client","error_description":"Invalid client or Invalid client credentials"}`)
	odataServer, authorizations := newODataServer(t)
	settings := clientCredentialsSettings(t, odataServer.URL, tokenServer.URL, "")

	// Act
	err := getServiceRoot(t, settings, 1)

	// Assert
	require.ErrorContains(t, err, "invalid_client")
	require.Empty(t, *authorizations)
}

func TestClientCredentialsNeedTokenURLAndClientID(t *testing.T) {
	tests := []struct {
		name     string
		jsonData string
	}{
		{name: "without token URL", jsonData: `{"oauth2ClientCredentials":true,"oauth2ClientId":"grafana"}`},
		{name: "without client ID", jsonData: `{"oauth2ClientCredentials":true,"oauth2TokenUrl":"http://localhost/token"}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			dsi, err := newDatasourceInstance(context.TODO(), backend.DataSourceInstanceSettings{
				URL:      "http://localhost:8080",
				JSONData: []byte(tt.jsonData),
			})

			// Assert
			require.EqualError(t, err, "OAuth2 client credentials need a token URL and a client ID")
			require.Nil(t, dsi)
		})
	}
}
