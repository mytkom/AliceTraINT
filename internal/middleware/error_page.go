package middleware

import (
	"bytes"
	"net/http"
	"strings"
)

// ErrorPageRenderer writes a full error page for a status and public message.
type ErrorPageRenderer func(w http.ResponseWriter, r *http.Request, status int, message string)

// NewErrorPageMw turns the plain-text errors of full pages opened in a
// browser into rendered pages. HTMX, JSON and API clients keep plain text.
func NewErrorPageMw(render ErrorPageRenderer) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodGet || !strings.Contains(r.Header.Get("Accept"), "text/html") {
				next.ServeHTTP(w, r)
				return
			}
			capture := &errorPageWriter{ResponseWriter: w}
			next.ServeHTTP(capture, r)
			if capture.status != 0 {
				w.Header().Del("Content-Type")
				w.Header().Del("X-Content-Type-Options")
				render(w, r, capture.status, strings.TrimSpace(capture.body.String()))
			}
		})
	}
}

// errorPageWriter holds back a plain-text error response so it can be replaced.
type errorPageWriter struct {
	http.ResponseWriter
	status  int
	started bool
	body    bytes.Buffer
}

func (w *errorPageWriter) WriteHeader(status int) {
	if !w.started && status >= http.StatusBadRequest && strings.HasPrefix(w.Header().Get("Content-Type"), "text/plain") {
		w.status = status
		return
	}
	w.started = true
	w.ResponseWriter.WriteHeader(status)
}

func (w *errorPageWriter) Write(b []byte) (int, error) {
	if w.status != 0 {
		return w.body.Write(b)
	}
	w.started = true
	return w.ResponseWriter.Write(b)
}
