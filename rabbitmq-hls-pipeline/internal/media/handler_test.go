package media

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestMediaHeaders(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"playlist.m3u8", "segment_000.ts"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("sample"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	handler := Handler(dir)
	cases := []struct {
		path  string
		mime  string
		cache string
	}{
		{"/hls/playlist.m3u8", "application/vnd.apple.mpegurl", "no-cache"},
		{"/hls/segment_000.ts", "video/MP2T", "max-age=3600"},
	}
	for _, item := range cases {
		for _, method := range []string{http.MethodGet, http.MethodHead} {
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, httptest.NewRequest(method, item.path, nil))
			if response.Code != 200 || response.Header().Get("Content-Type") != item.mime || response.Header().Get("Cache-Control") != item.cache || response.Header().Get("Access-Control-Allow-Origin") != "*" {
				t.Fatal(response)
			}
			if method == http.MethodHead && response.Body.Len() != 0 {
				t.Fatal("HEAD returned body")
			}
		}
	}
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/hls/missing.ts", nil))
	if response.Code != 404 {
		t.Fatal(response.Code)
	}
	response = httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/hls/playlist.m3u8", nil))
	if response.Code != 405 {
		t.Fatal(response.Code)
	}
}
