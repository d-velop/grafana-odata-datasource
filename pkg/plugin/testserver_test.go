package plugin

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"
)

func GetOC(t *testing.T, hp string, h func(w http.ResponseWriter, r *http.Request)) ODataClient {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if hp == "*" || strings.TrimSpace(r.URL.Path) == hp {
			h(w, r)
			return
		}
		http.NotFoundHandler().ServeHTTP(w, r)
	}))
	t.Cleanup(server.Close)

	return &ODataClientImpl{
		httpClient: &http.Client{
			Timeout: 1 * time.Second,
		},
		baseUrl: server.URL,
	}
}

func breaksOff(body string) func(w http.ResponseWriter, r *http.Request) {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Length", strconv.Itoa(len(body)+100))
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(body))
	}
}

func unreachableServiceUrl() string {
	server := httptest.NewServer(http.NotFoundHandler())
	server.Close()
	return server.URL
}
