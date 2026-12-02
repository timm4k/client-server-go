package media

import (
	"net/http"
	"path/filepath"
)

func Handler(directory string) http.Handler {
	files := http.StripPrefix("/hls/", http.FileServer(http.Dir(directory)))
	mux := http.NewServeMux()
	mux.Handle("/hls/", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		if r.Method == http.MethodOptions {
			w.Header().Set("Access-Control-Allow-Methods", "GET, HEAD, OPTIONS")
			w.WriteHeader(http.StatusNoContent)
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD, OPTIONS")
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		switch filepath.Ext(r.URL.Path) {
		case ".m3u8":
			w.Header().Set("Content-Type", "application/vnd.apple.mpegurl")
			w.Header().Set("Cache-Control", "no-cache")
		case ".ts":
			w.Header().Set("Content-Type", "video/MP2T")
			w.Header().Set("Cache-Control", "max-age=3600")
		default:
			http.NotFound(w, r)
			return
		}
		files.ServeHTTP(w, r)
	}))
	return mux
}
