package handler

import (
	"log"
	"net/http"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/mytkom/AliceTraINT/internal/auth"
	"github.com/mytkom/AliceTraINT/internal/environment"
	"github.com/mytkom/AliceTraINT/internal/middleware"
)

type errorPageData struct {
	Title, Heading, Message, LinkURL, LinkLabel string
	SignedIn                                    bool
}

var errorPageSections = []struct{ path, item, list string }{
	{"/training-tasks", "Training task", "training tasks"},
	{"/training-datasets", "Training dataset", "training datasets"},
	{"/training-machines", "Training machine", "training machines"},
	{"/docs", "Docs page", "the docs"},
}

var errorPageHeadings = map[int]string{
	http.StatusBadRequest:          "Invalid address",
	http.StatusUnprocessableEntity: "Invalid address",
	http.StatusForbidden:           "Not allowed",
	http.StatusServiceUnavailable:  "Service unavailable",
}

// errorPage renders an error of a full page inside the app shell, with a link
// back to the list the page belongs to.
func errorPage(env *environment.Env) middleware.ErrorPageRenderer {
	return func(w http.ResponseWriter, r *http.Request, status int, message string) {
		data := errorPageData{Heading: "Something went wrong", LinkURL: "/", LinkLabel: "Go to the home page"}
		if heading, ok := errorPageHeadings[status]; ok {
			data.Heading = heading
		}
		if first, size := utf8.DecodeRuneInString(message); size > 0 {
			data.Message = string(unicode.ToUpper(first)) + message[size:]
		}
		if status == http.StatusNotFound {
			data.Heading = "Page not found"
			data.Message = "The address may be mistyped, or the page may have moved or been removed."
		}
		for _, section := range errorPageSections {
			if r.URL.Path == section.path || strings.HasPrefix(r.URL.Path, section.path+"/") {
				data.LinkURL, data.LinkLabel = section.path, "Back to "+section.list
				if status == http.StatusNotFound {
					data.Heading = section.item + " not found"
				}
				break
			}
		}
		data.Title = data.Heading
		data.SignedIn = signedIn(env, w, r)

		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(status)
		if err := env.ExecuteTemplate(w, "error-page", data); err != nil {
			log.Printf("render error page for %s: %v", r.URL.Path, err)
		}
	}
}

// signedIn reports whether the request belongs to a signed-in user, also on
// public pages. Visitors without a session cookie do not get a new session.
func signedIn(env *environment.Env, w http.ResponseWriter, r *http.Request) bool {
	if user, ok := middleware.GetLoggedUser(r); ok && user != nil {
		return true
	}
	if _, err := r.Cookie(auth.SessionCookieName); err != nil {
		return false
	}
	user, err := env.GetAuthorizedUser(w, r)
	return err == nil && user != nil
}
