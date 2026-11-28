package handler

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/mytkom/AliceTraINT/internal/db/models"
	"github.com/mytkom/AliceTraINT/internal/db/repository"
	"github.com/mytkom/AliceTraINT/internal/environment"
	"github.com/mytkom/AliceTraINT/internal/jalien"
	"github.com/mytkom/AliceTraINT/internal/middleware"
	"github.com/mytkom/AliceTraINT/internal/service"
	"github.com/mytkom/AliceTraINT/internal/utils"
)

type TrainingDatasetHandler struct {
	*environment.Env
	Service service.ITrainingDatasetService
}

func NewTrainingDatasetHandler(env *environment.Env, service service.ITrainingDatasetService) *TrainingDatasetHandler {
	return &TrainingDatasetHandler{
		Env:     env,
		Service: service,
	}
}

func datasetPageNumber(value string, size int) int {
	if page, err := strconv.Atoi(value); err == nil && page > 1 && page <= int(^uint(0)>>1)/size {
		return page
	}
	return 1
}

func datasetListFilters(r *http.Request) (repository.TrainingDatasetListQuery, url.Values) {
	values := r.URL.Query()
	params := url.Values{}
	for _, key := range []string{"name", "period", "from", "to"} {
		if value := strings.TrimSpace(values.Get(key)); value != "" {
			params.Set(key, value)
		}
	}
	query := repository.TrainingDatasetListQuery{
		Name: params.Get("name"), Period: params.Get("period"), Sort: "newest",
		Page: datasetPageNumber(values.Get("page"), repository.TrainingDatasetPageSize),
	}
	for _, option := range taskListSortOptions {
		if option.Value == values.Get("sort") {
			query.Sort = option.Value
			params.Set("sort", query.Sort)
			break
		}
	}
	if run, err := strconv.ParseUint(strings.TrimSpace(values.Get("run")), 10, 64); err == nil {
		query.Run = strconv.FormatUint(run, 10)
		params.Set("run", query.Run)
	}
	if id, err := strconv.ParseUint(values.Get("owner"), 10, 32); err == nil {
		query.OwnerID = uint(id)
	}
	// Older links scope the list to the signed-in user.
	if !values.Has("owner") && utils.IsUserScoped(r) {
		if user, ok := middleware.GetLoggedUser(r); ok && user != nil {
			query.OwnerID = user.ID
		}
	}
	if query.OwnerID != 0 {
		params.Set("owner", strconv.FormatUint(uint64(query.OwnerID), 10))
	}
	if query.Page > 1 {
		params.Set("page", strconv.Itoa(query.Page))
	}
	query.CreatedFrom = parseTaskListDate(params, "from")
	query.CreatedBefore = parseTaskListDate(params, "to")
	return query, params
}

type datasetPager struct {
	Page                         int
	Label, First, Previous, Next string
}

func datasetPageLinks(path string, params url.Values, page int, hasRows, hasNext bool, label string) datasetPager {
	pageURL := func(number int) string {
		if number == 1 {
			params.Del("page")
		} else {
			params.Set("page", strconv.Itoa(number))
		}
		link := url.URL{Path: path, RawQuery: params.Encode()}
		return link.String()
	}
	pager := datasetPager{Page: page, Label: label}
	if page > 1 {
		pager.First = pageURL(1)
		if hasRows {
			pager.Previous = pageURL(page - 1)
		}
	}
	if hasNext {
		pager.Next = pageURL(page + 1)
	}
	return pager
}

func (h *TrainingDatasetHandler) Index(w http.ResponseWriter, r *http.Request) {
	type TemplateData struct {
		Title       string
		Params      url.Values
		ListURL     string
		Sort        string
		SortOptions []taskListOption
		OwnerSelect searchableSelectData
	}

	query, params := datasetListFilters(r)
	owners, err := h.Service.OwnerChoices("", query.OwnerID)
	if err != nil {
		handleServiceError(w, r, err)
		return
	}
	ownerSelect := searchableSelectData{
		ID: "dataset-owner", Name: "owner", Label: "Created by", SearchLabel: "Search people",
		EmptyLabel: "Anyone", Selected: query.OwnerID, SearchURL: "/training-datasets/filter-choices/owner",
	}
	listURL := url.URL{Path: "/training-datasets/list", RawQuery: params.Encode()}
	err = h.ExecuteTemplate(w, "training-datasets_index", TemplateData{
		Title: "Training Datasets", Params: params, ListURL: listURL.String(),
		Sort: query.Sort, SortOptions: taskListSortOptions, OwnerSelect: ownerSelect.withChoices(owners),
	})
	if err != nil {
		writeError(w, r, http.StatusInternalServerError, "unexpected internal server error", err)
		return
	}
}

func (h *TrainingDatasetHandler) List(w http.ResponseWriter, r *http.Request) {
	type TemplateData struct {
		TrainingDatasets []repository.TrainingDatasetListItem
		UserID           uint
		Pager            datasetPager
	}

	user, ok := middleware.GetLoggedUser(r)
	if !ok || user == nil {
		writeError(w, r, http.StatusUnauthorized, errMsgUserUnauthorized, nil)
		return
	}

	query, params := datasetListFilters(r)
	page, err := h.Service.List(query)
	if err != nil {
		handleServiceError(w, r, err)
		return
	}

	err = h.ExecuteTemplate(w, "training-datasets_list", TemplateData{
		TrainingDatasets: page.Datasets, UserID: user.ID,
		Pager: datasetPageLinks("/training-datasets", params, query.Page, len(page.Datasets) > 0, page.HasNext, "Training dataset pages"),
	})
	if err != nil {
		writeError(w, r, http.StatusInternalServerError, "unexpected internal server error", err)
		return
	}
}

func (h *TrainingDatasetHandler) OwnerChoices(w http.ResponseWriter, r *http.Request) {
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

func (h *TrainingDatasetHandler) Show(w http.ResponseWriter, r *http.Request) {
	type TemplateData struct {
		Title           string
		TrainingDataset models.TrainingDataset
		Periods         []jalien.AODPeriodSummary
		Pager           datasetPager
	}

	idStr := r.PathValue("id")
	id, err := strconv.ParseUint(idStr, 10, 32)
	if err != nil {
		writeError(w, r, http.StatusUnprocessableEntity, "invalid training dataset id", err)
		return
	}

	page := datasetPageNumber(r.URL.Query().Get("page"), repository.TrainingDatasetRunPageSize)
	details, err := h.Service.Details(uint(id), page)
	if err != nil {
		handleServiceError(w, r, err)
		return
	}

	err = h.ExecuteTemplate(w, "training-datasets_show", TemplateData{
		Title:           "Training Datasets",
		TrainingDataset: details.Dataset,
		Periods:         details.Periods,
		Pager:           datasetPageLinks(r.URL.Path, url.Values{}, page, len(details.Periods) > 0, details.HasNext, "Dataset run pages"),
	})
	if err != nil {
		writeError(w, r, http.StatusInternalServerError, "unexpected internal server error", err)
	}
}

func (h *TrainingDatasetHandler) New(w http.ResponseWriter, r *http.Request) {
	type TemplateData struct {
		Title string
	}

	err := h.ExecuteTemplate(w, "training-datasets_new", TemplateData{
		Title: "Create New Training Dataset!",
	})
	if err != nil {
		writeError(w, r, http.StatusInternalServerError, "unexpected internal server error", err)
		return
	}
}

func (h *TrainingDatasetHandler) Create(w http.ResponseWriter, r *http.Request) {
	var trainingDataset models.TrainingDataset
	err := json.NewDecoder(r.Body).Decode(&trainingDataset)
	if err != nil {
		writeError(w, r, http.StatusBadRequest, "invalid request payload", err)
		return
	}

	user, ok := middleware.GetLoggedUser(r)
	if !ok || user == nil {
		writeError(w, r, http.StatusUnauthorized, errMsgUserUnauthorized, nil)
		return
	}
	trainingDataset.UserId = user.ID

	err = h.Service.Create(&trainingDataset)
	if err != nil {
		handleServiceError(w, r, err)
		return
	}

	utils.HTMXRedirect(w, "/training-datasets")
	w.WriteHeader(http.StatusCreated)
}

func (h *TrainingDatasetHandler) Delete(w http.ResponseWriter, r *http.Request) {
	trainingDatasetId, err := strconv.ParseUint(r.PathValue("id"), 10, 32)

	if err != nil {
		writeError(w, r, http.StatusBadRequest, "invalid training dataset id", err)
		return
	}

	user, ok := middleware.GetLoggedUser(r)
	if !ok || user == nil {
		writeError(w, r, http.StatusUnauthorized, errMsgUserUnauthorized, nil)
		return
	}

	err = h.Service.Delete(user.ID, uint(trainingDatasetId))
	if err != nil {
		handleServiceError(w, r, err)
		return
	}

	w.Header().Set("HX-Refresh", "true")
	w.WriteHeader(http.StatusOK)
}

func (h *TrainingDatasetHandler) ExploreDirectory(w http.ResponseWriter, r *http.Request) {
	type TemplateData struct {
		Path      string
		Subdirs   []jalien.Dir
		AODFiles  []jalien.AODFile
		ParentDir string
	}

	path := r.URL.Query().Get("path")
	dirContents, parentDir, err := h.Service.ExploreDirectory(path)
	if err != nil {
		handleServiceError(w, r, err)
		return
	}

	err = h.ExecuteTemplate(w, "training-datasets_tree-browser", TemplateData{
		Path:      path,
		AODFiles:  dirContents.AODFiles,
		Subdirs:   dirContents.Subdirs,
		ParentDir: parentDir,
	})
	if err != nil {
		writeError(w, r, http.StatusInternalServerError, "unexpected internal server error", err)
		return
	}
}

func (h *TrainingDatasetHandler) FindAods(w http.ResponseWriter, r *http.Request) {
	type TemplateData struct {
		AODFiles []jalien.AODFile
	}

	path := r.URL.Query().Get("path")
	aods, err := h.Service.FindAods(path)
	if err != nil {
		handleServiceError(w, r, err)
		return
	}

	err = h.ExecuteTemplate(w, "training-datasets_file-list", TemplateData{
		AODFiles: aods,
	})
	if err != nil {
		writeError(w, r, http.StatusInternalServerError, "unexpected internal server error", err)
		return
	}
}

func (h *TrainingDatasetHandler) SelectRandomAods(w http.ResponseWriter, r *http.Request) {
	type TemplateData struct {
		AODFiles []jalien.AODFile
	}

	path := r.URL.Query().Get("path")

	runCountStr := r.URL.Query().Get("runCount")
	if runCountStr == "" {
		runCountStr = "10"
	}
	runCount, err := strconv.Atoi(runCountStr)
	if err != nil {
		writeError(w, r, http.StatusUnprocessableEntity, "invalid runCount", err)
		return
	}

	filesPerRunStr := r.URL.Query().Get("filesPerRun")
	if filesPerRunStr == "" {
		filesPerRunStr = "5"
	}
	filesPerRun, err := strconv.Atoi(filesPerRunStr)
	if err != nil {
		writeError(w, r, http.StatusUnprocessableEntity, "invalid filesPerRun", err)
		return
	}

	minSizeMBStr := r.URL.Query().Get("minFileSizeMB")
	if minSizeMBStr == "" {
		minSizeMBStr = "2048"
	}
	minSizeMB, err := strconv.ParseFloat(minSizeMBStr, 64)
	if err != nil {
		writeError(w, r, http.StatusUnprocessableEntity, "invalid minFileSizeMB", err)
		return
	}
	minSizeBytes := uint64(minSizeMB * 1024 * 1024)

	aods, err := h.Service.SelectRandomAODSubset(path, runCount, filesPerRun, minSizeBytes)
	if err != nil {
		handleServiceError(w, r, err)
		return
	}

	err = h.ExecuteTemplate(w, "training-datasets_selected-files", TemplateData{
		AODFiles: aods,
	})
	if err != nil {
		writeError(w, r, http.StatusInternalServerError, "unexpected internal server error", err)
		return
	}
}

func InitTrainingDatasetRoutes(mux *http.ServeMux, env *environment.Env, jalien service.IJAliEnService, ccdbService service.ICCDBService, monalisaService service.IMonalisaService, routeCache *utils.Cache) {
	prefix := "training-datasets"

	tjh := &TrainingDatasetHandler{
		Env:     env,
		Service: service.NewTrainingDatasetService(env.RepositoryContext, jalien, ccdbService, monalisaService),
	}

	cache := routeCache
	if cache == nil {
		cache = utils.NewCache(time.Duration(tjh.JalienCacheMinutes) * time.Minute)
	}

	authMw := middleware.NewAuthMw(tjh.IAuthService, true)
	cacheMw := middleware.NewCacheMw(cache)
	validateHtmxMw := middleware.NewValidateHTMXMw()
	blockHtmxMw := middleware.NewBlockHTMXMw()

	mux.Handle(fmt.Sprintf("GET /%s", prefix), middleware.Chain(
		http.HandlerFunc(tjh.Index),
		blockHtmxMw,
		authMw,
	))

	mux.Handle(fmt.Sprintf("GET /%s/{id}", prefix), middleware.Chain(
		http.HandlerFunc(tjh.Show),
		blockHtmxMw,
		authMw,
	))

	mux.Handle(fmt.Sprintf("GET /%s/list", prefix), middleware.Chain(
		http.HandlerFunc(tjh.List),
		validateHtmxMw,
		authMw,
	))

	mux.Handle(fmt.Sprintf("GET /%s/filter-choices/owner", prefix), middleware.Chain(
		http.HandlerFunc(tjh.OwnerChoices),
		authMw,
	))

	mux.Handle(fmt.Sprintf("GET /%s/new", prefix), middleware.Chain(
		http.HandlerFunc(tjh.New),
		blockHtmxMw,
		authMw,
	))

	mux.Handle(fmt.Sprintf("DELETE /%s/{id}", prefix), middleware.Chain(
		http.HandlerFunc(tjh.Delete),
		validateHtmxMw,
		authMw,
	))

	mux.Handle(fmt.Sprintf("POST /%s", prefix), middleware.Chain(
		http.HandlerFunc(tjh.Create),
		validateHtmxMw,
		authMw,
	))

	mux.Handle(fmt.Sprintf("GET /%s/explore-directory", prefix), middleware.Chain(
		http.HandlerFunc(tjh.ExploreDirectory),
		cacheMw,
		validateHtmxMw,
		authMw,
	))

	mux.Handle(fmt.Sprintf("GET /%s/find-aods", prefix), middleware.Chain(
		http.HandlerFunc(tjh.FindAods),
		cacheMw,
		validateHtmxMw,
		authMw,
	))

	mux.Handle(fmt.Sprintf("GET /%s/select-random-aods", prefix), middleware.Chain(
		http.HandlerFunc(tjh.SelectRandomAods),
		validateHtmxMw,
		authMw,
	))
}
