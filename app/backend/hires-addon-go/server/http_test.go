package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/syrrnight/daze/hires-addon/config"
	"github.com/syrrnight/daze/hires-addon/stats"
)

func TestHealthAndReadinessWhenProviderMissing(t *testing.T) {
	settings := config.Defaults()
	h := NewHandler(settings, stats.New(""))
	health := httptest.NewRecorder()
	h.ServeHTTP(health, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if health.Code != http.StatusOK { t.Fatalf("health status = %d", health.Code) }
	var body map[string]any
	if err := json.Unmarshal(health.Body.Bytes(), &body); err != nil { t.Fatal(err) }
	if body["status"] != "degraded" { t.Fatalf("health status = %v", body["status"]) }

	ready := httptest.NewRecorder()
	h.ServeHTTP(ready, httptest.NewRequest(http.MethodGet, "/readyz", nil))
	if ready.Code != http.StatusServiceUnavailable { t.Fatalf("ready status = %d", ready.Code) }
}

func TestStatsRequiresToken(t *testing.T) {
	settings := config.Defaults()
	settings.StatsToken = "0123456789abcdef"
	h := NewHandler(settings, stats.New(""))
	req := httptest.NewRequest(http.MethodGet, "/stats", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized { t.Fatalf("status = %d", rec.Code) }

	req = httptest.NewRequest(http.MethodGet, "/stats", nil)
	req.Header.Set("X-Stats-Token", settings.StatsToken)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK { t.Fatalf("status = %d", rec.Code) }
}

func TestOnlyGetAndHeadAllowed(t *testing.T) {
	h := NewHandler(config.Defaults(), stats.New(""))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/healthz", nil))
	if rec.Code != http.StatusMethodNotAllowed { t.Fatalf("status = %d", rec.Code) }
}

func TestManifestContractAndHead(t *testing.T) {
	settings := config.Defaults()
	settings.AddonID = "test.addon"
	settings.AddonName = "Test Hi-Res"
	settings.AddonVersion = "2.3.4"
	settings.AllowDownloads = false
	settings.CheckValidLossless = true
	h := NewHandler(settings, stats.New(""))

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/manifest.json", nil))
	if rec.Code != http.StatusOK { t.Fatalf("manifest status = %d", rec.Code) }
	var manifest map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &manifest); err != nil { t.Fatal(err) }
	if manifest["id"] != "test.addon" || manifest["name"] != "Test Hi-Res" || manifest["version"] != "2.3.4" {
		t.Fatalf("unexpected manifest identity: %#v", manifest)
	}
	if manifest["allowDownloads"] != float64(0) || manifest["checkValidLossless"] != float64(1) {
		t.Fatalf("unexpected manifest flags: %#v", manifest)
	}
	resources, ok := manifest["resources"].([]any)
	if !ok || len(resources) != 2 || resources[0] != "search" || resources[1] != "stream" {
		t.Fatalf("unexpected resources: %#v", manifest["resources"])
	}

	head := httptest.NewRecorder()
	h.ServeHTTP(head, httptest.NewRequest(http.MethodHead, "/manifest.json", nil))
	if head.Code != http.StatusOK { t.Fatalf("manifest HEAD status = %d", head.Code) }
	if head.Body.Len() != 0 { t.Fatalf("manifest HEAD returned %d body bytes", head.Body.Len()) }
}

func TestDashManifestServedFromShortLivedCache(t *testing.T) {
	settings := config.Defaults()
	h := &Handler{settings: settings, dash: map[string]dashEntry{"0123456789abcdef0123456789abcdef": {content: "<MPD/>", expires: time.Now().Add(time.Minute)}}}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, settings.RoutePrefix()+"/dash/0123456789abcdef0123456789abcdef.mpd", nil)
	h.dashManifest(rec, req)
	if rec.Code != http.StatusOK { t.Fatalf("status = %d", rec.Code) }
	if rec.Header().Get("Content-Type") != "application/dash+xml" { t.Fatalf("content type = %q", rec.Header().Get("Content-Type")) }
	if rec.Body.String() != "<MPD/>" { t.Fatalf("body = %q", rec.Body.String()) }
}
