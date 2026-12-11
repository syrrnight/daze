package main

import (
	"context"
	"crypto/md5"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"strconv"
	"strings"
	"time"
)

type plexSource struct {
	base   string
	token  string
	client *http.Client
	stream *http.Client
}

type jellySource struct {
	id     string
	base   string
	key    string
	client *http.Client
	stream *http.Client
}

type subsonicSource struct {
	base     string
	username string
	password string
	client   *http.Client
	stream   *http.Client
}

func newLibrarySources(cfg Config, client, stream *http.Client) []mediaSource {
	var sources []mediaSource
	if cfg.PlexURL != "" && cfg.PlexToken != "" {
		sources = append(sources, &plexSource{base: cfg.PlexURL, token: cfg.PlexToken, client: client, stream: stream})
	}
	if cfg.JellyfinURL != "" && cfg.JellyfinAPIKey != "" {
		sources = append(sources, &jellySource{id: "jellyfin", base: cfg.JellyfinURL, key: cfg.JellyfinAPIKey, client: client, stream: stream})
	}
	if cfg.EmbyURL != "" && cfg.EmbyAPIKey != "" {
		sources = append(sources, &jellySource{id: "emby", base: cfg.EmbyURL, key: cfg.EmbyAPIKey, client: client, stream: stream})
	}
	if cfg.NavidromeURL != "" && cfg.NavidromeUsername != "" && cfg.NavidromePassword != "" {
		sources = append(sources, &subsonicSource{base: cfg.NavidromeURL, username: cfg.NavidromeUsername, password: cfg.NavidromePassword, client: client, stream: stream})
	}
	return sources
}

func (p *plexSource) ID() string { return "plex" }

type plexMediaContainer struct {
	Metadata []plexItem `json:"Metadata"`
}

type plexEnvelope struct {
	MediaContainer plexMediaContainer `json:"MediaContainer"`
}

type plexItem struct {
	RatingKey        string      `json:"ratingKey"`
	Title            string      `json:"title"`
	Type             string      `json:"type"`
	GrandparentTitle string      `json:"grandparentTitle"`
	ParentTitle      string      `json:"parentTitle"`
	Thumb            string      `json:"thumb"`
	ParentThumb      string      `json:"parentThumb"`
	Duration         int64       `json:"duration"`
	Media            []plexMedia `json:"Media"`
}

type plexMedia struct {
	Container string     `json:"container"`
	Bitrate   int        `json:"bitrate"`
	MimeType  string     `json:"mimeType"`
	Part      []plexPart `json:"Part"`
}

type plexPart struct {
	Key  string `json:"key"`
	Size int64  `json:"size"`
}

func (p *plexSource) Search(ctx context.Context, query string) ([]Track, error) {
	if query == "" {
		return nil, nil
	}
	path := "/search"
	values := url.Values{"query": {query}, "includeCollections": {"0"}, "includePeople": {"0"}}
	if query == "*" {
		path = "/library/recentlyAdded"
		values = url.Values{"X-Plex-Container-Size": {"50"}}
	}
	raw, err := p.apiURL(path, values)
	if err != nil {
		return nil, err
	}
	data, err := getJSON(ctx, p.client, raw, nil)
	if err != nil {
		return nil, err
	}
	var envelope plexEnvelope
	if err := json.Unmarshal(data, &envelope); err != nil {
		return nil, err
	}
	var tracks []Track
	for _, item := range envelope.MediaContainer.Metadata {
		if item.RatingKey == "" || item.Title == "" {
			continue
		}
		kind := strings.ToLower(item.Type)
		isVideo := kind == "movie" || kind == "episode" || kind == "clip" || kind == "musicvideo"
		if kind != "track" && !isVideo {
			continue
		}
		mime, format := plexItemFormat(item, isVideo)
		ref := mediaRef{Provider: p.ID(), ItemID: item.RatingKey, ArtworkID: firstNonEmpty(item.Thumb, item.ParentThumb), MediaType: mediaKind(isVideo), MimeType: mime, Format: format, Duration: float64(item.Duration) / 1000}
		artist := firstNonEmpty(item.GrandparentTitle, "Plex")
		tracks = append(tracks, Track{
			ID: encodeRef(ref), Title: item.Title, Artist: artist, Album: item.ParentTitle,
			Duration: ref.Duration, ArtworkURL: "", MediaType: ref.MediaType, MimeType: mime, Format: format,
		})
	}
	return tracks, nil
}

func (p *plexSource) OpenMedia(ctx context.Context, ref mediaRef, incoming *http.Request) (*http.Response, error) {
	item, err := p.item(ctx, ref.ItemID)
	if err != nil {
		return nil, err
	}
	if len(item.Media) == 0 || len(item.Media[0].Part) == 0 || item.Media[0].Part[0].Key == "" {
		return nil, errors.New("Plex item has no playable media part")
	}
	raw, err := p.serverPath(item.Media[0].Part[0].Key)
	if err != nil {
		return nil, err
	}
	return getUpstream(ctx, p.stream, raw, incoming.Header.Get("Range"), nil)
}

func (p *plexSource) OpenArtwork(ctx context.Context, ref mediaRef, incoming *http.Request) (*http.Response, error) {
	image := ref.ArtworkID
	if image == "" {
		item, err := p.item(ctx, ref.ItemID)
		if err != nil {
			return nil, err
		}
		image = firstNonEmpty(item.Thumb, item.ParentThumb)
	}
	if image == "" {
		return nil, errors.New("Plex item has no artwork")
	}
	raw, err := p.serverPath(image)
	if err != nil {
		return nil, err
	}
	return getUpstream(ctx, p.client, raw, incoming.Header.Get("Range"), nil)
}

func (p *plexSource) item(ctx context.Context, id string) (plexItem, error) {
	if !safeSegment(id) {
		return plexItem{}, errors.New("invalid Plex item ID")
	}
	raw, err := p.apiURL("/library/metadata/"+url.PathEscape(id), url.Values{"includeMedia": {"1"}})
	if err != nil {
		return plexItem{}, err
	}
	data, err := getJSON(ctx, p.client, raw, nil)
	if err != nil {
		return plexItem{}, err
	}
	var envelope plexEnvelope
	if err := json.Unmarshal(data, &envelope); err != nil {
		return plexItem{}, err
	}
	if len(envelope.MediaContainer.Metadata) == 0 {
		return plexItem{}, errors.New("Plex item not found")
	}
	return envelope.MediaContainer.Metadata[0], nil
}

func (p *plexSource) apiURL(route string, values url.Values) (string, error) {
	values = cloneValues(values)
	values.Set("X-Plex-Token", p.token)
	return queryURL(p.base, route, values)
}

func (p *plexSource) serverPath(raw string) (string, error) {
	base, err := url.Parse(p.base)
	if err != nil {
		return "", err
	}
	item, err := url.Parse(raw)
	if err != nil {
		return "", err
	}
	if item.IsAbs() {
		if !strings.EqualFold(item.Scheme, base.Scheme) || !strings.EqualFold(item.Host, base.Host) {
			return "", errors.New("Plex returned a media path outside its configured server")
		}
	} else {
		item = base.ResolveReference(item)
	}
	query := item.Query()
	query.Set("X-Plex-Token", p.token)
	item.RawQuery = query.Encode()
	return item.String(), nil
}

func plexItemFormat(item plexItem, isVideo bool) (mime, format string) {
	if len(item.Media) > 0 {
		format = strings.TrimPrefix(strings.ToLower(item.Media[0].Container), ".")
		mime = item.Media[0].MimeType
	}
	if mime == "" && format != "" {
		if isVideo {
			mime = "video/" + format
		} else if format == "flac" {
			mime = "audio/flac"
		} else {
			mime = "audio/" + format
		}
	}
	return mime, format
}

func (j *jellySource) ID() string { return j.id }

type jellyItems struct {
	Items []jellyItem `json:"Items"`
}

type jellyItem struct {
	ID                   string            `json:"Id"`
	Name                 string            `json:"Name"`
	Type                 string            `json:"Type"`
	Album                string            `json:"Album"`
	AlbumArtist          string            `json:"AlbumArtist"`
	Artists              []string          `json:"Artists"`
	RunTimeTicks         int64             `json:"RunTimeTicks"`
	Container            string            `json:"Container"`
	ImageTags            map[string]string `json:"ImageTags"`
	AlbumPrimaryImageTag string            `json:"AlbumPrimaryImageTag"`
}

func (j *jellySource) Search(ctx context.Context, query string) ([]Track, error) {
	if query == "" {
		return nil, nil
	}
	values := url.Values{
		"Recursive": {"true"}, "Limit": {"50"},
		"IncludeItemTypes": {"Audio,MusicVideo,Movie,Episode"},
		"Fields":           {"MediaSources,Path"},
	}
	if query == "*" {
		values.Set("SortBy", "DateCreated")
		values.Set("SortOrder", "Descending")
	} else {
		values.Set("searchTerm", query)
	}
	raw, err := queryURL(j.base, "/Items", values)
	if err != nil {
		return nil, err
	}
	data, err := getJSON(ctx, j.client, raw, j.authHeaders())
	if err != nil {
		return nil, err
	}
	var response jellyItems
	if err := json.Unmarshal(data, &response); err != nil {
		return nil, err
	}
	var tracks []Track
	for _, item := range response.Items {
		if item.ID == "" || item.Name == "" {
			continue
		}
		kind := strings.ToLower(item.Type)
		isVideo := kind == "musicvideo" || kind == "movie" || kind == "episode" || kind == "video"
		isAudio := kind == "audio" || kind == "musicalbumtrack"
		if !isVideo && !isAudio {
			continue
		}
		mediaType := mediaKind(isVideo)
		format := strings.ToLower(strings.Trim(item.Container, "."))
		mime := mimeFromFormat(format, isVideo)
		art := ""
		if item.ImageTags["Primary"] != "" {
			art = "primary"
		} else if item.AlbumPrimaryImageTag != "" {
			art = "album"
		}
		artist := firstNonEmpty(item.AlbumArtist, strings.Join(item.Artists, ", "), "Jellyfin")
		seconds := float64(item.RunTimeTicks) / 10_000_000
		ref := mediaRef{Provider: j.id, ItemID: item.ID, ArtworkID: art, MediaType: mediaType, MimeType: mime, Format: format, Duration: seconds}
		tracks = append(tracks, Track{
			ID: encodeRef(ref), Title: item.Name, Artist: artist, Album: item.Album,
			Duration: seconds, MediaType: mediaType, MimeType: mime, Format: format,
		})
	}
	return tracks, nil
}

func (j *jellySource) OpenMedia(ctx context.Context, ref mediaRef, incoming *http.Request) (*http.Response, error) {
	if !safeSegment(ref.ItemID) {
		return nil, errors.New("invalid media item ID")
	}
	route := "/Audio/" + url.PathEscape(ref.ItemID) + "/stream"
	if ref.MediaType == "video" {
		route = "/Videos/" + url.PathEscape(ref.ItemID) + "/stream"
	}
	values := url.Values{"static": {"true"}}
	raw, err := queryURL(j.base, route, values)
	if err != nil {
		return nil, err
	}
	return getUpstream(ctx, j.stream, raw, incoming.Header.Get("Range"), j.authHeaders())
}

func (j *jellySource) OpenArtwork(ctx context.Context, ref mediaRef, incoming *http.Request) (*http.Response, error) {
	if !safeSegment(ref.ItemID) {
		return nil, errors.New("invalid media item ID")
	}
	route := "/Items/" + url.PathEscape(ref.ItemID) + "/Images/Primary"
	if ref.ArtworkID == "album" {
		route = "/Items/" + url.PathEscape(ref.ItemID) + "/Images/Primary"
	}
	raw, err := queryURL(j.base, route, nil)
	if err != nil {
		return nil, err
	}
	return getUpstream(ctx, j.client, raw, incoming.Header.Get("Range"), j.authHeaders())
}

func (j *jellySource) authHeaders() http.Header {
	header := make(http.Header)
	header.Set("X-Emby-Token", j.key)
	return header
}

func (s *subsonicSource) ID() string { return "navidrome" }

type subsonicEnvelope struct {
	Response struct {
		Status       string          `json:"status"`
		SearchResult json.RawMessage `json:"searchResult3"`
		Error        *struct {
			Code    int    `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	} `json:"subsonic-response"`
}

type subsonicResult struct {
	Song json.RawMessage `json:"song"`
}

type subsonicSong struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	Artist      string `json:"artist"`
	Album       string `json:"album"`
	Duration    int    `json:"duration"`
	CoverArt    string `json:"coverArt"`
	Suffix      string `json:"suffix"`
	ContentType string `json:"contentType"`
	BitRate     int    `json:"bitRate"`
}

func (s *subsonicSource) Search(ctx context.Context, query string) ([]Track, error) {
	if query == "" {
		return nil, nil
	}
	values := s.authValues()
	if query == "*" {
		// Navidrome accepts an empty search3 query for library-browse results.
		query = ""
	}
	values.Set("query", query)
	values.Set("songCount", "50")
	values.Set("albumCount", "0")
	values.Set("artistCount", "0")
	raw, err := queryURL(s.base, "/rest/search3.view", values)
	if err != nil {
		return nil, err
	}
	data, err := getJSON(ctx, s.client, raw, nil)
	if err != nil {
		return nil, err
	}
	var envelope subsonicEnvelope
	if err := json.Unmarshal(data, &envelope); err != nil {
		return nil, err
	}
	if envelope.Response.Error != nil {
		return nil, errors.New("Subsonic server rejected the request")
	}
	var result subsonicResult
	if err := json.Unmarshal(envelope.Response.SearchResult, &result); err != nil {
		return nil, err
	}
	songs, err := decodeSubsonicSongs(result.Song)
	if err != nil {
		return nil, err
	}
	tracks := make([]Track, 0, len(songs))
	for _, song := range songs {
		if song.ID == "" || song.Title == "" {
			continue
		}
		format := strings.ToLower(song.Suffix)
		mime := song.ContentType
		if mime == "" {
			mime = mimeFromFormat(format, false)
		}
		ref := mediaRef{Provider: s.ID(), ItemID: song.ID, ArtworkID: song.CoverArt, MediaType: "audio", MimeType: mime, Format: format, Duration: float64(song.Duration)}
		tracks = append(tracks, Track{
			ID: encodeRef(ref), Title: song.Title, Artist: song.Artist, Album: song.Album,
			Duration: float64(song.Duration), ArtworkURL: "", MediaType: "audio", MimeType: mime,
			Format: format, AudioQuality: strconv.Itoa(song.BitRate) + " kbps",
		})
	}
	return tracks, nil
}

func (s *subsonicSource) OpenMedia(ctx context.Context, ref mediaRef, incoming *http.Request) (*http.Response, error) {
	if !safeSegment(ref.ItemID) {
		return nil, errors.New("invalid Subsonic item ID")
	}
	values := s.authValues()
	values.Set("id", ref.ItemID)
	values.Del("f")
	raw, err := queryURL(s.base, "/rest/stream.view", values)
	if err != nil {
		return nil, err
	}
	return getUpstream(ctx, s.stream, raw, incoming.Header.Get("Range"), nil)
}

func (s *subsonicSource) OpenArtwork(ctx context.Context, ref mediaRef, incoming *http.Request) (*http.Response, error) {
	if ref.ArtworkID == "" || !safeSegment(ref.ArtworkID) {
		return nil, errors.New("Subsonic item has no artwork")
	}
	values := s.authValues()
	values.Set("id", ref.ArtworkID)
	values.Set("size", "512")
	raw, err := queryURL(s.base, "/rest/getCoverArt.view", values)
	if err != nil {
		return nil, err
	}
	return getUpstream(ctx, s.client, raw, incoming.Header.Get("Range"), nil)
}

func (s *subsonicSource) authValues() url.Values {
	bytes := make([]byte, 12)
	_, _ = rand.Read(bytes)
	salt := hex.EncodeToString(bytes)
	digest := md5.Sum([]byte(s.password + salt))
	values := url.Values{
		"u": {s.username}, "t": {hex.EncodeToString(digest[:])}, "s": {salt},
		"v": {"1.16.1"}, "c": {"daze"}, "f": {"json"},
	}
	return values
}

func decodeSubsonicSongs(raw json.RawMessage) ([]subsonicSong, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return nil, nil
	}
	var rows []subsonicSong
	if err := json.Unmarshal(raw, &rows); err == nil {
		return rows, nil
	}
	var row subsonicSong
	if err := json.Unmarshal(raw, &row); err != nil {
		return nil, err
	}
	return []subsonicSong{row}, nil
}

func getJSON(ctx context.Context, client *http.Client, raw string, headers http.Header) ([]byte, error) {
	response, err := getUpstream(ctx, client, raw, "", headers)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return nil, fmt.Errorf("media server returned HTTP %d", response.StatusCode)
	}
	limited := io.LimitReader(response.Body, 2*1024*1024+1)
	data, err := io.ReadAll(limited)
	if err != nil {
		return nil, err
	}
	if len(data) > 2*1024*1024 {
		return nil, errors.New("media server response was too large")
	}
	return data, nil
}

func getUpstream(ctx context.Context, client *http.Client, raw, byteRange string, headers http.Header) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, raw, nil)
	if err != nil {
		return nil, err
	}
	if byteRange != "" {
		req.Header.Set("Range", byteRange)
	}
	req.Header.Set("Accept", "*/*")
	for key, values := range headers {
		for _, value := range values {
			req.Header.Add(key, value)
		}
	}
	return client.Do(req)
}

func cloneValues(values url.Values) url.Values {
	copy := make(url.Values, len(values))
	for key, entries := range values {
		copy[key] = append([]string(nil), entries...)
	}
	return copy
}

func joinServerPath(base, route string) (string, error) {
	parsed, err := url.Parse(strings.TrimRight(base, "/") + "/" + strings.TrimLeft(route, "/"))
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return "", errors.New("invalid media server URL")
	}
	return parsed.String(), nil
}

func safeSegment(value string) bool {
	return value != "" && value != "." && value != ".." && !strings.ContainsAny(value, "/\\\x00?#")
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

func mediaKind(video bool) string {
	if video {
		return "video"
	}
	return "audio"
}

func mimeFromFormat(format string, video bool) string {
	format = strings.ToLower(strings.Trim(strings.TrimSpace(format), "."))
	if format == "" {
		if video {
			return "video/mp4"
		}
		return "application/octet-stream"
	}
	if format == "m4a" || format == "mp4" {
		if video {
			return "video/mp4"
		}
		return "audio/mp4"
	}
	if format == "flac" {
		return "audio/flac"
	}
	if format == "mp3" {
		return "audio/mpeg"
	}
	if format == "m3u8" {
		if video {
			return "application/vnd.apple.mpegurl"
		}
		return "application/vnd.apple.mpegurl"
	}
	if video {
		return "video/" + format
	}
	return "audio/" + format
}

func plexPath(route string) string { return path.Clean("/" + route) }

func parsePositiveInt64(value string) int64 {
	parsed, _ := strconv.ParseInt(value, 10, 64)
	if parsed < 0 {
		return 0
	}
	return parsed
}

func durationSeconds(milliseconds int64) float64 {
	if milliseconds <= 0 {
		return 0
	}
	return float64(milliseconds) / float64(time.Second/time.Millisecond)
}
