package service

import (
	"errors"
	"fmt"
	"image"
	_ "image/gif"
	"image/jpeg"
	_ "image/png"
	"io"
	"io/fs"
	"os"
	"path"
	"strings"

	"github.com/google/uuid"
	"golang.org/x/image/draw"
)

var ErrPlotPreview = errors.New("plot cannot be decoded for preview")

// PlotThumbnailSizes maps the density a preview is requested for to the
// length of its longest edge. Density 2 serves high-resolution screens.
var PlotThumbnailSizes = map[int]int{1: 256, 2: 512}

func plotThumbnailSuffix(density int) string {
	if density == 1 {
		return ".thumb.jpg"
	}
	return fmt.Sprintf(".thumb@%dx.jpg", density)
}

// OpenPlotThumbnail reuses a JPEG stored beside an immutable upload.
// Uploads and first reads of older plots share the same creation path.
func (l *LocalFileService) OpenPlotThumbnail(storedPath string, density int) (*os.File, error) {
	name, ok := strings.CutPrefix(storedPath, DataURLPrefix)
	edge, known := PlotThumbnailSizes[density]
	if !ok || !known || !fs.ValidPath(name) {
		return nil, fs.ErrNotExist
	}
	for sidecar := range PlotThumbnailSizes {
		if strings.HasSuffix(name, plotThumbnailSuffix(sidecar)) {
			return nil, fs.ErrNotExist
		}
	}
	switch strings.ToLower(path.Ext(name)) {
	case ".png", ".jpg", ".jpeg", ".gif":
	default:
		return nil, fs.ErrNotExist
	}
	root, err := os.OpenRoot(l.BasePath)
	if err != nil {
		return nil, err
	}
	//nolint:errcheck
	defer root.Close()
	dest := name + plotThumbnailSuffix(density)
	if file, err := root.Open(dest); !errors.Is(err, fs.ErrNotExist) {
		return file, err
	}

	// Serialize cache misses and recheck after waiting. Cached reads skip the lock.
	l.thumbnailMu.Lock()
	defer l.thumbnailMu.Unlock()
	if file, err := root.Open(dest); !errors.Is(err, fs.ErrNotExist) {
		return file, err
	}
	file, err := root.Open(name)
	if err != nil {
		return nil, err
	}
	//nolint:errcheck
	defer file.Close()
	config, _, err := image.DecodeConfig(file)
	if err != nil || config.Width < 1 || config.Height < 1 || config.Width > 16_000_000/config.Height {
		return nil, ErrPlotPreview
	}
	if _, err = file.Seek(0, io.SeekStart); err != nil {
		return nil, err
	}
	source, _, err := image.Decode(file)
	if err != nil {
		return nil, ErrPlotPreview
	}
	longest := max(edge, config.Width, config.Height)
	thumb := image.NewRGBA(image.Rect(0, 0, max(1, edge*config.Width/longest), max(1, edge*config.Height/longest)))
	draw.Draw(thumb, thumb.Bounds(), image.White, image.Point{}, draw.Src)
	draw.ApproxBiLinear.Scale(thumb, thumb.Bounds(), source, source.Bounds(), draw.Over, nil)

	// Readers, including other app instances, only see complete sidecars.
	temp := path.Join(path.Dir(name), ".thumbnail-"+uuid.NewString())
	out, err := root.OpenFile(temp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return nil, err
	}
	//nolint:errcheck
	defer root.Remove(temp)
	encodeErr := jpeg.Encode(out, thumb, &jpeg.Options{Quality: 72})
	if err := errors.Join(encodeErr, out.Close()); err != nil {
		return nil, err
	}
	if err := root.Rename(temp, dest); err != nil {
		return nil, err
	}
	return root.Open(dest)
}
