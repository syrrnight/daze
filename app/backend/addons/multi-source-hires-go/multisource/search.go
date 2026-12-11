package multisource

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

type Track struct {
	ID           string `json:"id"`
	Title        string `json:"title"`
	Artist       string `json:"artist"`
	Album        string `json:"album,omitempty"`
	Duration     int    `json:"duration,omitempty"`
	ArtworkURL   string `json:"artworkURL,omitempty"`
	Format       string `json:"format"`
	AudioQuality string `json:"audioQuality"`
	Source       string `json:"source"`
}

type monochromeSearchResponse struct {
	Tracks []struct {
		TrackID int64 `json:"trackId"`
		ID int64 `json:"id"`
		Title string `json:"title"`
		ArtistNames []string `json:"artistNames"`
		Artist struct { Name string `json:"name"` } `json:"artist"`
		Album struct { Title string `json:"title"` } `json:"album"`
		ReleaseTitle string `json:"releaseTitle"`
		Duration float64 `json:"duration"`
		Artwork string `json:"artwork"`
		Playable *bool `json:"playable"`
	} `json:"tracks"`
}

// SearchMonochrome adapts the existing catalogue index response to the add-on track contract.
func SearchMonochrome(ctx context.Context, client *http.Client, query, indexURL string) ([]Track, error) {
	query = strings.TrimSpace(query)
	if query == "" { return []Track{}, nil }
	if client == nil { client = &http.Client{Timeout: 6 * time.Second} }
	if indexURL == "" { indexURL = os.Getenv("MONOCHROME_INDEX_BASE_URL") }
	if indexURL == "" { indexURL = "https://tracks.monochrome.st" }
	base, err := url.Parse(strings.TrimRight(indexURL, "/"))
	if err != nil || base.Scheme != "https" || base.Host == "" { return nil, fmt.Errorf("invalid Monochrome index URL") }
	base.Path += "/search"
	values := base.Query()
	values.Set("q", query)
	values.Set("limit", "20")
	base.RawQuery = values.Encode()

	ctx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base.String(), nil)
	if err != nil { return nil, err }
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "aveu-hires-addon/1.0")
	resp, err := client.Do(req)
	if err != nil { return nil, fmt.Errorf("Monochrome search failed: %w", err) }
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 { return nil, fmt.Errorf("Monochrome returned HTTP %d", resp.StatusCode) }
	var payload monochromeSearchResponse
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil { return nil, fmt.Errorf("decode Monochrome response: %w", err) }

	tracks := make([]Track, 0, len(payload.Tracks))
	seen := make(map[string]struct{})
	for _, item := range payload.Tracks {
		id := item.TrackID
		if id == 0 { id = item.ID }
		if id <= 0 || strings.TrimSpace(item.Title) == "" || (item.Playable != nil && !*item.Playable) { continue }
		idText := fmt.Sprintf("mc:%d", id)
		if _, exists := seen[idText]; exists { continue }
		seen[idText] = struct{}{}
		artist := item.Artist.Name
		if len(item.ArtistNames) > 0 { artist = strings.Join(item.ArtistNames, ", ") }
		duration := int(item.Duration)
		if duration > 3600 { duration = int(item.Duration / 1000) }
		artwork := item.Artwork
		if !strings.HasPrefix(strings.ToLower(artwork), "https://") { artwork = "" }
		album := item.Album.Title
		if album == "" { album = item.ReleaseTitle }
		tracks = append(tracks, Track{ID:idText, Title:item.Title, Artist:artist, Album:album, Duration:duration, ArtworkURL:artwork, Format:"flac", AudioQuality:"LOSSLESS", Source:"Monochrome"})
		if len(tracks) == 20 { break }
	}
	return tracks, nil
}
