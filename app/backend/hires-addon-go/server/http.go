package server

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"crypto/subtle"
	"encoding/json"
	"log"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/syrrnight/daze/hires-addon/config"
	"github.com/syrrnight/daze/hires-addon/contract"
	"github.com/syrrnight/daze/hires-addon/quality"
	"github.com/syrrnight/daze/hires-addon/provider"
	"github.com/syrrnight/daze/hires-addon/stats"
)

// Handler exposes the Go addon HTTP contract and operational endpoints.
// Qobuz search and stream are available; multi-provider parity is still in progress.
type Handler struct {
	settings config.Settings
	stats *stats.TrafficStats
	started time.Time
	qobuz *provider.Qobuz
	tidal *provider.Tidal
	dashMu sync.Mutex
	dash map[string]dashEntry
	deviceMu sync.Mutex
	tidalDeviceCode string
	tidalDeviceExpires time.Time
	handler http.Handler
}

type dashEntry struct { content string; expires time.Time }

func NewHandler(settings config.Settings, traffic *stats.TrafficStats) *Handler {
	if traffic == nil {
		traffic = stats.New("")
	}
	h := &Handler{settings: settings, stats: traffic, started: time.Now(), qobuz: provider.NewQobuz(settings, nil), tidal: provider.NewTidal(settings, nil), dash: make(map[string]dashEntry)}
	mux := http.NewServeMux()
	mux.HandleFunc("/", h.root)
	prefix := settings.RoutePrefix()
	mux.HandleFunc(prefix+"/manifest.json", h.manifest)
	mux.HandleFunc(prefix+"/search", h.search)
	mux.HandleFunc(prefix+"/stream/", h.stream)
	mux.HandleFunc(prefix+"/dash/", h.dashManifest)
	mux.HandleFunc("/admin/tidal/device", h.tidalDeviceStart)
	mux.HandleFunc("/admin/tidal/poll", h.tidalDevicePoll)
	mux.HandleFunc("/admin/tidal/status", h.tidalStatus)
	mux.HandleFunc("/admin/tidal/health", h.tidalHealth)
	mux.HandleFunc("/admin/tidal/logout", h.tidalLogout)
	mux.HandleFunc("/admin/qobuz/status", h.qobuzStatus)
	mux.HandleFunc("/admin/qobuz/health", h.qobuzHealth)
	mux.HandleFunc("/admin/qobuz/logout", h.qobuzLogout)
	mux.HandleFunc("/healthz", h.health)
	mux.HandleFunc("/readyz", h.ready)
	mux.HandleFunc("/stats", h.privateStats)
	h.handler = h.secure(mux)
	return h
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h.handler.ServeHTTP(w, r)
}

// StartBackground runs provider health checks until the server context is cancelled.
func (h *Handler) StartBackground(ctx context.Context) {
	go h.tidal.RunHealthMonitor(ctx, 5*time.Minute, func(status provider.TidalStatus) {
		if !status.Healthy {
			log.Printf("Tidal automatic health check failed: %s", status.TokenError)
		}
	})
	if h.settings.QobuzConfigured() {
		interval:=time.Duration(h.settings.QobuzTokenCheckIntervalSeconds)*time.Second
		go h.qobuz.RunHealthMonitor(ctx,interval,func(status provider.QobuzStatus){
			if !status.Healthy { log.Printf("Qobuz automatic health check failed: %s",status.LastError) }
		})
	}
}

func (h *Handler) search(w http.ResponseWriter, r *http.Request) {
	query := strings.TrimSpace(r.URL.Query().Get("q"))
	if r.Method == http.MethodHead {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		return
	}
	if query == "" {
		writeJSON(w, http.StatusOK, contract.SearchResponse{Tracks: []contract.Track{}})
		return
	}
	if len(query) > 200 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error":"invalid_query","code":"invalid_query","message":"Search queries are limited to 200 characters."})
		return
	}
	limit := h.settings.SearchLimit
	if raw := strings.TrimSpace(r.URL.Query().Get("limit")); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil { limit = parsed }
	}
	if limit < 1 { limit = 1 }; if limit > 50 { limit = 50 }
	tier := quality.Normalize(r.URL.Query().Get("quality"))
	ctx, cancel := context.WithTimeout(r.Context(), time.Duration(h.settings.QobuzTimeoutSeconds*float64(time.Second)))
	defer cancel()
	qobuzTracks, qobuzErr := h.qobuz.Search(ctx, query, tier, limit)
	tidalTracks, tidalErr := h.tidal.Search(ctx, query, tier, limit)
	if qobuzErr != nil && tidalErr != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error":"provider_unavailable","code":"provider_unavailable","message":"No catalogue provider is currently available."})
		return
	}
	tracks := make([]contract.Track, 0, len(qobuzTracks)+len(tidalTracks))
	if strings.EqualFold(h.settings.PrimaryProvider, "tidal") {
		tracks = append(tracks, tidalTracks...)
		tracks = append(tracks, qobuzTracks...)
	} else {
		tracks = append(tracks, qobuzTracks...)
		tracks = append(tracks, tidalTracks...)
	}
	writeJSON(w, http.StatusOK, contract.SearchResponse{Tracks: tracks})
}

func (h *Handler) manifest(w http.ResponseWriter, r *http.Request) {
	options := make([]contract.QualityOption, 0, len(quality.Options))
	for _, option := range quality.Options {
		options = append(options, contract.QualityOption{Value: option.Value, Label: option.Label})
	}
	payload := contract.Manifest{
		ID: h.settings.AddonID,
		Name: h.settings.AddonName,
		Version: h.settings.AddonVersion,
		Resources: []string{"search", "stream"},
		AllowDownloads: boolInt(h.settings.AllowDownloads),
		CheckValidLossless: boolInt(h.settings.CheckValidLossless),
		AveuAuth: false,
		Settings: []contract.Setting{{
			Key: "quality", Type: "select", Label: "Audio quality",
			Default: "max", Options: options,
		}},
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=600")
	if r.Method == http.MethodHead {
		w.WriteHeader(http.StatusOK)
		return
	}
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(payload)
}

func boolInt(value bool) int {
	if value { return 1 }
	return 0
}

func (h *Handler) root(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		writeJSON(w, http.StatusNotFound, map[string]string{"error":"not_found"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"addon": h.settings.AddonName,
		"version": h.settings.AddonVersion,
		"status": "starting",
	})
}

func (h *Handler) health(w http.ResponseWriter, r *http.Request) {
	configured := h.settings.QobuzConfigured()
	status := "degraded"
	writeJSON(w, http.StatusOK, map[string]any{
		"status": status,
		"addon": h.settings.AddonName,
		"version": h.settings.AddonVersion,
		"uptime_seconds": int64(time.Since(h.started).Seconds()),
		"provider_configured": configured,
		"provider_online": false,
	})
}

func (h *Handler) ready(w http.ResponseWriter, r *http.Request) {
	configured := h.settings.QobuzConfigured()
	writeJSON(w, http.StatusServiceUnavailable, map[string]any{"ready":false, "provider_configured":configured, "provider_online":false})
}

func (h *Handler) privateStats(w http.ResponseWriter, r *http.Request) {
	if h.settings.StatsToken == "" {
		writeJSON(w, http.StatusNotFound, map[string]string{"error":"not_found"})
		return
	}
	provided := r.Header.Get("X-Stats-Token")
	if len(provided) != len(h.settings.StatsToken) || subtle.ConstantTimeCompare([]byte(provided), []byte(h.settings.StatsToken)) != 1 {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error":"unauthorized"})
		return
	}
	writeJSON(w, http.StatusOK, h.stats.Snapshot())
}

func (h *Handler) secure(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
		if r.TLS != nil || (h.settings.TrustProxyHeaders && strings.EqualFold(strings.TrimSpace(strings.Split(r.Header.Get("X-Forwarded-Proto"), ",")[0]), "https")) {
			w.Header().Set("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
		}
		if (r.Method == http.MethodPost && (r.URL.Path == "/admin/tidal/device" || r.URL.Path == "/admin/tidal/poll" || r.URL.Path == "/admin/tidal/health" || r.URL.Path == "/admin/tidal/logout" || r.URL.Path == "/admin/qobuz/health" || r.URL.Path == "/admin/qobuz/logout")) || (r.Method == http.MethodGet && (r.URL.Path == "/admin/tidal/status" || r.URL.Path == "/admin/qobuz/status")) {
			next.ServeHTTP(w, r)
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error":"method_not_allowed"})
			return
		}
		next.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}


// stream resolves one Qobuz track and returns its signed media URL.
func (h *Handler) stream(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(strings.TrimPrefix(r.URL.Path, h.settings.RoutePrefix()+"/stream/"))
	if id == "" || strings.Contains(id, "/") {
		writeJSON(w, http.StatusBadRequest, contract.Error{Error:"invalid_track_id", Code:"invalid_track_id"})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), time.Duration(h.settings.QobuzTimeoutSeconds*float64(time.Second)))
	defer cancel()
	tier := quality.Normalize(r.URL.Query().Get("quality"))
	var result contract.Stream
	var err error
	if strings.HasPrefix(strings.ToLower(id), "tidal:") {
		mode := strings.TrimSpace(r.URL.Query().Get("audio_mode"))
		result, err = h.tidal.Resolve(ctx, id, tier, mode)
	} else {
		result, err = h.qobuz.Resolve(ctx, id, tier)
	}
	if err != nil {
		writeJSON(w, http.StatusServiceUnavailable, contract.Error{Error:"stream_unavailable", Code:"stream_unavailable"})
		return
	}
	if result.Manifest == "dash" && result.ManifestData != "" {
		var idBytes [16]byte
		if _, err := rand.Read(idBytes[:]); err != nil {
			writeJSON(w, http.StatusServiceUnavailable, contract.Error{Error:"manifest_unavailable", Code:"manifest_unavailable"})
			return
		}
		manifestID := hex.EncodeToString(idBytes[:])
		h.dashMu.Lock()
		now := time.Now()
		var oldestKey string
		var oldestExpiry time.Time
		for key, entry := range h.dash {
			if now.After(entry.expires) { delete(h.dash, key); continue }
			if oldestKey == "" || entry.expires.Before(oldestExpiry) { oldestKey, oldestExpiry = key, entry.expires }
		}
		if len(h.dash) >= 256 && oldestKey != "" { delete(h.dash, oldestKey) }
		h.dash[manifestID] = dashEntry{content: result.ManifestData, expires: now.Add(5*time.Minute)}
		h.dashMu.Unlock()
		result.URL = h.publicBaseURL(r) + h.settings.RoutePrefix() + "/dash/" + manifestID + ".mpd"
		result.ManifestData = ""
	}
	writeJSON(w, http.StatusOK, result)
}

func (h *Handler) publicBaseURL(r *http.Request) string {
	if base := strings.TrimRight(strings.TrimSpace(h.settings.PublicBaseURL), "/"); base != "" { return base }
	proto := "http"
	if r.TLS != nil { proto = "https" }
	if h.settings.TrustProxyHeaders {
		if forwarded := strings.TrimSpace(strings.Split(r.Header.Get("X-Forwarded-Proto"), ",")[0]); strings.EqualFold(forwarded, "https") { proto = "https" }
		if host := strings.TrimSpace(strings.Split(r.Header.Get("X-Forwarded-Host"), ",")[0]); host != "" { return proto + "://" + host }
	}
	return proto + "://" + r.Host
}

func (h *Handler) dashManifest(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, h.settings.RoutePrefix()+"/dash/"), ".mpd")
	if len(id) != 32 {
		writeJSON(w, http.StatusNotFound, contract.Error{Error:"not_found", Code:"not_found"})
		return
	}
	for _, c := range id { if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
		writeJSON(w, http.StatusNotFound, contract.Error{Error:"not_found", Code:"not_found"})
		return
	} }
	h.dashMu.Lock()
	entry, ok := h.dash[id]
	if ok && time.Now().After(entry.expires) { delete(h.dash,id); ok=false }
	h.dashMu.Unlock()
	if !ok {
		writeJSON(w, http.StatusNotFound, contract.Error{Error:"not_found", Code:"not_found"})
		return
	}
	w.Header().Set("Content-Type", "application/dash+xml")
	w.Header().Set("Cache-Control", "private, max-age=300")
	w.WriteHeader(http.StatusOK)
	if r.Method != http.MethodHead { _, _ = w.Write([]byte(entry.content)) }
}

func (h *Handler) authorizeAdmin(w http.ResponseWriter, r *http.Request) bool {
	secret := h.settings.AdminPathSecret
	provided := r.Header.Get("X-Admin-Token")
	if secret == "" || len(provided) != len(secret) || subtle.ConstantTimeCompare([]byte(provided), []byte(secret)) != 1 {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error":"unauthorized"})
		return false
	}
	return true
}

func (h *Handler) tidalDeviceStart(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost { writeJSON(w,http.StatusMethodNotAllowed,map[string]string{"error":"method_not_allowed"});return }
	if !h.authorizeAdmin(w,r) { return }
	ctx,cancel:=context.WithTimeout(r.Context(),15*time.Second);defer cancel()
	pending,err:=h.tidal.StartDeviceLogin(ctx)
	if err!=nil { writeJSON(w,http.StatusBadGateway,map[string]string{"error":"tidal_device_authorization_failed"});return }
	h.deviceMu.Lock()
	h.tidalDeviceCode=pending.DeviceCode
	h.tidalDeviceExpires=time.Now().Add(time.Duration(pending.ExpiresIn)*time.Second)
	h.deviceMu.Unlock()
	writeJSON(w,http.StatusOK,map[string]any{
		"userCode":pending.UserCode,
		"verificationUri":pending.VerificationURI,
		"verificationUriComplete":pending.VerificationURIComplete,
		"expiresIn":pending.ExpiresIn,
		"interval":pending.Interval,
	})
}

func (h *Handler) tidalDevicePoll(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost { writeJSON(w,http.StatusMethodNotAllowed,map[string]string{"error":"method_not_allowed"});return }
	if !h.authorizeAdmin(w,r) { return }
	h.deviceMu.Lock()
	deviceCode,expires:=h.tidalDeviceCode,h.tidalDeviceExpires
	if deviceCode!=""&&time.Now().After(expires) { h.tidalDeviceCode="";deviceCode="" }
	h.deviceMu.Unlock()
	if deviceCode=="" { writeJSON(w,http.StatusConflict,map[string]string{"error":"no_active_device_authorization"});return }
	ctx,cancel:=context.WithTimeout(r.Context(),15*time.Second);defer cancel()
	token,err:=h.tidal.PollDeviceLogin(ctx,deviceCode)
	if err!=nil {
		h.deviceMu.Lock();h.tidalDeviceCode="";h.deviceMu.Unlock()
		writeJSON(w,http.StatusGone,map[string]string{"error":"tidal_device_authorization_expired_or_denied"})
		return
	}
	if token==nil { writeJSON(w,http.StatusAccepted,map[string]string{"status":"pending"});return }
	if err:=h.tidal.SaveDeviceToken(*token);err!=nil {
		writeJSON(w,http.StatusInternalServerError,map[string]string{"error":"tidal_token_storage_failed"})
		return
	}
	h.deviceMu.Lock();h.tidalDeviceCode="";h.tidalDeviceExpires=time.Time{};h.deviceMu.Unlock()
	writeJSON(w,http.StatusOK,map[string]string{"status":"connected"})
}

func (h *Handler) tidalStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method!=http.MethodGet {writeJSON(w,http.StatusMethodNotAllowed,map[string]string{"error":"method_not_allowed"});return}
	if !h.authorizeAdmin(w,r){return}
	writeJSON(w,http.StatusOK,h.tidal.Status())
}

func (h *Handler) tidalHealth(w http.ResponseWriter, r *http.Request) {
	if r.Method!=http.MethodPost {writeJSON(w,http.StatusMethodNotAllowed,map[string]string{"error":"method_not_allowed"});return}
	if !h.authorizeAdmin(w,r){return}
	ctx,cancel:=context.WithTimeout(r.Context(),20*time.Second);defer cancel()
	status:=h.tidal.CheckHealth(ctx)
	code:=http.StatusOK
	if !status.Healthy {code=http.StatusServiceUnavailable}
	writeJSON(w,code,status)
}

func (h *Handler) tidalLogout(w http.ResponseWriter, r *http.Request) {
	if r.Method!=http.MethodPost {writeJSON(w,http.StatusMethodNotAllowed,map[string]string{"error":"method_not_allowed"});return}
	if !h.authorizeAdmin(w,r){return}
	if err:=h.tidal.Logout();err!=nil {writeJSON(w,http.StatusInternalServerError,map[string]string{"error":"tidal_logout_failed"});return}
	h.deviceMu.Lock();h.tidalDeviceCode="";h.tidalDeviceExpires=time.Time{};h.deviceMu.Unlock()
	writeJSON(w,http.StatusOK,map[string]string{"status":"disconnected"})
}


func (h *Handler) qobuzStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet { writeJSON(w,http.StatusMethodNotAllowed,map[string]string{"error":"method_not_allowed"}); return }
	if !h.authorizeAdmin(w,r) { return }
	writeJSON(w,http.StatusOK,h.qobuz.Status())
}

func (h *Handler) qobuzHealth(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost { writeJSON(w,http.StatusMethodNotAllowed,map[string]string{"error":"method_not_allowed"}); return }
	if !h.authorizeAdmin(w,r) { return }
	ctx,cancel:=context.WithTimeout(r.Context(),time.Duration(h.settings.QobuzTimeoutSeconds*float64(time.Second)))
	defer cancel()
	status:=h.qobuz.CheckHealth(ctx)
	code:=http.StatusOK
	if !status.Healthy { code=http.StatusServiceUnavailable }
	writeJSON(w,code,status)
}

func (h *Handler) qobuzLogout(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost { writeJSON(w,http.StatusMethodNotAllowed,map[string]string{"error":"method_not_allowed"}); return }
	if !h.authorizeAdmin(w,r) { return }
	if err := h.qobuz.Logout(); err != nil { writeJSON(w,http.StatusInternalServerError,map[string]string{"error":"qobuz_logout_failed"}); return }
	writeJSON(w,http.StatusOK,map[string]string{"status":"disconnected"})
}
