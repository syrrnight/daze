package main

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/syrrnight/daze/migration/multi-source-hires/multisource"
)

var manifest = map[string]any{
	"id": "app.aveu.night.multi-source-hires", "name": "aveu Multi-Source Hi-Res", "version": "1.0.0",
	"description": "Searches multiple catalogues and resolves lossless and hi-res audio with provider fallback.",
	"resources": []string{"search", "stream"}, "aveuAuth": false, "checkValidLossless": 0, "allowDownloads": 1,
	"settings": []any{
		map[string]any{"key":"quality","type":"select","default":"lossless","options":[]any{map[string]string{"label":"Lossless (FLAC, up to 24/192)","value":"lossless"},map[string]string{"label":"High (FLAC, up to 24/96)","value":"high"},map[string]string{"label":"Low (data saver)","value":"low"}}},
		map[string]any{"key":"atmos","type":"select","default":"stereo","options":[]any{map[string]string{"label":"Stereo only","value":"stereo"},map[string]string{"label":"Dolby Atmos when available","value":"auto"}}},
	},
}

type apiHandler struct {
	client *http.Client
	qobuz *multisource.QobuzResolver
	tidal *multisource.TidalResolver
	search func(context.Context, *http.Client, string, string) ([]multisource.Track, error)
}

func newAPIHandler() http.Handler {
	client := &http.Client{Timeout: 8*time.Second}
	return (&apiHandler{client:client,qobuz:multisource.NewQobuzResolver(client),tidal:multisource.NewTidalResolver(client),search:multisource.SearchCatalogues}).routes()
}

func (h *apiHandler) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/",h.handle)
	return cors(mux)
}

func cors(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter,r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin","*")
		w.Header().Set("Access-Control-Allow-Methods","GET, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers","Content-Type")
		if r.Method == http.MethodOptions { w.WriteHeader(http.StatusNoContent); return }
		next.ServeHTTP(w,r)
	})
}

func writeJSON(w http.ResponseWriter,status int,body any) {
	w.Header().Set("Content-Type","application/json; charset=utf-8")
	w.Header().Set("Cache-Control","no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func (h *apiHandler) handle(w http.ResponseWriter,r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow","GET, OPTIONS")
		writeJSON(w,http.StatusMethodNotAllowed,map[string]string{"error":"method not allowed"})
		return
	}
	path := strings.TrimRight(r.URL.Path,"/")
	if path == "" || path == "/manifest.json" { writeJSON(w,http.StatusOK,manifest); return }
	switch {
	case path == "/health":
		writeJSON(w,http.StatusOK,map[string]any{"ok":true,"service":"multi-source-hires-go"})
	case path == "/search":
		query := strings.TrimSpace(r.URL.Query().Get("q"))
		if query == "" { writeJSON(w,http.StatusOK,map[string]any{"tracks":[]multisource.Track{}}); return }
		tracks,err := h.search(r.Context(),h.client,query,os.Getenv("MONOCHROME_INDEX_BASE_URL"))
		if err != nil { writeJSON(w,http.StatusOK,map[string]any{"tracks":[]multisource.Track{},"error":err.Error()}); return }
		writeJSON(w,http.StatusOK,map[string]any{"tracks":tracks})
	case strings.HasPrefix(path,"/stream/"):
		id := strings.TrimPrefix(path,"/stream/")
		var stream *multisource.ResolvedStream
		var err error
		switch {
		case strings.HasPrefix(id,"qb:"): stream,err = h.qobuz.Resolve(r.Context(),id,r.URL.Query().Get("quality"))
		case strings.HasPrefix(id,"td:"): stream,err = h.tidal.Resolve(r.Context(),id)
		default: writeJSON(w,http.StatusNotFound,map[string]string{"error":"not available in this addon"}); return
		}
		if err != nil { writeJSON(w,http.StatusBadGateway,map[string]string{"error":"provider resolution failed"}); return }
		if stream == nil { writeJSON(w,http.StatusNotFound,map[string]string{"error":"not available in this addon"}); return }
		writeJSON(w,http.StatusOK,stream)
	default:
		writeJSON(w,http.StatusNotFound,map[string]string{"error":"not found"})
	}
}
