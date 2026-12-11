package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/syrrnight/daze/hires-addon/config"
	"github.com/syrrnight/daze/hires-addon/contract"
	"github.com/syrrnight/daze/hires-addon/quality"
)

// Tidal provides authenticated catalogue search and refresh-token support.
type Tidal struct {
	settings config.Settings
	client *http.Client
	mu sync.Mutex
}

func NewTidal(settings config.Settings, client *http.Client) *Tidal {
	if client == nil {
		client = &http.Client{Timeout: time.Duration(settings.QobuzTimeoutSeconds * float64(time.Second))}
	}
	return &Tidal{settings: settings, client: client}
}

func (t *Tidal) Search(ctx context.Context, query, tier string, limit int) ([]contract.Track, error) {
	query = strings.TrimSpace(query)
	if query == "" { return []contract.Track{}, nil }
	if len(query) > 200 { return nil, fmt.Errorf("search query is too long") }
	if limit < 1 { limit = t.settings.SearchLimit }
	if limit > 50 { limit = 50 }
	if err := t.ensureToken(ctx); err != nil { return nil, err }

	params := url.Values{"query": {query}, "limit": {strconv.Itoa(limit)}, "offset": {"0"}}
	body, status, err := t.request(ctx, "search/tracks", params)
	if err != nil { return nil, err }
	if status == http.StatusUnauthorized {
		if err := t.refresh(ctx); err != nil { return nil, fmt.Errorf("Tidal authorization failed: %w", err) }
		body, status, err = t.request(ctx, "search/tracks", params)
		if err != nil { return nil, err }
	}
	if status == http.StatusTooManyRequests { return nil, fmt.Errorf("Tidal rate limit reached") }
	if status < 200 || status >= 300 { return nil, fmt.Errorf("Tidal returned HTTP %d", status) }

	items, _ := body["items"].([]any)
	tracks := make([]contract.Track, 0, len(items))
	for _, raw := range items {
		item, ok := raw.(map[string]any)
		if !ok { continue }
		track, ok := mapTidalTrack(item, tier)
		if ok { tracks = append(tracks, track) }
	}
	return tracks, nil
}

func (t *Tidal) ensureToken(ctx context.Context) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.settings.TidalAccessToken != "" && (t.settings.TidalTokenExpiresAt == 0 || time.Now().Unix() < t.settings.TidalTokenExpiresAt-120) {
		return nil
	}
	if t.settings.TidalRefreshToken == "" { return fmt.Errorf("Tidal access token is not configured or has expired") }
	return t.refreshLocked(ctx)
}

func (t *Tidal) refresh(ctx context.Context) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.refreshLocked(ctx)
}

func (t *Tidal) refreshLocked(ctx context.Context) error {
	if t.settings.TidalRefreshToken == "" || t.settings.TidalClientSecret == "" {
		return fmt.Errorf("Tidal refresh token and client secret are required")
	}
	endpoint, err := url.Parse(t.settings.TidalAuthBaseURL + "/token")
	if err != nil || endpoint.Scheme != "https" || endpoint.Host == "" { return fmt.Errorf("invalid Tidal auth URL") }
	form := url.Values{
		"grant_type": {"refresh_token"},
		"refresh_token": {t.settings.TidalRefreshToken},
		"client_id": {t.settings.TidalClientID},
		"client_secret": {t.settings.TidalClientSecret},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint.String(), strings.NewReader(form.Encode()))
	if err != nil { return err }
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	resp, err := t.client.Do(req)
	if err != nil { return fmt.Errorf("Tidal token refresh failed: %w", err) }
	defer resp.Body.Close()
	var payload struct {
		AccessToken string `json:"access_token"`
		RefreshToken string `json:"refresh_token"`
		ExpiresIn int64 `json:"expires_in"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil { return fmt.Errorf("invalid Tidal token response: %w", err) }
	if resp.StatusCode != http.StatusOK || payload.AccessToken == "" { return fmt.Errorf("Tidal token refresh rejected (HTTP %d)", resp.StatusCode) }
	t.settings.TidalAccessToken = payload.AccessToken
	if payload.RefreshToken != "" { t.settings.TidalRefreshToken = payload.RefreshToken }
	if payload.ExpiresIn <= 0 { payload.ExpiresIn = 86400 }
	t.settings.TidalTokenExpiresAt = time.Now().Unix() + payload.ExpiresIn
	return nil
}

func (t *Tidal) request(ctx context.Context, path string, params url.Values) (map[string]any, int, error) {
	base, err := url.Parse(strings.TrimRight(t.settings.TidalAPIBaseURL, "/") + "/" + strings.TrimLeft(path, "/"))
	if err != nil || base.Scheme != "https" || base.Host == "" || base.User != nil { return nil, 0, fmt.Errorf("invalid Tidal API URL") }
	values := base.Query()
	values.Set("countryCode", t.settings.TidalCountryCode)
	for key, entries := range params { for _, value := range entries { values.Add(key, value) } }
	base.RawQuery = values.Encode()

	t.mu.Lock()
	token := t.settings.TidalAccessToken
	t.mu.Unlock()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base.String(), nil)
	if err != nil { return nil, 0, err }
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Authorization", "Bearer " + token)
	resp, err := t.client.Do(req)
	if err != nil { return nil, 0, fmt.Errorf("Tidal request failed: %w", err) }
	defer resp.Body.Close()
	var body map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil { return nil, resp.StatusCode, fmt.Errorf("invalid Tidal response: %w", err) }
	return body, resp.StatusCode, nil
}

func mapTidalTrack(item map[string]any, tier string) (contract.Track, bool) {
	id := strings.TrimSpace(fmt.Sprint(item["id"]))
	title := stringField(item, "title")
	if id == "" || id == "<nil>" || title == "" || item["allowStreaming"] == false || item["streamReady"] == false { return contract.Track{}, false }
	if version := stringField(item, "version"); version != "" && !strings.Contains(strings.ToLower(title), strings.ToLower(version)) { title += " (" + version + ")" }

	artist := ""
	if a, ok := item["artist"].(map[string]any); ok { artist = stringField(a, "name") }
	if artist == "" {
		if artists, ok := item["artists"].([]any); ok {
			names := make([]string, 0, len(artists))
			for _, raw := range artists { if a, ok := raw.(map[string]any); ok { if name := stringField(a, "name"); name != "" { names = append(names, name) } } }
			artist = strings.Join(names, ", ")
		}
	}
	album, _ := item["album"].(map[string]any)
	artwork := tidalCover(stringField(album, "cover"))
	duration := intField(item, "duration")
	audioQuality := strings.ToUpper(stringField(item, "audioQuality"))
	if audioQuality == "" { audioQuality = "LOSSLESS" }
	hires := audioQuality == "HI_RES_LOSSLESS" || audioQuality == "HIRES_LOSSLESS" || audioQuality == "HI_RES"
	if metadata, ok := item["mediaMetadata"].(map[string]any); ok {
		if tags, ok := metadata["tags"].([]any); ok { for _, tag := range tags { if strings.EqualFold(fmt.Sprint(tag), "HIRES_LOSSLESS") || strings.EqualFold(fmt.Sprint(tag), "HI_RES_LOSSLESS") { hires = true } } }
	}
	atmos := false
	modes := []string{"STEREO"}
	if rawModes, ok := item["audioModes"].([]any); ok && len(rawModes) > 0 {
		modes = modes[:0]
		for _, raw := range rawModes { if mode := strings.ToUpper(strings.TrimSpace(fmt.Sprint(raw))); mode != "" { modes = append(modes, mode); if mode == "DOLBY_ATMOS" { atmos = true } } }
		if len(modes) == 0 { modes = []string{"STEREO"} }
	}
	format, label := quality.SearchLabels(hires, tier, atmos)
	track := contract.Track{ID: "tidal:" + id, Title: title, Artist: artist, Album: stringField(album, "title"), Format: format, AudioQuality: label, AudioModes: modes}
	mode := modes[0]
	track.AudioMode = &mode
	if duration > 0 { seconds := float64(duration); track.Duration = &seconds }
	if artwork != "" { track.ArtworkURL = &artwork; track.AlbumArtworkURL = &artwork }
	if isrc := stringField(item, "isrc"); isrc != "" { track.ISRC = &isrc }
	return track, true
}

func tidalCover(uuid string) string {
	uuid = strings.TrimSpace(strings.ReplaceAll(uuid, "-", "/"))
	if uuid == "" { return "" }
	return "https://resources.tidal.com/images/" + uuid + "/640x640.jpg"
}
