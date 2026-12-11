package main

import (
	"context"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"
)

const maxSearchResults = 100

type Config struct {
	ListenAddr         string
	AccessToken        string
	PublicBaseURL      string
	DataDir            string
	TelegramBotToken   string
	TelegramAllowedIDs map[int64]bool
	TelegramAPIBaseURL string
	TelegramLocalRoot  string
	PlexURL            string
	PlexToken          string
	JellyfinURL        string
	JellyfinAPIKey     string
	EmbyURL            string
	EmbyAPIKey         string
	NavidromeURL       string
	NavidromeUsername  string
	NavidromePassword  string
}

type Track struct {
	ID           string  `json:"id"`
	Title        string  `json:"title"`
	Artist       string  `json:"artist,omitempty"`
	Album        string  `json:"album,omitempty"`
	Duration     float64 `json:"duration,omitempty"`
	ArtworkURL   string  `json:"artworkURL,omitempty"`
	MediaType    string  `json:"mediaType"`
	MimeType     string  `json:"mimeType,omitempty"`
	Format       string  `json:"format,omitempty"`
	AudioQuality string  `json:"audioQuality,omitempty"`
}

type manifest struct {
	ID        string   `json:"id"`
	Name      string   `json:"name"`
	Version   string   `json:"version"`
	Resources []string `json:"resources"`
}

type streamReply struct {
	URL       string  `json:"url"`
	MediaType string  `json:"mediaType"`
	MimeType  string  `json:"mimeType,omitempty"`
	Format    string  `json:"format,omitempty"`
	Duration  float64 `json:"duration,omitempty"`
}

type mediaRef struct {
	Provider  string  `json:"p"`
	ItemID    string  `json:"i"`
	ArtworkID string  `json:"a,omitempty"`
	MediaType string  `json:"m,omitempty"`
	MimeType  string  `json:"t,omitempty"`
	Format    string  `json:"f,omitempty"`
	Duration  float64 `json:"d,omitempty"`
}

type mediaSource interface {
	ID() string
	Search(context.Context, string) ([]Track, error)
	OpenMedia(context.Context, mediaRef, *http.Request) (*http.Response, error)
	OpenArtwork(context.Context, mediaRef, *http.Request) (*http.Response, error)
}

type addonServer struct {
	cfg        Config
	client     *http.Client
	streamHTTP *http.Client
	pollClient *http.Client
	sources    map[string]mediaSource
	telegram   *telegramLibrary
}

func newAddonServer(cfg Config) (*addonServer, error) {
	if !validAccessToken(cfg.AccessToken) {
		return nil, errors.New("ADDON_ACCESS_TOKEN must be 24–128 URL-safe letters, digits, underscores, or hyphens")
	}
	if cfg.ListenAddr == "" {
		cfg.ListenAddr = ":8788"
	}
	if cfg.DataDir == "" {
		cfg.DataDir = "./data"
	}
	if cfg.TelegramAPIBaseURL == "" {
		cfg.TelegramAPIBaseURL = "https://api.telegram.org"
	}
	client := &http.Client{Timeout: 20 * time.Second}
	streamClient := &http.Client{Transport: &http.Transport{ResponseHeaderTimeout: 20 * time.Second, IdleConnTimeout: 90 * time.Second}}
	pollClient := &http.Client{Timeout: 65 * time.Second}
	server := &addonServer{cfg: cfg, client: client, streamHTTP: streamClient, pollClient: pollClient, sources: make(map[string]mediaSource)}
	for _, source := range newLibrarySources(cfg, client, streamClient) {
		server.sources[source.ID()] = source
	}
	archive := newInternetArchiveSource(client)
	server.sources[archive.ID()] = archive
	if cfg.TelegramBotToken != "" {
		library, err := newTelegramLibrary(cfg, client, streamClient, pollClient)
		if err != nil {
			return nil, err
		}
		server.telegram = library
		server.sources[library.ID()] = library
	}
	if len(server.sources) == 0 {
		return nil, errors.New("configure at least one media server or TELEGRAM_BOT_TOKEN")
	}
	return server, nil
}

func validAccessToken(token string) bool {
	if len(token) < 24 || len(token) > 128 {
		return false
	}
	for _, char := range []byte(token) {
		if !(char >= 'a' && char <= 'z') && !(char >= 'A' && char <= 'Z') && !(char >= '0' && char <= '9') && char != '_' && char != '-' {
			return false
		}
	}
	return true
}

func configFromEnv() (Config, error) {
	port := strings.TrimPrefix(envOr("PORT", "8788"), ":")
	ids := make(map[int64]bool)
	for _, part := range strings.Split(os.Getenv("TELEGRAM_ALLOWED_USER_IDS"), ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		id, err := strconv.ParseInt(part, 10, 64)
		if err != nil || id <= 0 {
			return Config{}, fmt.Errorf("TELEGRAM_ALLOWED_USER_IDS contains an invalid numeric ID")
		}
		ids[id] = true
	}
	return Config{
		ListenAddr:         envOr("ADDON_LISTEN_ADDR", ":"+port),
		AccessToken:        os.Getenv("ADDON_ACCESS_TOKEN"),
		PublicBaseURL:      strings.TrimRight(os.Getenv("ADDON_PUBLIC_BASE_URL"), "/"),
		DataDir:            envOr("ADDON_DATA_DIR", "./data"),
		TelegramBotToken:   os.Getenv("TELEGRAM_BOT_TOKEN"),
		TelegramAllowedIDs: ids,
		TelegramAPIBaseURL: strings.TrimRight(envOr("TELEGRAM_API_BASE_URL", "https://api.telegram.org"), "/"),
		TelegramLocalRoot:  os.Getenv("TELEGRAM_LOCAL_FILE_ROOT"),
		PlexURL:            strings.TrimRight(os.Getenv("PLEX_URL"), "/"),
		PlexToken:          os.Getenv("PLEX_TOKEN"),
		JellyfinURL:        strings.TrimRight(os.Getenv("JELLYFIN_URL"), "/"),
		JellyfinAPIKey:     os.Getenv("JELLYFIN_API_KEY"),
		EmbyURL:            strings.TrimRight(os.Getenv("EMBY_URL"), "/"),
		EmbyAPIKey:         os.Getenv("EMBY_API_KEY"),
		NavidromeURL:       strings.TrimRight(os.Getenv("NAVIDROME_URL"), "/"),
		NavidromeUsername:  os.Getenv("NAVIDROME_USERNAME"),
		NavidromePassword:  os.Getenv("NAVIDROME_PASSWORD"),
	}, nil
}

func envOr(key, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(key)); value != "" {
		return value
	}
	return fallback
}

func main() {
	cfg, err := configFromEnv()
	if err != nil {
		fatal(err)
	}
	app, err := newAddonServer(cfg)
	if err != nil {
		fatal(err)
	}
	if app.telegram != nil {
		go app.telegram.poll()
	}
	server := &http.Server{
		Addr:              cfg.ListenAddr,
		Handler:           app,
		ReadHeaderTimeout: 8 * time.Second,
		IdleTimeout:       90 * time.Second,
	}
	fmt.Printf("daze self-hosted add-on listening on %s (%d source(s))\n", cfg.ListenAddr, len(app.sources))
	if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		fatal(err)
	}
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, "daze addon:", err)
	os.Exit(1)
}

func (s *addonServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/healthz" {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "sources": len(s.sources)})
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	if len(parts) < 2 || len(parts[0]) != len(s.cfg.AccessToken) || subtle.ConstantTimeCompare([]byte(parts[0]), []byte(s.cfg.AccessToken)) != 1 {
		http.NotFound(w, r)
		return
	}
	scope := ""
	routeAt := 1
	if !rootRoute(parts[1]) {
		if !validSourceScope(parts[1]) || len(parts) < 3 {
			http.NotFound(w, r)
			return
		}
		scope = parts[1]
		routeAt = 2
	}
	prefix := "/" + parts[0]
	if scope != "" {
		prefix += "/" + scope
	}
	route := parts[routeAt]
	switch {
	case len(parts) == routeAt+1 && route == "manifest.json":
		if len(s.sourcesForScope(scope)) == 0 {
			http.Error(w, "this source is not configured", http.StatusServiceUnavailable)
			return
		}
		writeJSON(w, http.StatusOK, manifestForScope(scope))
	case len(parts) == routeAt+1 && route == "search":
		s.search(w, r, prefix, scope)
	case len(parts) == routeAt+2 && route == "stream":
		s.stream(w, r, prefix, parts[routeAt+1], scope)
	case len(parts) == routeAt+2 && route == "media":
		s.proxy(w, r, parts[routeAt+1], false, scope)
	case len(parts) == routeAt+2 && route == "artwork":
		s.proxy(w, r, parts[routeAt+1], true, scope)
	default:
		http.NotFound(w, r)
	}
}

func rootRoute(route string) bool {
	switch route {
	case "manifest.json", "search", "stream", "media", "artwork":
		return true
	default:
		return false
	}
}

func validSourceScope(scope string) bool {
	switch scope {
	case "multi-source", "internet-archive", "telegram", "self-hosted":
		return true
	default:
		return false
	}
}

func manifestForScope(scope string) manifest {
	switch scope {
	case "multi-source":
		return manifest{ID: "daze-multi-source", Name: "daze Multi Source", Version: "1.0.0", Resources: []string{"search", "stream"}}
	case "internet-archive":
		return manifest{ID: "daze-internet-archive", Name: "daze Internet Archive", Version: "1.0.0", Resources: []string{"search", "stream"}}
	case "telegram":
		return manifest{ID: "daze-telegram", Name: "daze Telegram", Version: "1.0.0", Resources: []string{"search", "stream"}}
	case "self-hosted":
		return manifest{ID: "daze-self-hosted", Name: "daze Self Hosted", Version: "1.0.0", Resources: []string{"search", "stream"}}
	default:
		return manifest{ID: "daze-self-hosted", Name: "daze Self Hosted", Version: "1.0.0", Resources: []string{"search", "stream"}}
	}
}

func providerInScope(scope, provider string) bool {
	switch scope {
	case "", "multi-source":
		return true
	case "internet-archive":
		return provider == "internet-archive"
	case "telegram":
		return provider == "telegram"
	case "self-hosted":
		switch provider {
		case "plex", "jellyfin", "emby", "navidrome":
			return true
		default:
			return false
		}
	default:
		return false
	}
}

func (s *addonServer) sourcesForScope(scope string) []mediaSource {
	ids := make([]string, 0, len(s.sources))
	for id := range s.sources {
		if providerInScope(scope, id) {
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)
	sources := make([]mediaSource, 0, len(ids))
	for _, id := range ids {
		sources = append(sources, s.sources[id])
	}
	return sources
}

func (s *addonServer) search(w http.ResponseWriter, r *http.Request, prefix, scope string) {
	query := strings.TrimSpace(r.URL.Query().Get("q"))
	if len(query) > 256 {
		http.Error(w, "query too long", http.StatusRequestURITooLong)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 18*time.Second)
	defer cancel()
	sources := s.sourcesForScope(scope)
	if len(sources) == 0 {
		http.Error(w, "this source is not configured", http.StatusServiceUnavailable)
		return
	}
	tracks := make([]Track, 0, 24)
	var failures int
	for _, source := range sources {
		found, err := source.Search(ctx, query)
		if err != nil {
			failures++
			continue
		}
		tracks = append(tracks, found...)
		if len(tracks) >= maxSearchResults {
			break
		}
	}
	if len(tracks) == 0 && failures == len(sources) {
		http.Error(w, "media sources could not be reached", http.StatusBadGateway)
		return
	}
	if len(tracks) > maxSearchResults {
		tracks = tracks[:maxSearchResults]
	}
	base := s.publicBase(r) + prefix
	for index := range tracks {
		if tracks[index].ArtworkURL == "" {
			if ref, err := decodeRef(tracks[index].ID); err == nil &&
				(ref.Provider != "telegram" || ref.ArtworkID != "") {
				tracks[index].ArtworkURL = base + "/artwork/" + tracks[index].ID
			}
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"tracks": tracks, "total": len(tracks)})
}

func (s *addonServer) stream(w http.ResponseWriter, r *http.Request, prefix, encoded, scope string) {
	ref, err := decodeRef(encoded)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if _, exists := s.sources[ref.Provider]; !exists || !providerInScope(scope, ref.Provider) {
		http.NotFound(w, r)
		return
	}
	stream := streamReply{
		URL:       s.publicBase(r) + prefix + "/media/" + encoded,
		MediaType: ref.MediaType,
		MimeType:  ref.MimeType,
		Format:    ref.Format,
		Duration:  ref.Duration,
	}
	writeJSON(w, http.StatusOK, stream)
}

func (s *addonServer) publicBase(r *http.Request) string {
	if s.cfg.PublicBaseURL != "" {
		return strings.TrimRight(s.cfg.PublicBaseURL, "/")
	}
	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	return scheme + "://" + r.Host
}

func (s *addonServer) proxy(w http.ResponseWriter, r *http.Request, encoded string, artwork bool, scope string) {
	ref, err := decodeRef(encoded)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	source, exists := s.sources[ref.Provider]
	if !exists || !providerInScope(scope, ref.Provider) {
		http.NotFound(w, r)
		return
	}
	ctx := r.Context()
	var response *http.Response
	if artwork {
		response, err = source.OpenArtwork(ctx, ref, r)
	} else {
		response, err = source.OpenMedia(ctx, ref, r)
	}
	if err != nil {
		http.Error(w, "media source could not open this item", http.StatusBadGateway)
		return
	}
	defer response.Body.Close()
	copyStreamResponse(w, r, response)
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func copyStreamResponse(w http.ResponseWriter, r *http.Request, response *http.Response) {
	for _, key := range []string{"Content-Type", "Content-Length", "Content-Range", "Accept-Ranges", "Last-Modified", "ETag"} {
		if value := response.Header.Get(key); value != "" {
			w.Header().Set(key, value)
		}
	}
	if w.Header().Get("Accept-Ranges") == "" {
		w.Header().Set("Accept-Ranges", "bytes")
	}
	w.WriteHeader(response.StatusCode)
	if r.Method != http.MethodHead && response.Body != nil {
		_, _ = io.Copy(w, response.Body)
	}
}

func encodeRef(ref mediaRef) string {
	bytes, _ := json.Marshal(ref)
	return base64.RawURLEncoding.EncodeToString(bytes)
}

func decodeRef(encoded string) (mediaRef, error) {
	var ref mediaRef
	bytes, err := base64.RawURLEncoding.DecodeString(encoded)
	if err != nil || len(bytes) > 4096 {
		return ref, errors.New("invalid media reference")
	}
	if err = json.Unmarshal(bytes, &ref); err != nil || ref.Provider == "" || ref.ItemID == "" {
		return mediaRef{}, errors.New("invalid media reference")
	}
	return ref, nil
}

func queryURL(base, route string, values url.Values) (string, error) {
	parsed, err := url.Parse(strings.TrimRight(base, "/") + route)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return "", errors.New("invalid media server address")
	}
	parsed.RawQuery = values.Encode()
	return parsed.String(), nil
}
