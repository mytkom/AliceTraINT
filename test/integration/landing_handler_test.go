package integration_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/mytkom/AliceTraINT/internal/db/models"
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
	// Signed-out visitors see the public navigation and get no session.
	assert.Contains(t, rr.Body.String(), `href="/login">Sign in</a>`)
	assert.NotContains(t, rr.Body.String(), `href="/training-tasks"`)
	assert.Empty(t, rr.Header().Values("Set-Cookie"))

	user := &models.User{CernPersonId: "1", Username: "user1"}
	require.NoError(t, ut.User.Create(user))
	req, err = http.NewRequest("GET", "/no-such-page", nil)
	require.NoError(t, err)
	rr = addSessionCookie(t, ut.Auth, req, user.ID)
	ut.Router.ServeHTTP(rr, req)
	assert.Equal(t, http.StatusNotFound, rr.Code)
	assert.Contains(t, rr.Body.String(), `href="/training-tasks"`)
	assert.NotContains(t, rr.Body.String(), "Sign in")
}

func TestErrorPage_BrowserPagesUseTheShell(t *testing.T) {
	ut, cleanup := setupIntegrationTest(t)
	defer cleanup()

	user := &models.User{CernPersonId: "1", Username: "user1"}
	require.NoError(t, ut.User.Create(user))
	request := func(path, accept string) *httptest.ResponseRecorder {
		t.Helper()
		req, err := http.NewRequest("GET", path, nil)
		require.NoError(t, err)
		if accept != "" {
			req.Header.Set("Accept", accept)
		}
		rr := addSessionCookie(t, ut.Auth, req, user.ID)
		ut.Router.ServeHTTP(rr, req)
		return rr
	}

	page := request("/training-tasks/999", "text/html,application/xhtml+xml")
	assert.Equal(t, http.StatusNotFound, page.Code)
	assert.Contains(t, page.Header().Get("Content-Type"), "text/html")
	assert.Contains(t, page.Body.String(), "<h1>Training task not found</h1>")
	assert.Contains(t, page.Body.String(), `<a class="task-list-create" href="/training-tasks">Back to training tasks</a>`)

	invalid := request("/training-machines/abc", "text/html")
	assert.Equal(t, http.StatusUnprocessableEntity, invalid.Code)
	assert.Contains(t, invalid.Body.String(), "<h1>Invalid address</h1>")
	assert.Contains(t, invalid.Body.String(), "<p>Invalid training machine id</p>")

	// API clients and HTMX swaps keep the plain-text message.
	plain := request("/training-tasks/999", "")
	assert.Equal(t, http.StatusNotFound, plain.Code)
	assert.Equal(t, "TrainingTask not found\n", plain.Body.String())
}
