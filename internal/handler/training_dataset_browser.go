package handler

import (
	"cmp"
	"crypto/rand"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/mytkom/AliceTraINT/internal/jalien"
	"github.com/mytkom/AliceTraINT/internal/middleware"
	"github.com/mytkom/AliceTraINT/internal/utils"
)

const (
	datasetBrowserPageSize = 50
	datasetDraftPageSize   = 25
	datasetBrowserExpired  = "This draft is unavailable or has expired."
)

type datasetBrowserDrafts struct {
	mu    sync.Mutex
	items map[string]*datasetBrowserDraft
	ttl   time.Duration
}

type datasetBrowserDraft struct {
	mu        sync.Mutex
	owner     uint
	timer     *time.Timer
	expiresAt time.Time // guarded by datasetBrowserDrafts.mu
	editedAt  time.Time // guarded by datasetBrowserDrafts.mu
	path      string
	available []jalien.AODFile
	selected  map[string]jalien.AODFile
}

func newDatasetBrowserDrafts(ttl time.Duration) *datasetBrowserDrafts {
	return &datasetBrowserDrafts{items: make(map[string]*datasetBrowserDraft), ttl: ttl}
}

func (d *datasetBrowserDrafts) start(owner uint) (string, *datasetBrowserDraft) {
	d.mu.Lock()
	defer d.mu.Unlock()

	id := rand.Text()
	now := time.Now()
	draft := &datasetBrowserDraft{
		owner: owner, expiresAt: now.Add(d.ttl), editedAt: now,
		selected: make(map[string]jalien.AODFile),
	}
	draft.timer = time.AfterFunc(d.ttl, func() {
		d.mu.Lock()
		defer d.mu.Unlock()
		if d.items[id] == draft && !time.Now().Before(draft.expiresAt) {
			delete(d.items, id)
		}
	})
	d.items[id] = draft
	return id, draft
}

func (d *datasetBrowserDrafts) get(id string, owner uint, edited bool) *datasetBrowserDraft {
	d.mu.Lock()
	defer d.mu.Unlock()

	draft := d.items[id]
	now := time.Now()
	if draft == nil || draft.owner != owner || !now.Before(draft.expiresAt) {
		return nil
	}
	if edited {
		draft.editedAt = now
	}
	draft.expiresAt = now.Add(d.ttl)
	draft.timer.Reset(d.ttl)
	return draft
}

func (d *datasetBrowserDrafts) remove(id string, owner uint) {
	d.mu.Lock()
	defer d.mu.Unlock()

	if draft := d.items[id]; draft != nil && draft.owner == owner {
		draft.timer.Stop()
		delete(d.items, id)
	}
}

type datasetDraftSummary struct {
	ID       string    `json:"id"`
	EditedAt time.Time `json:"editedAt"`
}

func (d *datasetBrowserDrafts) list(owner uint, page int) ([]datasetDraftSummary, bool) {
	d.mu.Lock()
	now := time.Now()
	drafts := []datasetDraftSummary{}
	for id, draft := range d.items {
		if draft.owner == owner && now.Before(draft.expiresAt) {
			drafts = append(drafts, datasetDraftSummary{ID: id, EditedAt: draft.editedAt.UTC()})
		}
	}
	d.mu.Unlock()

	slices.SortFunc(drafts, func(a, b datasetDraftSummary) int {
		if order := b.EditedAt.Compare(a.EditedAt); order != 0 {
			return order
		}
		return cmp.Compare(a.ID, b.ID)
	})
	start := min(len(drafts), (page-1)*datasetDraftPageSize)
	end := min(len(drafts), start+datasetDraftPageSize)
	return drafts[start:end], end < len(drafts)
}

func compareAODPaths(a, b jalien.AODFile) int {
	return cmp.Compare(a.Path, b.Path)
}

func (d *datasetBrowserDraft) selectedFiles() []jalien.AODFile {
	files := make([]jalien.AODFile, 0, len(d.selected))
	for _, file := range d.selected {
		files = append(files, file)
	}
	slices.SortFunc(files, compareAODPaths)
	return files
}

type datasetBrowserPage struct {
	Files  []jalien.AODFile `json:"files"`
	Count  int              `json:"count"`
	Size   string           `json:"size"`
	Number int              `json:"number"`
	Pages  int              `json:"pages"`
}

func (d *datasetBrowserDraft) page(files []jalien.AODFile, number int, excludeSelected bool) datasetBrowserPage {
	count, size := 0, uint64(0)
	for _, file := range files {
		if _, selected := d.selected[file.Path]; excludeSelected && selected {
			continue
		}
		count++
		size += file.Size
	}
	pages := max(1, (count+datasetBrowserPageSize-1)/datasetBrowserPageSize)
	number = min(pages, number)
	offset := (number - 1) * datasetBrowserPageSize
	rows := make([]jalien.AODFile, 0, min(count, datasetBrowserPageSize))
	for _, file := range files {
		if _, selected := d.selected[file.Path]; excludeSelected && selected {
			continue
		}
		if offset > 0 {
			offset--
			continue
		}
		rows = append(rows, file)
		if len(rows) == datasetBrowserPageSize {
			break
		}
	}
	return datasetBrowserPage{Files: rows, Count: count, Size: utils.FormatSizePretty(size), Number: number, Pages: pages}
}

type datasetBrowserRequest struct {
	id            string
	owner         uint
	draft         *datasetBrowserDraft
	path          string
	availablePage int
	selectedPage  int
}

func (h *TrainingDatasetHandler) datasetBrowserRequest(w http.ResponseWriter, r *http.Request) (datasetBrowserRequest, bool) {
	user, ok := middleware.GetLoggedUser(r)
	if !ok || user == nil {
		writeError(w, r, http.StatusUnauthorized, errMsgUserUnauthorized, nil)
		return datasetBrowserRequest{}, false
	}
	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	if err := r.ParseForm(); err != nil {
		writeError(w, r, http.StatusBadRequest, "invalid file browser request", err)
		return datasetBrowserRequest{}, false
	}
	params := datasetBrowserRequest{
		id: r.PathValue("id"), owner: user.ID, path: strings.TrimSpace(r.Form.Get("path")),
		availablePage: datasetPageNumber(r.Form.Get("availablePage"), datasetBrowserPageSize),
		selectedPage:  datasetPageNumber(r.Form.Get("selectedPage"), datasetBrowserPageSize),
	}
	if params.id != "" {
		params.draft = h.browser.get(params.id, params.owner, false)
		if params.draft == nil {
			writeError(w, r, http.StatusNotFound, datasetBrowserExpired, nil)
			return datasetBrowserRequest{}, false
		}
	}
	return params, true
}

func (params *datasetBrowserRequest) replaceSearch(w http.ResponseWriter, r *http.Request, drafts *datasetBrowserDrafts, aods, selected []jalien.AODFile) {
	created := params.draft == nil
	if created {
		params.id, params.draft = drafts.start(params.owner)
	}
	draft := params.draft
	draft.mu.Lock()
	defer draft.mu.Unlock()
	if drafts.get(params.id, params.owner, true) == nil {
		writeError(w, r, http.StatusNotFound, datasetBrowserExpired, nil)
		return
	}

	draft.path = params.path
	draft.available = slices.Clone(aods)
	slices.SortStableFunc(draft.available, compareAODPaths)
	draft.available = slices.CompactFunc(draft.available, func(a, b jalien.AODFile) bool { return a.Path == b.Path })
	params.availablePage = 1
	if selected != nil {
		draft.selected = make(map[string]jalien.AODFile, len(selected))
		for _, file := range selected {
			draft.selected[file.Path] = file
		}
		params.selectedPage = 1
	}
	if created {
		w.Header().Set("Location", "/training-datasets/drafts/"+params.id)
		params.respond(w, http.StatusCreated)
		return
	}
	params.respond(w, http.StatusOK)
}

func (params datasetBrowserRequest) respond(w http.ResponseWriter, status int) {
	draft := params.draft
	response := struct {
		Draft     string             `json:"draft"`
		Path      string             `json:"path"`
		Available datasetBrowserPage `json:"available"`
		Selected  datasetBrowserPage `json:"selected"`
	}{
		Draft: params.id, Path: draft.path,
		Available: draft.page(draft.available, params.availablePage, true),
		Selected:  draft.page(draft.selectedFiles(), params.selectedPage, false),
	}
	writeDatasetDraftJSON(w, status, response)
}

func writeDatasetDraftJSON(w http.ResponseWriter, status int, response any) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(response)
}

func (h *TrainingDatasetHandler) ListDrafts(w http.ResponseWriter, r *http.Request) {
	user, ok := middleware.GetLoggedUser(r)
	if !ok || user == nil {
		writeError(w, r, http.StatusUnauthorized, errMsgUserUnauthorized, nil)
		return
	}
	page := datasetPageNumber(r.URL.Query().Get("page"), datasetDraftPageSize)
	drafts, hasNext := h.browser.list(user.ID, page)
	writeDatasetDraftJSON(w, http.StatusOK, struct {
		Drafts  []datasetDraftSummary `json:"drafts"`
		Page    int                   `json:"page"`
		HasNext bool                  `json:"hasNext"`
	}{drafts, page, hasNext})
}

func (h *TrainingDatasetHandler) GetDraft(w http.ResponseWriter, r *http.Request) {
	params, ok := h.datasetBrowserRequest(w, r)
	if !ok {
		return
	}
	params.draft.mu.Lock()
	defer params.draft.mu.Unlock()
	if h.browser.get(params.id, params.owner, false) == nil {
		writeError(w, r, http.StatusNotFound, datasetBrowserExpired, nil)
		return
	}
	params.respond(w, http.StatusOK)
}

func (h *TrainingDatasetHandler) UpdateDraftSelection(w http.ResponseWriter, r *http.Request) {
	params, ok := h.datasetBrowserRequest(w, r)
	if !ok {
		return
	}
	var change struct {
		Action string `json:"action"`
		File   string `json:"file"`
	}
	if err := json.NewDecoder(r.Body).Decode(&change); err != nil {
		writeError(w, r, http.StatusBadRequest, "invalid selection change", err)
		return
	}
	draft := params.draft
	draft.mu.Lock()
	defer draft.mu.Unlock()
	var file jalien.AODFile
	switch change.Action {
	case "select":
		index, found := slices.BinarySearchFunc(draft.available, change.File, func(file jalien.AODFile, path string) int {
			return cmp.Compare(file.Path, path)
		})
		if !found {
			writeError(w, r, http.StatusUnprocessableEntity, "This file is outside the current search.", nil)
			return
		}
		file = draft.available[index]
	case "remove":
	default:
		writeError(w, r, http.StatusBadRequest, "invalid selection action", nil)
		return
	}
	if h.browser.get(params.id, params.owner, true) == nil {
		writeError(w, r, http.StatusNotFound, datasetBrowserExpired, nil)
		return
	}
	if change.Action == "select" {
		draft.selected[change.File] = file
	} else {
		delete(draft.selected, change.File)
	}
	params.respond(w, http.StatusOK)
}
