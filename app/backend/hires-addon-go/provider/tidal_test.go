package provider

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/syrrnight/daze/hires-addon/config"
)

func TestTidalSearchMapsTracks(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/search/tracks" { http.NotFound(w, r); return }
		if r.Header.Get("Authorization") != "Bearer access-token" { t.Errorf("authorization header = %q", r.Header.Get("Authorization")) }
		if r.URL.Query().Get("query") != "radiohead" || r.URL.Query().Get("limit") != "10" || r.URL.Query().Get("countryCode") != "CH" {
			t.Errorf("unexpected search query: %v", r.URL.Query())
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"items": []any{
			map[string]any{
				"id": 12345, "title": "Weird Fishes", "version": "Live",
				"duration": 318, "isrc": "GBAYE0601640", "audioQuality": "HI_RES_LOSSLESS",
				"artist": map[string]any{"name": "Radiohead"},
				"album": map[string]any{"title": "In Rainbows", "cover": "a1b2-c3d4"},
				"audioModes": []any{"STEREO"},
			},
			map[string]any{"id": 2, "title": "Unavailable", "allowStreaming": false},
		}})
	}))
	defer server.Close()
	settings := config.Defaults()
	settings.TidalAPIBaseURL = server.URL
	settings.DataDir = t.TempDir()
	settings.TidalAccessToken = "access-token"
	settings.TidalCountryCode = "CH"
	tidal := NewTidal(settings, server.Client())
	tracks, err := tidal.Search(context.Background(), " radiohead ", "max", 10)
	if err != nil { t.Fatalf("Search() error = %v", err) }
	if len(tracks) != 1 { t.Fatalf("got %d tracks, want 1", len(tracks)) }
	got := tracks[0]
	if got.ID != "tidal:12345" || got.Title != "Weird Fishes (Live)" || got.Artist != "Radiohead" || got.Album != "In Rainbows" {
		t.Fatalf("unexpected mapped track: %#v", got)
	}
	if got.ArtworkURL == nil || !strings.HasSuffix(*got.ArtworkURL, "/a1b2/c3d4/640x640.jpg") { t.Fatalf("unexpected artwork URL: %v", got.ArtworkURL) }
	if got.Duration == nil || *got.Duration != 318 || got.ISRC == nil || *got.ISRC != "GBAYE0601640" { t.Fatalf("missing track metadata: %#v", got) }
	if got.AudioQuality != "HI_RES_LOSSLESS" { t.Fatalf("audio quality = %q", got.AudioQuality) }
}

func TestTidalSearchRefreshesExpiredToken(t *testing.T) {
	var refreshed bool
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/token":
			refreshed = true
			if r.Method != http.MethodPost { t.Errorf("refresh method = %s", r.Method) }
			_ = json.NewEncoder(w).Encode(map[string]any{"access_token":"new-access", "refresh_token":"new-refresh", "expires_in":3600})
		case "/search/tracks":
			if r.Header.Get("Authorization") != "Bearer new-access" { t.Errorf("authorization = %q", r.Header.Get("Authorization")) }
			_ = json.NewEncoder(w).Encode(map[string]any{"items": []any{}})
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	settings := config.Defaults()
	settings.TidalAPIBaseURL = server.URL
	settings.TidalAuthBaseURL = server.URL
	settings.DataDir = t.TempDir()
	settings.TidalAccessToken = "expired-access"
	settings.TidalRefreshToken = "old-refresh"
	settings.TidalClientSecret = "client-secret"
	settings.TidalTokenExpiresAt = time.Now().Unix() - 1
	tidal := NewTidal(settings, server.Client())
	if _, err := tidal.Search(context.Background(), "test", "max", 5); err != nil { t.Fatalf("Search() error = %v", err) }
	if !refreshed { t.Fatal("expected refresh request") }
	if tidal.settings.TidalRefreshToken != "new-refresh" { t.Fatal("rotated refresh token was not retained") }
}

func TestTidalRetriesTransientAPIResponses(t *testing.T) {
	var attempts atomic.Int32
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/search/tracks" { http.NotFound(w, r); return }
		if attempts.Add(1) < 3 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"items": []any{}})
	}))
	defer server.Close()

	settings := config.Defaults()
	settings.TidalAPIBaseURL = server.URL
	settings.TidalAccessToken = "access"
	tidal := NewTidal(settings, server.Client())
	if _, err := tidal.Search(context.Background(), "retry test", "max", 5); err != nil {
		t.Fatalf("Search() after transient failures: %v", err)
	}
	if got := attempts.Load(); got != 3 {
		t.Fatalf("request attempts = %d, want 3", got)
	}
}

func TestTidalStopsRetryingWhenContextIsCancelled(t *testing.T) {
	var attempts atomic.Int32
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts.Add(1)
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer server.Close()

	settings := config.Defaults()
	settings.TidalAPIBaseURL = server.URL
	settings.TidalAccessToken = "access"
	tidal := NewTidal(settings, server.Client())
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := tidal.Search(ctx, "cancel retry", "max", 5)
	if err == nil {
		t.Fatal("expected cancelled request to fail")
	}
	if got := attempts.Load(); got != 0 {
		t.Fatalf("request attempts after cancellation = %d, want 0", got)
	}
}
