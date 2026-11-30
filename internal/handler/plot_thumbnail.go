package handler

import (
	"errors"
	"fmt"
	"io/fs"
	"net/http"

	"github.com/mytkom/AliceTraINT/internal/service"
)

func PlotThumbnail(files service.IFileService) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		file, err := files.OpenPlotThumbnail(service.DataURLPrefix + r.PathValue("file"))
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
