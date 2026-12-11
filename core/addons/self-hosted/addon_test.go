package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type testSource struct {
	sourceID  string
	track     Track
	lastRange string
}

func (s *testSource) ID() string {
	if s.sourceID != "" {
		return s.sourceID
	}
	return "test"
}

func (s *testSource) Search(_ context.Context, _ string) ([]Track, error) {
	return []Track{s.track}, nil
}

func (s *testSource) OpenMedia(_ context.Context, _ mediaRef, request *http.Request) (*http.Response, error) {
	s.lastRange = request.Header.Get("Range")
	return &http.Response{
		StatusCode: http.StatusPartialContent,
		Header:     http.Header{"Content-Type": {"video/mp4"}, "Content-Range": {"bytes 2-5/8"}, "Accept-Ranges": {"bytes"}},
		Body:       io.NopCloser(strings.NewReader("cdef")),
	}, nil
}

func (s *testSource) OpenArtwork(context.Context, mediaRef, *http.Request) (*http.Response, error) {
	return nil, os.ErrNotExist
}

func TestAddonRoutesRequireTokenAndReturnManifest(t *testing.T) {
	token := strings.Repeat("a", 32)
	server := &addonServer{cfg: Config{AccessToken: token}, sources: map[string]mediaSource{"test": &testSource{}}}

	unauthorized := httptest.NewRecorder()
	server.ServeHTTP(unauthorized, httptest.NewRequest(http.MethodGet, "/wrong/manifest.json", nil))
	if unauthorized.Code != http.StatusNotFound {
		t.Fatalf("unauthorized status = %d, want 404", unauthorized.Code)
	}

	response := httptest.NewRecorder()
	server.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/"+token+"/manifest.json", nil))
	if response.Code != http.StatusOK {
		t.Fatalf("manifest status = %d, want 200", response.Code)
	}
	var got manifest
	if err := json.Unmarshal(response.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.ID != "daze-self-hosted" || got.Name == "" || len(got.Resources) != 2 {
		t.Fatalf("unexpected manifest: %#v", got)
	}
}

func TestAccessTokenMustBeURLSafeAndLongEnough(t *testing.T) {
	for _, token := range []string{
		"too-short",
		strings.Repeat("a", 129),
		strings.Repeat("a", 24) + "/nested",
		strings.Repeat("a", 24) + "?query",
		strings.Repeat("a", 24) + " space",
	} {
		if validAccessToken(token) {
			t.Errorf("invalid access token accepted: %q", token)
		}
	}
	if !validAccessToken(strings.Repeat("a", 24) + "_-09") {
		t.Fatal("valid URL-safe access token rejected")
	}
}

func TestSearchAndVideoRangeProxy(t *testing.T) {
	token := strings.Repeat("b", 32)
	ref := mediaRef{Provider: "test", ItemID: "movie-7", MediaType: "video", MimeType: "video/mp4", Format: "mp4", Duration: 12}
	source := &testSource{track: Track{ID: encodeRef(ref), Title: "Short film", MediaType: "video", MimeType: "video/mp4"}}
	server := &addonServer{cfg: Config{AccessToken: token}, sources: map[string]mediaSource{"test": source}}

	search := httptest.NewRecorder()
	server.ServeHTTP(search, httptest.NewRequest(http.MethodGet, "/"+token+"/search?q=film", nil))
	if search.Code != http.StatusOK || !strings.Contains(search.Body.String(), `"mediaType":"video"`) {
		t.Fatalf("video search response = %d %s", search.Code, search.Body.String())
	}

	rangeRequest := httptest.NewRequest(http.MethodGet, "/"+token+"/media/"+encodeRef(ref), nil)
	rangeRequest.Header.Set("Range", "bytes=2-5")
	stream := httptest.NewRecorder()
	server.ServeHTTP(stream, rangeRequest)
	if stream.Code != http.StatusPartialContent || stream.Body.String() != "cdef" {
		t.Fatalf("range response = %d %q", stream.Code, stream.Body.String())
	}
	if source.lastRange != "bytes=2-5" {
		t.Fatalf("upstream range = %q", source.lastRange)
	}
}

func TestScopedAddonSourcesCanBeEnabledIndependently(t *testing.T) {
	token := strings.Repeat("s", 32)
	plexRef := mediaRef{Provider: "plex", ItemID: "movie-7", MediaType: "video", MimeType: "video/mp4"}
	telegramRef := mediaRef{Provider: "telegram", ItemID: "telegram-file", MediaType: "video", MimeType: "video/mp4"}
	plex := &testSource{sourceID: "plex", track: Track{ID: encodeRef(plexRef), Title: "Library clip", MediaType: "video"}}
	telegram := &testSource{sourceID: "telegram", track: Track{ID: encodeRef(telegramRef), Title: "Private clip", MediaType: "video"}}
	server := &addonServer{cfg: Config{AccessToken: token}, sources: map[string]mediaSource{
		"plex": plex, "telegram": telegram, "internet-archive": &testSource{sourceID: "internet-archive"},
	}}

	search := httptest.NewRecorder()
	server.ServeHTTP(search, httptest.NewRequest(http.MethodGet, "/"+token+"/self-hosted/search?q=clip", nil))
	if search.Code != http.StatusOK || !strings.Contains(search.Body.String(), "Library clip") || strings.Contains(search.Body.String(), "Private clip") {
		t.Fatalf("scoped library search = %d %s", search.Code, search.Body.String())
	}

	stream := httptest.NewRecorder()
	server.ServeHTTP(stream, httptest.NewRequest(http.MethodGet, "/"+token+"/telegram/stream/"+encodeRef(plexRef), nil))
	if stream.Code != http.StatusNotFound {
		t.Fatalf("cross-scope stream status = %d, want 404", stream.Code)
	}

	for scope, expectedID := range map[string]string{
		"multi-source":     "daze-multi-source",
		"internet-archive": "daze-internet-archive",
		"telegram":         "daze-telegram",
		"self-hosted":      "daze-self-hosted",
	} {
		response := httptest.NewRecorder()
		server.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/"+token+"/"+scope+"/manifest.json", nil))
		var got manifest
		if response.Code != http.StatusOK || json.Unmarshal(response.Body.Bytes(), &got) != nil || got.ID != expectedID {
			t.Fatalf("%s manifest = %d %#v", scope, response.Code, got)
		}
		if !strings.HasPrefix(got.Name, "daze ") {
			t.Fatalf("%s manifest name = %q", scope, got.Name)
		}
	}
}

func TestInternetArchiveSearchStreamsAudioAndSkipsPrivateFiles(t *testing.T) {
	archive := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/advancedsearch.php":
			if !strings.Contains(r.URL.Query().Get("q"), "mediatype:audio") {
				t.Errorf("archive query = %q", r.URL.Query().Get("q"))
			}
			writeJSON(w, http.StatusOK, map[string]any{"response": map[string]any{"docs": []any{
				map[string]any{"identifier": "sample-album", "title": "Sample album", "creator": []string{"Sample artist"}},
			}}})
		case "/metadata/sample-album":
			writeJSON(w, http.StatusOK, map[string]any{
				"metadata": map[string]any{"title": "Sample album", "creator": []string{"Sample artist"}, "album": "Archive record"},
				"files": []any{
					map[string]any{"name": "01-song.flac", "title": "First song", "format": "Flac", "length": "180"},
					map[string]any{"name": "cover.jpg", "format": "JPEG"},
					map[string]any{"name": "private.mp3", "format": "MP3", "private": true},
				},
			})
		case "/download/sample-album/01-song.flac":
			if got := r.Header.Get("Range"); got != "bytes=0-3" {
				t.Errorf("range header = %q", got)
			}
			w.Header().Set("Content-Type", "audio/flac")
			w.Header().Set("Content-Range", "bytes 0-3/4")
			w.WriteHeader(http.StatusPartialContent)
			_, _ = w.Write([]byte("flac"))
		case "/services/img/sample-album":
			w.Header().Set("Content-Type", "image/jpeg")
			_, _ = w.Write([]byte("image"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer archive.Close()

	source := &internetArchiveSource{base: archive.URL, client: archive.Client()}
	tracks, err := source.Search(context.Background(), "song")
	if err != nil {
		t.Fatal(err)
	}
	if len(tracks) != 1 || tracks[0].Title != "First song" || tracks[0].Artist != "Sample artist" || tracks[0].Format != "flac" {
		t.Fatalf("archive tracks = %#v", tracks)
	}
	ref, err := decodeRef(tracks[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodGet, "http://daze.local/media", nil)
	request.Header.Set("Range", "bytes=0-3")
	response, err := source.OpenMedia(context.Background(), ref, request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	data, err := io.ReadAll(response.Body)
	if err != nil || response.StatusCode != http.StatusPartialContent || string(data) != "flac" {
		t.Fatalf("archive stream = %d %q (%v)", response.StatusCode, data, err)
	}
	artwork, err := source.OpenArtwork(context.Background(), ref, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer artwork.Body.Close()
	if artwork.Header.Get("Content-Type") != "image/jpeg" {
		t.Fatalf("artwork content type = %q", artwork.Header.Get("Content-Type"))
	}
}

func TestTelegramSearchOnlyAdvertisesArtworkWhenPresent(t *testing.T) {
	token := strings.Repeat("c", 32)
	ref := mediaRef{Provider: "telegram", ItemID: "telegram-file", MediaType: "video", MimeType: "video/mp4"}
	source := &testSource{track: Track{ID: encodeRef(ref), Title: "Private video", MediaType: "video"}}
	server := &addonServer{cfg: Config{AccessToken: token}, sources: map[string]mediaSource{"telegram": source}}
	response := httptest.NewRecorder()
	server.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/"+token+"/search?q=private", nil))
	if response.Code != http.StatusOK {
		t.Fatalf("search status = %d", response.Code)
	}
	if strings.Contains(response.Body.String(), "artworkURL") {
		t.Fatalf("search advertised missing artwork: %s", response.Body.String())
	}
}

func TestTelegramItemFromMessageSupportsAudioAndVideo(t *testing.T) {
	tests := []struct {
		name string
		msg  telegramMessage
		kind string
	}{
		{
			name: "audio metadata",
			msg: telegramMessage{Audio: &telegramFile{
				FileID: "file-a", FileUniqueID: "unique-a", Title: "Track", Performer: "Artist", Album: "Album",
				MimeType: "audio/flac", FileName: "track.flac", Duration: 90,
			}},
			kind: "audio",
		},
		{
			name: "video document",
			msg: telegramMessage{Document: &telegramFile{
				FileID: "file-v", FileUniqueID: "unique-v", MimeType: "video/mp4", FileName: "clip.mp4", Duration: 30,
			}},
			kind: "video",
		},
		{
			name: "video extension",
			msg: telegramMessage{Document: &telegramFile{
				FileID: "file-v2", FileUniqueID: "unique-v2", FileName: "clip.mkv",
			}},
			kind: "video",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, ok := telegramItemFromMessage(&test.msg)
			if !ok || got.MediaType != test.kind {
				t.Fatalf("item = %#v, accepted=%v; want %q", got, ok, test.kind)
			}
			if got.ID == "" || got.Title == "" {
				t.Fatalf("missing identity/title: %#v", got)
			}
		})
	}
	unsupported := telegramMessage{Document: &telegramFile{FileID: "file-x", FileUniqueID: "unique-x", FileName: "notes.txt"}}
	if _, ok := telegramItemFromMessage(&unsupported); ok {
		t.Fatal("unsupported document was accepted")
	}
}

func TestTelegramWildcardSearchReturnsNewestMedia(t *testing.T) {
	library := &telegramLibrary{state: telegramState{Items: []telegramItem{
		{ID: "older", FileID: "older-file", FileUniqueID: "older-unique", Title: "Older clip", AddedAt: 1, MediaType: "video"},
		{ID: "newer", FileID: "newer-file", FileUniqueID: "newer-unique", Title: "Newest song", AddedAt: 2, MediaType: "audio"},
	}}}
	tracks, err := library.Search(context.Background(), "*")
	if err != nil {
		t.Fatal(err)
	}
	if len(tracks) != 2 || tracks[0].Title != "Newest song" || tracks[1].Title != "Older clip" {
		t.Fatalf("wildcard results = %#v", tracks)
	}
}

func TestLocalFileResponseHandlesRanges(t *testing.T) {
	filename := filepath.Join(t.TempDir(), "media.bin")
	if err := os.WriteFile(filename, []byte("abcdefgh"), 0o600); err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name       string
		rangeValue string
		status     int
		body       string
		content    string
	}{
		{name: "bounded", rangeValue: "bytes=2-5", status: http.StatusPartialContent, body: "cdef", content: "bytes 2-5/8"},
		{name: "suffix", rangeValue: "bytes=-3", status: http.StatusPartialContent, body: "fgh", content: "bytes 5-7/8"},
		{name: "invalid", rangeValue: "bytes=80-90", status: http.StatusRequestedRangeNotSatisfiable, content: "bytes */8"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodGet, "http://localhost/media", nil)
			request.Header.Set("Range", test.rangeValue)
			response, err := localFileResponse(filename, "video/mp4", request)
			if err != nil {
				t.Fatal(err)
			}
			defer response.Body.Close()
			data, err := io.ReadAll(response.Body)
			if err != nil {
				t.Fatal(err)
			}
			if response.StatusCode != test.status || string(data) != test.body {
				t.Fatalf("response = %d %q", response.StatusCode, data)
			}
			if test.content != "" && response.Header.Get("Content-Range") != test.content {
				t.Fatalf("Content-Range = %q, want %q", response.Header.Get("Content-Range"), test.content)
			}
		})
	}
}

func TestPlexRejectsMediaHostOutsideConfiguredServer(t *testing.T) {
	plex := &plexSource{base: "https://plex.example:32400", token: "secret"}
	if _, err := plex.serverPath("https://attacker.example/movie.mp4"); err == nil {
		t.Fatal("external media host was accepted")
	}
	resolved, err := plex.serverPath("/library/parts/1/file.mp4")
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := url.Parse(resolved)
	if err != nil {
		t.Fatal(err)
	}
	if parsed.Host != "plex.example:32400" || parsed.Query().Get("X-Plex-Token") != "secret" {
		t.Fatalf("resolved path = %s", resolved)
	}
}

func TestRecentSearchUsesRecentEndpointsForConfiguredLibraries(t *testing.T) {
	tests := []struct {
		name     string
		handler  http.HandlerFunc
		searcher func(*httptest.Server) func(context.Context) ([]Track, error)
	}{
		{
			name: "Plex",
			handler: func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/library/recentlyAdded" {
					t.Errorf("Plex recent route = %q", r.URL.Path)
				}
				w.Header().Set("Content-Type", "application/json")
				io.WriteString(w, `{"MediaContainer":{"Metadata":[{"ratingKey":"1","title":"Recent","type":"track","Media":[{"container":"flac","mimeType":"audio/flac"}]}]}}`)
			},
			searcher: func(server *httptest.Server) func(context.Context) ([]Track, error) {
				source := &plexSource{base: server.URL, token: "test", client: server.Client()}
				return func(ctx context.Context) ([]Track, error) { return source.Search(ctx, "*") }
			},
		},
		{
			name: "Jellyfin",
			handler: func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/Items" || r.URL.Query().Get("SortBy") != "DateCreated" || r.URL.Query().Get("searchTerm") != "" {
					t.Errorf("Jellyfin recent request = %s", r.URL.String())
				}
				w.Header().Set("Content-Type", "application/json")
				io.WriteString(w, `{"Items":[{"Id":"1","Name":"Recent","Type":"Audio","Container":"flac"}]}`)
			},
			searcher: func(server *httptest.Server) func(context.Context) ([]Track, error) {
				source := &jellySource{id: "jellyfin", base: server.URL, key: "test", client: server.Client()}
				return func(ctx context.Context) ([]Track, error) { return source.Search(ctx, "*") }
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			server := httptest.NewServer(test.handler)
			defer server.Close()
			tracks, err := test.searcher(server)(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			if len(tracks) != 1 || tracks[0].Title != "Recent" {
				t.Fatalf("recent tracks = %#v", tracks)
			}
		})
	}
}
