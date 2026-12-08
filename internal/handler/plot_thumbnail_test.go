package handler

import (
	"image"
	"image/jpeg"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/mytkom/AliceTraINT/internal/service"
	"github.com/stretchr/testify/require"
)

func TestPlotThumbnail(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.Mkdir(filepath.Join(dir, "2025-01-03"), 0700))
	const name = "2025-01-03/upload-pion_Split.TRAIN-123.PNG"
	file, err := os.Create(filepath.Join(dir, name))
	require.NoError(t, err)
	require.NoError(t, png.Encode(file, image.NewRGBA(image.Rect(0, 0, 480, 640))))
	require.NoError(t, file.Close())
	data := DataFiles(service.NewLocalFileService(dir))
	request := func(path, tag string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, service.DataURLPrefix+path, nil)
		req.Header.Set("If-None-Match", tag)
		res := httptest.NewRecorder()
		data.ServeHTTP(res, req)
		return res
	}
	original := request(name, "")
	require.Equal(t, http.StatusOK, original.Code)
	require.Equal(t, "image/png", original.Header().Get("Content-Type"))
	originalConfig, err := png.DecodeConfig(original.Body)
	require.NoError(t, err)
	require.Equal(t, 480, originalConfig.Width)
	require.Equal(t, 640, originalConfig.Height)
	res := request(name+"?thumbnail=1", "")
	require.Equal(t, http.StatusOK, res.Code)
	require.Equal(t, "private, no-cache", res.Header().Get("Cache-Control"))
	require.Equal(t, "image/jpeg", res.Header().Get("Content-Type"))
	config, err := jpeg.DecodeConfig(res.Body)
	require.NoError(t, err)
	require.Equal(t, 192, config.Width)
	require.Equal(t, 256, config.Height)
	tag := res.Header().Get("ETag")
	require.NotEmpty(t, tag)
	cached := request(name+"?thumbnail=1", tag)
	require.Equal(t, http.StatusNotModified, cached.Code)
	require.Empty(t, cached.Body.Bytes())
	// High-resolution screens get a second, larger sidecar.
	retina := request(name+"?thumbnail=2", "")
	require.Equal(t, http.StatusOK, retina.Code)
	config, err = jpeg.DecodeConfig(retina.Body)
	require.NoError(t, err)
	require.Equal(t, 384, config.Width)
	require.Equal(t, 512, config.Height)
	require.FileExists(t, filepath.Join(dir, name+".thumb@2x.jpg"))
	require.Equal(t, http.StatusNotFound, request(name+".thumb@2x.jpg?thumbnail=1", "").Code)
	require.Equal(t, "image/png", request(name+"?thumbnail=3", "").Header().Get("Content-Type"))
	for _, path := range []string{"missing.png", "pion.onnx", "../outside.png"} {
		require.Equal(t, http.StatusNotFound, request(path+"?thumbnail=1", "").Code)
	}
	require.NoError(t, os.WriteFile(filepath.Join(dir, "invalid.png"), []byte("invalid"), 0600))
	require.Equal(t, http.StatusUnprocessableEntity, request("invalid.png?thumbnail=1", "").Code)
}
