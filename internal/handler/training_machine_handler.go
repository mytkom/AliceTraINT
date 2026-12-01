package handler

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/mytkom/AliceTraINT/internal/db/models"
	"github.com/mytkom/AliceTraINT/internal/db/repository"
	"github.com/mytkom/AliceTraINT/internal/environment"
	"github.com/mytkom/AliceTraINT/internal/middleware"
	"github.com/mytkom/AliceTraINT/internal/service"
	"github.com/mytkom/AliceTraINT/internal/utils"
)

type TrainingMachineHandler struct {
	*environment.Env
	Service service.ITrainingMachineService
}

func NewTrainingMachineHandler(env *environment.Env, tmService service.ITrainingMachineService) *TrainingMachineHandler {
	return &TrainingMachineHandler{
		Env:     env,
		Service: tmService,
	}
}

var machineListSortOptions = append([]taskListOption{{"activity", "Last activity"}}, taskListSortOptions...)

func machineListFilters(r *http.Request) (repository.TrainingMachineListQuery, url.Values) {
	values := r.URL.Query()
	params := url.Values{}
	query := repository.TrainingMachineListQuery{Name: strings.TrimSpace(values.Get("name")), Sort: "activity"}
	if query.Name != "" {
		params.Set("name", query.Name)
	}
	for _, option := range machineListSortOptions {
		if option.Value == values.Get("sort") {
			query.Sort = option.Value
			params.Set("sort", query.Sort)
			break
		}
	}
	if id, err := strconv.ParseUint(values.Get("owner"), 10, 32); err == nil {
		query.OwnerID = uint(id)
	}
	if !values.Has("owner") && utils.IsUserScoped(r) {
		if user, ok := middleware.GetLoggedUser(r); ok && user != nil {
			query.OwnerID = user.ID
		}
	}
	if query.OwnerID != 0 {
		params.Set("owner", strconv.FormatUint(uint64(query.OwnerID), 10))
	}
	return query, params
}

func (h *TrainingMachineHandler) Index(w http.ResponseWriter, r *http.Request) {
	type TemplateData struct {
		Title, Name, Sort, ListURL string
		SortOptions                []taskListOption
		OwnerSelect                searchableSelectData
	}

	query, params := machineListFilters(r)
	owners, err := h.Service.OwnerChoices("", query.OwnerID)
	if err != nil {
		handleServiceError(w, r, err)
		return
	}
	ownerSelect := searchableSelectData{
		ID: "machine-owner", Name: "owner", Label: "Created by", SearchLabel: "Search people",
		EmptyLabel: "Anyone", Selected: query.OwnerID, SearchURL: "/training-machines/filter-choices/owner",
	}
	listURL := url.URL{Path: "/training-machines/list", RawQuery: params.Encode()}
	w.Header().Set("Cache-Control", "no-store")
	err = h.ExecuteTemplate(w, "training-machines_index", TemplateData{
		Title: "Training Machines", Name: query.Name, Sort: query.Sort, ListURL: listURL.String(),
		SortOptions: machineListSortOptions, OwnerSelect: ownerSelect.withChoices(owners),
	})

	if err != nil {
		writeError(w, r, http.StatusInternalServerError, "unexpected internal server error", err)
		return
	}
}

func (h *TrainingMachineHandler) List(w http.ResponseWriter, r *http.Request) {
	type TemplateData struct {
		TrainingMachines []models.TrainingMachine
		UserID           uint
	}

	user, ok := middleware.GetLoggedUser(r)
	if !ok || user == nil {
		writeError(w, r, http.StatusUnauthorized, errMsgUserUnauthorized, nil)
		return
	}

	query, _ := machineListFilters(r)
	trainingMachines, err := h.Service.List(query)
	if err != nil {
		handleServiceError(w, r, err)
		return
	}

	err = h.ExecuteTemplate(w, "training-machines_list", TemplateData{
		TrainingMachines: trainingMachines,
		UserID:           user.ID,
	})
	if err != nil {
		writeError(w, r, http.StatusInternalServerError, "unexpected internal server error", err)
	}
}

func (h *TrainingMachineHandler) OwnerChoices(w http.ResponseWriter, r *http.Request) {
	owners, err := h.Service.OwnerChoices(strings.TrimSpace(r.URL.Query().Get("q")), 0)
	if err != nil {
		handleServiceError(w, r, err)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(owners); err != nil {
		writeError(w, r, http.StatusInternalServerError, "unexpected internal server error", err)
	}
}

func (h *TrainingMachineHandler) Show(w http.ResponseWriter, r *http.Request) {
	type TemplateData struct {
		Title           string
		TrainingMachine models.TrainingMachine
	}

	idStr := r.PathValue("id")
	id, err := strconv.ParseUint(idStr, 10, 32)
	if err != nil {
		writeError(w, r, http.StatusUnprocessableEntity, "invalid training machine id", err)
		return
	}

	trainingMachine, err := h.Service.GetByID(uint(id))
	if err != nil {
		handleServiceError(w, r, err)
		return
	}

	err = h.ExecuteTemplate(w, "training-machines_show", TemplateData{
		Title:           "Training Machine",
		TrainingMachine: *trainingMachine,
	})

	if err != nil {
		writeError(w, r, http.StatusInternalServerError, "unexpected internal server error", err)
	}
}

func (h *TrainingMachineHandler) New(w http.ResponseWriter, r *http.Request) {
	type TemplateData struct {
		Title string
	}

	err := h.ExecuteTemplate(w, "training-machines_new", TemplateData{
		Title: "Register New Training Machine!",
	})
	if err != nil {
		writeError(w, r, http.StatusInternalServerError, "unexpected internal server error", err)
		return
	}
}

func (h *TrainingMachineHandler) Create(w http.ResponseWriter, r *http.Request) {
	type TemplateData struct {
		ID        uint
		SecretKey string
	}

	var trainingMachine models.TrainingMachine
	err := json.NewDecoder(r.Body).Decode(&trainingMachine)
	if err != nil {
		writeError(w, r, http.StatusBadRequest, "invalid request payload", err)
		return
	}

	user, ok := middleware.GetLoggedUser(r)
	if !ok || user == nil {
		writeError(w, r, http.StatusUnauthorized, errMsgUserUnauthorized, nil)
		return
	}
	trainingMachine.UserId = user.ID

	secretKey, err := h.Service.Create(&trainingMachine)
	if err != nil {
		handleServiceError(w, r, err)
		return
	}

	err = h.ExecuteTemplate(w, "training-machines_show-secret", TemplateData{
		ID:        trainingMachine.ID,
		SecretKey: secretKey,
	})
	if err != nil {
		writeError(w, r, http.StatusInternalServerError, "unexpected internal server error", err)
		return
	}
}

func (h *TrainingMachineHandler) Delete(w http.ResponseWriter, r *http.Request) {
	trainingMachineId, err := strconv.ParseUint(r.PathValue("id"), 10, 32)

	if err != nil {
		writeError(w, r, http.StatusBadRequest, "invalid training machine id", err)
		return
	}

	user, ok := middleware.GetLoggedUser(r)
	if !ok || user == nil {
		writeError(w, r, http.StatusUnauthorized, errMsgUserUnauthorized, nil)
		return
	}

	err = h.Service.Delete(user.ID, uint(trainingMachineId))
	if err != nil {
		handleServiceError(w, r, err)
		return
	}

	w.WriteHeader(http.StatusOK)
}

func InitTrainingMachineRoutes(mux *http.ServeMux, env *environment.Env, hasher service.Hasher) {
	prefix := "training-machines"

	tmService := service.NewTrainingMachineService(env.RepositoryContext, hasher)
	tmh := NewTrainingMachineHandler(env, tmService)
	authMw := middleware.NewAuthMw(env.IAuthService, true)
	validateHtmxMw := middleware.NewValidateHTMXMw()
	blockHtmxMw := middleware.NewBlockHTMXMw()

	mux.Handle(fmt.Sprintf("GET /%s", prefix), middleware.Chain(
		http.HandlerFunc(tmh.Index),
		blockHtmxMw,
		authMw,
	))

	mux.Handle(fmt.Sprintf("GET /%s/{id}", prefix), middleware.Chain(
		http.HandlerFunc(tmh.Show),
		blockHtmxMw,
		authMw,
	))

	mux.Handle(fmt.Sprintf("GET /%s/list", prefix), middleware.Chain(
		http.HandlerFunc(tmh.List),
		validateHtmxMw,
		authMw,
	))

	mux.Handle(fmt.Sprintf("GET /%s/filter-choices/owner", prefix), middleware.Chain(
		http.HandlerFunc(tmh.OwnerChoices),
		authMw,
	))

	mux.Handle(fmt.Sprintf("GET /%s/new", prefix), middleware.Chain(
		http.HandlerFunc(tmh.New),
		blockHtmxMw,
		authMw,
	))

	mux.Handle(fmt.Sprintf("POST /%s", prefix), middleware.Chain(
		http.HandlerFunc(tmh.Create),
		validateHtmxMw,
		authMw,
	))

	mux.Handle(fmt.Sprintf("DELETE /%s/{id}", prefix), middleware.Chain(
		http.HandlerFunc(tmh.Delete),
		validateHtmxMw,
		authMw,
	))
}
