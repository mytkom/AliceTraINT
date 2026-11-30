package handler

import (
	"bytes"
	"fmt"
	"image"
	_ "image/gif"
	"image/jpeg"
	_ "image/png"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path"
	"strings"

	"golang.org/x/image/draw"
)

// PlotThumbnail reads existing uploads on demand. Bound simultaneous source decodes
// as well as the dimensions of each source and the encoded preview.
func PlotThumbnail(dataDir string) http.Handler {
	slots := make(chan struct{}, 2)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := r.PathValue("file")
		switch strings.ToLower(path.Ext(name)) {
		case ".png", ".jpg", ".jpeg", ".gif":
		default:
			http.NotFound(w, r)
			return
		}
		if !fs.ValidPath(name) {
			http.NotFound(w, r)
			return
		}
		file, err := os.OpenInRoot(dataDir, name)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		defer file.Close()
		info, err := file.Stat()
		if err != nil || !info.Mode().IsRegular() {
			http.NotFound(w, r)
			return
		}
		tag := fmt.Sprintf(`"thumb-v1-%x-%x"`, info.Size(), info.ModTime().UnixNano())
		w.Header().Set("Cache-Control", "private, no-cache")
		w.Header().Set("ETag", tag)
		if r.Header.Get("If-None-Match") == tag {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		select {
		case slots <- struct{}{}:
			defer func() { <-slots }()
		case <-r.Context().Done():
			return
		}
		config, _, err := image.DecodeConfig(file)
		if err != nil || config.Width < 1 || config.Height < 1 || config.Width > 16_000_000/config.Height {
			http.Error(w, "Preview unavailable", http.StatusUnprocessableEntity)
			return
		}
		if _, err = file.Seek(0, io.SeekStart); err != nil {
			http.Error(w, "Cannot read plot", 500)
			return
		}
		source, _, err := image.Decode(file)
		if err != nil {
			http.Error(w, "Preview unavailable", http.StatusUnprocessableEntity)
			return
		}
		longest := max(256, config.Width, config.Height)
		thumb := image.NewRGBA(image.Rect(0, 0, max(1, 256*config.Width/longest), max(1, 256*config.Height/longest)))
		draw.Draw(thumb, thumb.Bounds(), image.White, image.Point{}, draw.Src)
		draw.ApproxBiLinear.Scale(thumb, thumb.Bounds(), source, source.Bounds(), draw.Over, nil)
		var body bytes.Buffer
		if err := jpeg.Encode(&body, thumb, &jpeg.Options{Quality: 72}); err != nil {
			http.Error(w, "Cannot encode preview", 500)
			return
		}
		w.Header().Set("Content-Type", "image/jpeg")
		http.ServeContent(w, r, "thumbnail.jpg", info.ModTime(), bytes.NewReader(body.Bytes()))
	})
}
