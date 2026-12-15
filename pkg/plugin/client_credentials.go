package plugin

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/grafana/grafana-plugin-sdk-go/backend/httpclient"
	"golang.org/x/oauth2"
	"golang.org/x/oauth2/clientcredentials"
)

const clientSecretKey = "oauth2ClientSecret"

func clientCredentialsMiddleware(dsSettings DatasourceSettings, clientSecret string,
	clientOptions httpclient.Options) (httpclient.Middleware, error) {
	if dsSettings.OAuth2TokenURL == "" || dsSettings.OAuth2ClientID == "" {
		return nil, errors.New("OAuth2 client credentials need a token URL and a client ID")
	}
	tokenClient, err := httpclient.New(httpclient.Options{
		Timeouts:     clientOptions.Timeouts,
		TLS:          clientOptions.TLS,
		ProxyOptions: clientOptions.ProxyOptions,
	})
	if err != nil {
		return nil, err
	}
	config := clientcredentials.Config{
		ClientID:     dsSettings.OAuth2ClientID,
		ClientSecret: clientSecret,
		TokenURL:     dsSettings.OAuth2TokenURL,
		Scopes:       strings.Fields(dsSettings.OAuth2Scopes),
	}
	tokenSource := config.TokenSource(context.WithValue(context.Background(), oauth2.HTTPClient, tokenClient))

	return httpclient.NamedMiddlewareFunc("oauth2-client-credentials",
		func(_ httpclient.Options, next http.RoundTripper) http.RoundTripper {
			return httpclient.RoundTripperFunc(func(req *http.Request) (*http.Response, error) {
				token, err := tokenSource.Token()
				if err != nil {
					return nil, err
				}
				authorizedReq := req.Clone(req.Context())
				token.SetAuthHeader(authorizedReq)
				return next.RoundTrip(authorizedReq)
			})
		}), nil
}
