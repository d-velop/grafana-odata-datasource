package plugin

import (
	"context"
	"net/http"
	"testing"

	"github.com/grafana/grafana-plugin-sdk-go/backend"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
)

func TestCheckHealth(t *testing.T) {
	im := managerMock{}
	ds := ODataSource{&im}

	is := ODataSourceInstance{GetOC(t, "/", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})}

	im.On("Get", context.TODO(), mock.Anything).Return(&is, nil)

	// Result
	result, err := ds.CheckHealth(context.TODO(), &backend.CheckHealthRequest{})
	assert.NoError(t, err)
	assert.Equal(t, result.Status, backend.HealthStatusOk)
}

func TestCheckHealthWithError(t *testing.T) {
	im := managerMock{}
	ds := ODataSource{&im}

	is := ODataSourceInstance{GetOC(t, "/not/found", nil)}

	im.On("Get", context.TODO(), mock.Anything).Return(&is, nil)

	// Result
	result, err := ds.CheckHealth(context.TODO(), &backend.CheckHealthRequest{})
	assert.NoError(t, err)
	assert.Equal(t, result.Status, backend.HealthStatusError)
}

func TestCheckHealthTimeout(t *testing.T) {
	im := managerMock{}
	ds := ODataSource{&im}

	is := ODataSourceInstance{GetOC(t, "/", func(w http.ResponseWriter, r *http.Request) {
		<-r.Context().Done()
	})}
	im.On("Get", context.TODO(), mock.Anything).Return(&is, nil)

	// Result
	result, err := ds.CheckHealth(context.TODO(), &backend.CheckHealthRequest{})
	assert.NoError(t, err)
	assert.Equal(t, result.Status, backend.HealthStatusError)
}

func TestCheckHealth_ReportsTheStatusCode(t *testing.T) {
	for status, expected := range map[int]string{
		http.StatusUnauthorized:        "Health check failed: the service returned status code 401, check the credentials",
		http.StatusForbidden:           "Health check failed: the service returned status code 403, check the credentials",
		http.StatusNotFound:            "Health check failed: the service returned status code 404, check the URL",
		http.StatusInternalServerError: "Health check failed: the service returned status code 500",
	} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			// Arrange
			im := managerMock{}
			ds := ODataSource{&im}
			client := GetOC(t, "*", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(status) })
			im.On("Get", context.TODO(), mock.Anything).Return(&ODataSourceInstance{client}, nil)

			// Act
			result, err := ds.CheckHealth(context.TODO(), &backend.CheckHealthRequest{})

			// Assert
			assert.NoError(t, err)
			assert.Equal(t, backend.HealthStatusError, result.Status)
			assert.Equal(t, expected, result.Message)
		})
	}
}
