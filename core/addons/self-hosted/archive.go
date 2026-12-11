package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"strconv"
	"strings"
	"sync"
)

const archiveSearchLimit = 12
const archiveTrackLimit = 40

type internetArchiveSource struct {
	base   string
	client *http.Client
}

func newInternetArchiveSource(client *http.Client) *internetArchiveSource {
	return &internetArchiveSource{base: "https://archive.org", client: client}
}

func (s *internetArchiveSource) ID() string { return "internet-archive" }

func (s *internetArchiveSource) Search(ctx context.Context, query string) ([]Track, error) {
	query = strings.TrimSpace(query)
	params := url.Values{
		"q":      {archiveQuery(query)},
		"fl":     {"identifier,title,creator,album,subject,description"},
		"rows":   {strconv.Itoa(archiveSearchLimit)},
		"page":   {"1"},
		"output": {"json"},
		"sort[]": {"downloads desc"},
	}
	endpoint, err := queryURL(s.base, "/advancedsearch.php", params)
	if err != nil {
		return nil, err
	}
	var response archiveSearchEnvelope
	if err := s.getJSON(ctx, endpoint, &response); err != nil {
		return nil, err
	}
	docs := response.Response.Docs
	if len(docs) == 0 {
		return nil, nil
	}

	type itemResult struct {
		index  int
		tracks []Track
		err    error
	}
	results := make(chan itemResult, len(docs))
	jobs := make(chan int)
	workers := min(4, len(docs))
	var wait sync.WaitGroup
	for worker := 0; worker < workers; worker++ {
		wait.Add(1)
		go func() {
			defer wait.Done()
			for index := range jobs {
				item, err := s.readItem(ctx, docs[index].Identifier)
				if err != nil {
					results <- itemResult{index: index, err: err}
					continue
				}
				results <- itemResult{index: index, tracks: archiveTracks(docs[index], item)}
			}
		}()
	}
	go func() {
		for index := range docs {
			jobs <- index
		}
		close(jobs)
		wait.Wait()
		close(results)
	}()

	byIndex := make([][]Track, len(docs))
	var failures int
	for result := range results {
		if result.err != nil {
			failures++
			continue
		}
		byIndex[result.index] = result.tracks
	}

	tracks := make([]Track, 0, archiveTrackLimit)
	for _, itemTracks := range byIndex {
		for _, track := range itemTracks {
			tracks = append(tracks, track)
			if len(tracks) == archiveTrackLimit {
				return tracks, nil
			}
		}
	}
	if len(tracks) == 0 && failures == len(docs) {
		return nil, errors.New("Internet Archive item metadata could not be reached")
	}
	return tracks, nil
}

func archiveQuery(query string) string {
	if query == "" || query == "*" {
		return "mediatype:audio"
	}
	escaped := strings.ReplaceAll(strings.ReplaceAll(query, `\`, `\\`), `"`, `\"`)
	phrase := `"` + escaped + `"`
	return "mediatype:audio AND (title:" + phrase + " OR creator:" + phrase + " OR album:" + phrase +
		" OR subject:" + phrase + " OR description:" + phrase + ")"
}

type archiveSearchEnvelope struct {
	Response struct {
		Docs []archiveSearchDoc `json:"docs"`
	} `json:"response"`
}

type archiveSearchDoc struct {
	Identifier string            `json:"identifier"`
	Title      string            `json:"title"`
	Creator    archiveStringList `json:"creator"`
	Album      archiveStringList `json:"album"`
}

type archiveStringList []string

func (s *archiveStringList) UnmarshalJSON(data []byte) error {
	var one string
	if err := json.Unmarshal(data, &one); err == nil {
		if one == "" {
			*s = nil
		} else {
			*s = []string{one}
		}
		return nil
	}
	var many []string
	if err := json.Unmarshal(data, &many); err != nil {
		return err
	}
	*s = many
	return nil
}

type archiveItemEnvelope struct {
	Metadata struct {
		Title   string            `json:"title"`
		Creator archiveStringList `json:"creator"`
		Album   archiveStringList `json:"album"`
	} `json:"metadata"`
	Files []archiveFile `json:"files"`
}

type archiveFile struct {
	Name    string          `json:"name"`
	Title   string          `json:"title"`
	Track   string          `json:"track"`
	Format  string          `json:"format"`
	Length  json.RawMessage `json:"length"`
	Private json.RawMessage `json:"private"`
}

func (s *internetArchiveSource) readItem(ctx context.Context, identifier string) (archiveItemEnvelope, error) {
	if !validArchiveComponent(identifier) {
		return archiveItemEnvelope{}, errors.New("invalid Internet Archive identifier")
	}
	var item archiveItemEnvelope
	endpoint := strings.TrimRight(s.base, "/") + "/metadata/" + url.PathEscape(identifier)
	if err := s.getJSON(ctx, endpoint, &item); err != nil {
		return archiveItemEnvelope{}, err
	}
	return item, nil
}

func (s *internetArchiveSource) getJSON(ctx context.Context, endpoint string, output any) error {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return err
	}
	request.Header.Set("Accept", "application/json")
	request.Header.Set("User-Agent", "daze/2.0")
	response, err := s.client.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		return fmt.Errorf("Internet Archive returned HTTP %d", response.StatusCode)
	}
	return json.NewDecoder(io.LimitReader(response.Body, 8<<20)).Decode(output)
}

func archiveTracks(doc archiveSearchDoc, item archiveItemEnvelope) []Track {
	identifier := strings.TrimSpace(doc.Identifier)
	if !validArchiveComponent(identifier) {
		return nil
	}
	var files []archiveFile
	for _, file := range item.Files {
		if archiveValueIsTrue(file.Private) || !validArchiveComponent(file.Name) {
			continue
		}
		if _, _, ok := archiveAudioFormat(file.Name, file.Format); ok {
			files = append(files, file)
		}
	}
	if len(files) == 0 {
		return nil
	}
	title := strings.TrimSpace(item.Metadata.Title)
	if title == "" {
		title = strings.TrimSpace(doc.Title)
	}
	artist := firstArchiveString(item.Metadata.Creator, doc.Creator)
	if artist == "" {
		artist = firstArchiveString(item.Metadata.Album, doc.Album)
	}
	tracks := make([]Track, 0, min(len(files), archiveTrackLimit))
	for _, file := range files {
		mime, format, ok := archiveAudioFormat(file.Name, file.Format)
		if !ok {
			continue
		}
		trackTitle := strings.TrimSpace(file.Title)
		if trackTitle == "" {
			trackTitle = strings.TrimSpace(file.Track)
		}
		if trackTitle == "" {
			trackTitle = title
			if len(files) > 1 || trackTitle == "" {
				trackTitle = strings.TrimSuffix(path.Base(file.Name), path.Ext(file.Name))
			}
		}
		if trackTitle == "" {
			continue
		}
		length, _ := strconv.ParseFloat(archiveValueString(file.Length), 64)
		ref := mediaRef{
			Provider:  "internet-archive",
			ItemID:    encodeArchiveFile(identifier, file.Name),
			ArtworkID: identifier,
			MediaType: "audio",
			MimeType:  mime,
			Format:    format,
			Duration:  length,
		}
		tracks = append(tracks, Track{
			ID:        encodeRef(ref),
			Title:     trackTitle,
			Artist:    artist,
			Album:     firstArchiveString(item.Metadata.Album, doc.Album),
			Duration:  length,
			MediaType: "audio",
			MimeType:  mime,
			Format:    format,
		})
		if len(tracks) == archiveTrackLimit {
			break
		}
	}
	return tracks
}

func archiveValueString(raw json.RawMessage) string {
	if len(raw) == 0 || string(raw) == "null" {
		return ""
	}
	var text string
	if json.Unmarshal(raw, &text) == nil {
		return text
	}
	return string(raw)
}

func archiveValueIsTrue(raw json.RawMessage) bool {
	if len(raw) == 0 {
		return false
	}
	var value bool
	if json.Unmarshal(raw, &value) == nil {
		return value
	}
	switch strings.ToLower(strings.TrimSpace(archiveValueString(raw))) {
	case "true", "1", "yes", "on":
		return true
	default:
		return false
	}
}

func firstArchiveString(lists ...archiveStringList) string {
	for _, values := range lists {
		for _, value := range values {
			if value = strings.TrimSpace(value); value != "" {
				return value
			}
		}
	}
	return ""
}

func archiveAudioFormat(name, format string) (mime, label string, ok bool) {
	extension := strings.ToLower(path.Ext(name))
	if extension == "" {
		label = strings.ToLower(format)
	}
	switch extension {
	case ".mp3", ".mpga":
		return "audio/mpeg", "mp3", true
	case ".flac":
		return "audio/flac", "flac", true
	case ".ogg", ".oga":
		return "audio/ogg", "ogg", true
	case ".opus":
		return "audio/ogg", "opus", true
	case ".m4a", ".mp4", ".aac":
		return "audio/mp4", "m4a", true
	case ".wav":
		return "audio/wav", "wav", true
	case ".aiff", ".aif":
		return "audio/aiff", "aiff", true
	}
	if strings.Contains(label, "flac") {
		return "audio/flac", "flac", true
	}
	if strings.Contains(label, "mp3") {
		return "audio/mpeg", "mp3", true
	}
	if strings.Contains(label, "ogg vorbis") || strings.Contains(label, "opus") {
		return "audio/ogg", "ogg", true
	}
	return "", "", false
}

func validArchiveComponent(value string) bool {
	return value != "" && value != "." && value != ".." &&
		!strings.ContainsAny(value, `/\\`) && strings.TrimSpace(value) == value &&
		!strings.ContainsAny(value, "\x00\r\n")
}

func encodeArchiveFile(identifier, filename string) string {
	data, _ := json.Marshal([2]string{identifier, filename})
	return base64.RawURLEncoding.EncodeToString(data)
}

func decodeArchiveFile(encoded string) (identifier, filename string, err error) {
	data, err := base64.RawURLEncoding.DecodeString(encoded)
	if err != nil || len(data) > 2048 {
		return "", "", errors.New("invalid Internet Archive file reference")
	}
	var pair [2]string
	if err = json.Unmarshal(data, &pair); err != nil || !validArchiveComponent(pair[0]) || !validArchiveComponent(pair[1]) {
		return "", "", errors.New("invalid Internet Archive file reference")
	}
	return pair[0], pair[1], nil
}

func (s *internetArchiveSource) OpenMedia(ctx context.Context, ref mediaRef, incoming *http.Request) (*http.Response, error) {
	identifier, filename, err := decodeArchiveFile(ref.ItemID)
	if err != nil {
		return nil, err
	}
	method := http.MethodGet
	if incoming != nil && incoming.Method == http.MethodHead {
		method = http.MethodHead
	}
	endpoint := strings.TrimRight(s.base, "/") + "/download/" + url.PathEscape(identifier) + "/" + url.PathEscape(filename)
	request, err := http.NewRequestWithContext(ctx, method, endpoint, nil)
	if err != nil {
		return nil, err
	}
	if incoming != nil {
		request.Header.Set("Range", incoming.Header.Get("Range"))
	}
	response, err := s.client.Do(request)
	if err != nil {
		return nil, err
	}
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		response.Body.Close()
		return nil, fmt.Errorf("Internet Archive file returned HTTP %d", response.StatusCode)
	}
	return response, nil
}

func (s *internetArchiveSource) OpenArtwork(ctx context.Context, ref mediaRef, incoming *http.Request) (*http.Response, error) {
	if !validArchiveComponent(ref.ArtworkID) {
		return nil, errors.New("invalid Internet Archive artwork reference")
	}
	endpoint := strings.TrimRight(s.base, "/") + "/services/img/" + url.PathEscape(ref.ArtworkID)
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	if incoming != nil {
		request.Header.Set("Accept", incoming.Header.Get("Accept"))
	}
	response, err := s.client.Do(request)
	if err != nil {
		return nil, err
	}
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		response.Body.Close()
		return nil, fmt.Errorf("Internet Archive artwork returned HTTP %d", response.StatusCode)
	}
	return response, nil
}
