package handler

import (
	"net/http"

	"github.com/mytkom/AliceTraINT/internal/environment"
	"github.com/mytkom/AliceTraINT/internal/middleware"
)

type LandingHandler struct {
	*environment.Env
}

func (h *LandingHandler) Index(w http.ResponseWriter, r *http.Request) {
	type TemplateData struct {
		Title string
	}

	if r.URL.Path != "/" {
		errorPage(h.Env)(w, r, http.StatusNotFound, "")
		return
	}

	if signedIn(h.Env, w, r) {
		http.Redirect(w, r, "/training-datasets", http.StatusTemporaryRedirect)
		return
	}

	err := h.ExecuteTemplate(w, "landing", TemplateData{
		Title: "AliceTraINT",
	})
	if err != nil {
		writeError(w, r, http.StatusInternalServerError, "unexpected internal server error", err)
		return
	}
}

func InitLandingRoutes(mux *http.ServeMux, env *environment.Env) {
	lh := &LandingHandler{
		Env: env,
	}

	blockHtmxMw := middleware.NewBlockHTMXMw()
	errorPageMw := middleware.NewErrorPageMw(errorPage(env))

	mux.Handle("GET /", middleware.Chain(
		http.HandlerFunc(lh.Index),
		errorPageMw,
		blockHtmxMw,
	))
}
