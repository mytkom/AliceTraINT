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
	datasetBrowserIdleTime = time.Hour
	datasetBrowserExpired  = "This file selection expired. Reload the page to start again."
)

type datasetBrowserDrafts struct {
	mu        sync.Mutex
	items     map[string]*datasetBrowserDraft
	nextSweep time.Time
}

type datasetBrowserDraft struct {
	mu        sync.Mutex
	owner     uint
	lastUsed  time.Time // guarded by datasetBrowserDrafts.mu
	path      string
	available []jalien.AODFile
	selected  map[string]jalien.AODFile
}

func (d *datasetBrowserDrafts) start(owner uint) (string, *datasetBrowserDraft) {
	d.mu.Lock()
	defer d.mu.Unlock()

	now := time.Now()
	if !now.Before(d.nextSweep) {
		for id, draft := range d.items {
			if now.Sub(draft.lastUsed) >= datasetBrowserIdleTime {
				delete(d.items, id)
			}
		}
		d.nextSweep = now.Add(time.Minute)
	}

	id := rand.Text()
	draft := &datasetBrowserDraft{
		owner: owner, lastUsed: now, selected: make(map[string]jalien.AODFile),
	}
	d.items[id] = draft
	return id, draft
}

func (d *datasetBrowserDrafts) get(id string, owner uint) *datasetBrowserDraft {
	d.mu.Lock()
	defer d.mu.Unlock()

	draft := d.items[id]
	if draft == nil || draft.owner != owner {
		return nil
	}
	now := time.Now()
	if now.Sub(draft.lastUsed) >= datasetBrowserIdleTime {
		delete(d.items, id)
		return nil
	}
	draft.lastUsed = now
	return draft
}

func (d *datasetBrowserDrafts) remove(id string, owner uint) {
	d.mu.Lock()
	defer d.mu.Unlock()

	if draft := d.items[id]; draft != nil && draft.owner == owner {
		delete(d.items, id)
	}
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
		id: r.Form.Get("draft"), owner: user.ID, path: strings.TrimSpace(r.Form.Get("path")),
		availablePage: datasetPageNumber(r.Form.Get("availablePage"), datasetBrowserPageSize),
		selectedPage:  datasetPageNumber(r.Form.Get("selectedPage"), datasetBrowserPageSize),
	}
	if params.id != "" {
		params.draft = h.browser.get(params.id, params.owner)
		if params.draft == nil {
			writeError(w, r, http.StatusConflict, datasetBrowserExpired, nil)
			return datasetBrowserRequest{}, false
		}
	}
	return params, true
}

func (params *datasetBrowserRequest) replaceSearch(w http.ResponseWriter, drafts *datasetBrowserDrafts, aods, selected []jalien.AODFile) {
	if params.draft == nil {
		params.id, params.draft = drafts.start(params.owner)
	}
	draft := params.draft
	draft.mu.Lock()
	defer draft.mu.Unlock()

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
	params.respond(w)
}

func (params datasetBrowserRequest) respond(w http.ResponseWriter) {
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
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(response)
}

func (h *TrainingDatasetHandler) UpdateFileBrowser(w http.ResponseWriter, r *http.Request) {
	params, ok := h.datasetBrowserRequest(w, r)
	if !ok {
		return
	}
	draft := params.draft
	if draft == nil {
		writeError(w, r, http.StatusBadRequest, "Find AO2Ds before changing the file selection.", nil)
		return
	}

	draft.mu.Lock()
	defer draft.mu.Unlock()
	switch r.Form.Get("action") {
	case "page":
	case "select":
		path := r.Form.Get("file")
		index, found := slices.BinarySearchFunc(draft.available, path, func(file jalien.AODFile, path string) int {
			return cmp.Compare(file.Path, path)
		})
		if !found {
			writeError(w, r, http.StatusUnprocessableEntity, "This file is outside the current search.", nil)
			return
		}
		draft.selected[path] = draft.available[index]
	case "remove":
		delete(draft.selected, r.Form.Get("file"))
	default:
		writeError(w, r, http.StatusBadRequest, "invalid file browser action", nil)
		return
	}
	params.respond(w)
}
