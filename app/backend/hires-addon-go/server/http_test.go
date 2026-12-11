package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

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
