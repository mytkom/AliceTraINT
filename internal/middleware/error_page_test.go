package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestErrorPageMw(t *testing.T) {
	render := func(w http.ResponseWriter, r *http.Request, status int, message string) {
		w.WriteHeader(status)
		_, _ = w.Write([]byte("page: " + message))
	}
	serve := func(handler http.HandlerFunc, method, accept string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, "/", nil)
		req.Header.Set("Accept", accept)
		rr := httptest.NewRecorder()
		NewErrorPageMw(render)(handler).ServeHTTP(rr, req)
		return rr
	}
	fail := func(w http.ResponseWriter, r *http.Request) { http.Error(w, "missing", http.StatusNotFound) }

	rr := serve(fail, http.MethodGet, "text/html")
	assert.Equal(t, http.StatusNotFound, rr.Code)
	assert.Equal(t, "page: missing", rr.Body.String())
	assert.Empty(t, rr.Header().Get("X-Content-Type-Options"))

	for _, rr := range []*httptest.ResponseRecorder{serve(fail, http.MethodGet, "application/json"), serve(fail, http.MethodPost, "text/html")} {
		assert.Equal(t, "missing\n", rr.Body.String())
	}

	// A response that already started is left alone.
	started := func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("partial"))
		http.Error(w, "late", http.StatusInternalServerError)
	}
	assert.Equal(t, "partiallate\n", serve(started, http.MethodGet, "text/html").Body.String())
}
