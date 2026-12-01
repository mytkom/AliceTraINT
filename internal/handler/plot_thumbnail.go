package handler

import (
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"strconv"

	"github.com/mytkom/AliceTraINT/internal/service"
)

func DataFiles(files *service.LocalFileService) http.Handler {
	originals := http.StripPrefix(service.DataURLPrefix, http.FileServer(http.Dir(files.BasePath)))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		density, err := strconv.Atoi(r.URL.Query().Get("thumbnail"))
		if _, known := service.PlotThumbnailSizes[density]; err != nil || !known {
			originals.ServeHTTP(w, r)
			return
		}
		file, err := files.OpenPlotThumbnail(r.URL.Path, density)
		if err != nil {
			switch {
			case errors.Is(err, fs.ErrNotExist):
				http.NotFound(w, r)
			case errors.Is(err, service.ErrPlotPreview):
				http.Error(w, "Preview unavailable", http.StatusUnprocessableEntity)
			default:
				writeError(w, r, http.StatusInternalServerError, "Cannot open thumbnail", err)
			}
			return
		}
		//nolint:errcheck
		defer file.Close()
		info, err := file.Stat()
		if err != nil {
			writeError(w, r, http.StatusInternalServerError, "Cannot read thumbnail", err)
			return
		}
		w.Header().Set("Cache-Control", "private, no-cache")
		w.Header().Set("ETag", fmt.Sprintf(`"thumb-%x-%x"`, info.Size(), info.ModTime().UnixNano()))
		w.Header().Set("Content-Type", "image/jpeg")
		http.ServeContent(w, r, "thumbnail.jpg", info.ModTime(), file)
	})
}
