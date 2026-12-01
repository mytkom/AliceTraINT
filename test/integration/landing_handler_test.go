package integration_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLandingHandler_UnknownPageIsNotFound(t *testing.T) {
	ut, cleanup := setupIntegrationTest(t)
	defer cleanup()

	req, err := http.NewRequest("GET", "/no-such-page", nil)
	require.NoError(t, err)
	rr := httptest.NewRecorder()
	ut.Router.ServeHTTP(rr, req)

	assert.Equal(t, http.StatusNotFound, rr.Code)
	assert.Contains(t, rr.Body.String(), "<h1>Page not found</h1>")
	assert.Contains(t, rr.Body.String(), `class="app-header"`)
}
