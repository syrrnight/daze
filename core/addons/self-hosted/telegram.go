package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

const maxTelegramCacheFile = int64(8 << 30)

type telegramLibrary struct {
	cfg        Config
	client     *http.Client
	stream     *http.Client
	pollClient *http.Client
	statePath  string
	cacheDir   string
	mu         sync.Mutex
	cacheMu    sync.Mutex
	state      telegramState
}

type telegramState struct {
	LastUpdateID int64          `json:"lastUpdateId"`
	Items        []telegramItem `json:"items"`
}

type telegramItem struct {
	ID           string  `json:"id"`
	FileID       string  `json:"fileId"`
	FileUniqueID string  `json:"fileUniqueId"`
	FileSize     int64   `json:"fileSize,omitempty"`
	ThumbnailID  string  `json:"thumbnailId,omitempty"`
	Title        string  `json:"title"`
	Artist       string  `json:"artist,omitempty"`
	Album        string  `json:"album,omitempty"`
	Caption      string  `json:"caption,omitempty"`
	FileName     string  `json:"fileName,omitempty"`
	MimeType     string  `json:"mimeType,omitempty"`
	MediaType    string  `json:"mediaType"`
	Duration     float64 `json:"duration,omitempty"`
	AddedAt      int64   `json:"addedAt"`
}

type telegramUpdate struct {
	UpdateID int64            `json:"update_id"`
	Message  *telegramMessage `json:"message"`
}

type telegramResult struct {
	OK     bool             `json:"ok"`
	Result []telegramUpdate `json:"result"`
}

type telegramMessage struct {
	From      *telegramUser `json:"from"`
	Chat      telegramChat  `json:"chat"`
	Text      string        `json:"text"`
	Caption   string        `json:"caption"`
	Audio     *telegramFile `json:"audio"`
	Voice     *telegramFile `json:"voice"`
	Video     *telegramFile `json:"video"`
	VideoNote *telegramFile `json:"video_note"`
	Document  *telegramFile `json:"document"`
}

type telegramUser struct {
	ID int64 `json:"id"`
}

type telegramChat struct {
	ID   int64  `json:"id"`
	Type string `json:"type"`
}

type telegramFile struct {
	FileID       string         `json:"file_id"`
	FileUniqueID string         `json:"file_unique_id"`
	FileName     string         `json:"file_name"`
	MimeType     string         `json:"mime_type"`
	Title        string         `json:"title"`
	Performer    string         `json:"performer"`
	Album        string         `json:"album"`
	Duration     int            `json:"duration"`
	FileSize     int64          `json:"file_size"`
	Thumbnail    *telegramPhoto `json:"thumbnail"`
	Thumb        *telegramPhoto `json:"thumb"`
}

type telegramPhoto struct {
	FileID string `json:"file_id"`
}

type telegramFileReply struct {
	OK     bool `json:"ok"`
	Result struct {
		FileID       string `json:"file_id"`
		FileUniqueID string `json:"file_unique_id"`
		FileSize     int64  `json:"file_size"`
		FilePath     string `json:"file_path"`
	} `json:"result"`
}

func newTelegramLibrary(cfg Config, client, stream, pollClient *http.Client) (*telegramLibrary, error) {
	if len(cfg.TelegramAllowedIDs) == 0 {
		return nil, errors.New("set TELEGRAM_ALLOWED_USER_IDS before enabling the Telegram bot")
	}
	if err := os.MkdirAll(cfg.DataDir, 0o700); err != nil {
		return nil, fmt.Errorf("create add-on data directory: %w", err)
	}
	cacheDir := filepath.Join(cfg.DataDir, "telegram-media")
	if err := os.MkdirAll(cacheDir, 0o700); err != nil {
		return nil, fmt.Errorf("create Telegram cache directory: %w", err)
	}
	library := &telegramLibrary{
		cfg: cfg, client: client, stream: stream, pollClient: pollClient,
		statePath: filepath.Join(cfg.DataDir, "telegram-library.json"), cacheDir: cacheDir,
		state: telegramState{Items: []telegramItem{}},
	}
	data, err := os.ReadFile(library.statePath)
	if err == nil {
		if err := json.Unmarshal(data, &library.state); err != nil {
			return nil, fmt.Errorf("read Telegram library state: %w", err)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("read Telegram library state: %w", err)
	}
	return library, nil
}

func (t *telegramLibrary) ID() string { return "telegram" }

func (t *telegramLibrary) Search(_ context.Context, query string) ([]Track, error) {
	if query == "" {
		return nil, nil
	}
	recent := query == "*"
	wanted := strings.ToLower(query)
	t.mu.Lock()
	items := append([]telegramItem(nil), t.state.Items...)
	t.mu.Unlock()
	sort.Slice(items, func(i, j int) bool { return items[i].AddedAt > items[j].AddedAt })
	tracks := make([]Track, 0, 20)
	for _, item := range items {
		searchable := strings.ToLower(strings.Join([]string{item.Title, item.Artist, item.Album, item.Caption, item.FileName}, " "))
		if !recent && !strings.Contains(searchable, wanted) {
			continue
		}
		ref := mediaRef{
			Provider: t.ID(), ItemID: item.ID, ArtworkID: item.ThumbnailID,
			MediaType: item.MediaType, MimeType: item.MimeType,
			Format: strings.TrimPrefix(strings.ToLower(filepath.Ext(item.FileName)), "."), Duration: item.Duration,
		}
		tracks = append(tracks, Track{
			ID: encodeRef(ref), Title: item.Title, Artist: item.Artist, Album: item.Album,
			Duration: item.Duration, MediaType: item.MediaType, MimeType: item.MimeType, Format: ref.Format,
			AudioQuality: telegramQuality(item.MimeType, item.FileName),
		})
		if len(tracks) >= 50 {
			break
		}
	}
	return tracks, nil
}

func (t *telegramLibrary) OpenMedia(ctx context.Context, ref mediaRef, incoming *http.Request) (*http.Response, error) {
	item, ok := t.item(ref.ItemID)
	if !ok {
		return nil, errors.New("Telegram item not found")
	}
	file, err := t.cachedFile(ctx, item)
	if err != nil {
		return nil, err
	}
	mime := firstNonEmpty(item.MimeType, ref.MimeType, mimeFromFormat(ref.Format, item.MediaType == "video"))
	return localFileResponse(file, mime, incoming)
}

func (t *telegramLibrary) OpenArtwork(ctx context.Context, ref mediaRef, incoming *http.Request) (*http.Response, error) {
	if ref.ArtworkID == "" {
		return nil, errors.New("Telegram item has no artwork")
	}
	photo := telegramItem{ID: "art-" + ref.ArtworkID, FileID: ref.ArtworkID, FileUniqueID: ref.ArtworkID, FileName: "cover.jpg", MimeType: "image/jpeg", MediaType: "image"}
	file, err := t.cachedFile(ctx, photo)
	if err != nil {
		return nil, err
	}
	return localFileResponse(file, "image/jpeg", incoming)
}

func (t *telegramLibrary) poll() {
	offset := t.lastUpdate() + 1
	for {
		values := url.Values{"timeout": {"50"}, "offset": {fmt.Sprint(offset)}, "allowed_updates": {"[\"message\"]"}}
		raw, err := t.apiCall(context.Background(), "getUpdates", values, t.pollClient)
		if err != nil {
			fmt.Fprintln(os.Stderr, "Telegram bot temporarily could not read updates")
			time.Sleep(3 * time.Second)
			continue
		}
		var response telegramResult
		if err := json.Unmarshal(raw, &response); err != nil || !response.OK {
			fmt.Fprintln(os.Stderr, "Telegram bot returned an invalid update response")
			time.Sleep(3 * time.Second)
			continue
		}
		for _, update := range response.Result {
			t.handleUpdate(update)
			if update.UpdateID >= offset {
				offset = update.UpdateID + 1
			}
			if err := t.saveOffset(update.UpdateID); err != nil {
				fmt.Fprintln(os.Stderr, "Telegram bot could not save its update cursor")
				break
			}
		}
	}
}

func (t *telegramLibrary) handleUpdate(update telegramUpdate) {
	message := update.Message
	if message == nil || message.From == nil || message.Chat.Type != "private" {
		return
	}
	command := ""
	if parts := strings.Fields(strings.TrimSpace(message.Text)); len(parts) > 0 {
		command = strings.ToLower(strings.SplitN(parts[0], "@", 2)[0])
	}
	if command == "/id" {
		t.sendMessage(message.Chat.ID, fmt.Sprintf("Your Telegram user ID is %d.", message.From.ID))
		return
	}
	if !t.cfg.TelegramAllowedIDs[message.From.ID] {
		return
	}
	if command == "/start" || command == "/help" {
		t.sendMessage(message.Chat.ID, "Forward an audio or video file here. Then search for its title in the Daze add-on.")
		return
	}
	item, ok := telegramItemFromMessage(message)
	if !ok {
		return
	}
	added, err := t.add(item)
	if err != nil {
		fmt.Fprintln(os.Stderr, "Telegram bot could not save media metadata")
		return
	}
	if added {
		t.sendMessage(message.Chat.ID, "Added to Daze. Search for “"+item.Title+"” in your Daze add-on.")
	} else {
		t.sendMessage(message.Chat.ID, "That file is already in your Daze library.")
	}
}

func telegramItemFromMessage(message *telegramMessage) (telegramItem, bool) {
	var file *telegramFile
	kind := "audio"
	switch {
	case message.Audio != nil:
		file = message.Audio
	case message.Voice != nil:
		file = message.Voice
	case message.Video != nil:
		file, kind = message.Video, "video"
	case message.VideoNote != nil:
		file, kind = message.VideoNote, "video"
	case message.Document != nil:
		file = message.Document
		mime := strings.ToLower(message.Document.MimeType)
		name := strings.ToLower(message.Document.FileName)
		if strings.HasPrefix(mime, "video/") || hasExtension(name, ".mp4", ".m4v", ".mov", ".mkv", ".webm", ".avi") {
			kind = "video"
		} else if !strings.HasPrefix(mime, "audio/") && !hasExtension(name, ".mp3", ".m4a", ".aac", ".flac", ".ogg", ".opus", ".wav", ".wma", ".aiff") {
			return telegramItem{}, false
		}
	default:
		return telegramItem{}, false
	}
	if file == nil || file.FileID == "" || file.FileUniqueID == "" {
		return telegramItem{}, false
	}
	if strings.HasPrefix(strings.ToLower(file.MimeType), "video/") {
		kind = "video"
	}
	title := firstNonEmpty(file.Title, message.Caption, strings.TrimSuffix(file.FileName, filepath.Ext(file.FileName)))
	if title == "" {
		if kind == "video" {
			title = "Telegram video"
		} else {
			title = "Telegram audio"
		}
	}
	thumb := file.Thumbnail
	if thumb == nil {
		thumb = file.Thumb
	}
	thumbnailID := ""
	if thumb != nil {
		thumbnailID = thumb.FileID
	}
	mime := firstNonEmpty(file.MimeType, mimeFromFormat(strings.TrimPrefix(strings.ToLower(filepath.Ext(file.FileName)), "."), kind == "video"))
	return telegramItem{
		ID: file.FileUniqueID, FileID: file.FileID, FileUniqueID: file.FileUniqueID, FileSize: file.FileSize,
		ThumbnailID: thumbnailID, Title: title, Artist: firstNonEmpty(file.Performer, "Telegram"),
		Album: file.Album, Caption: message.Caption, FileName: file.FileName, MimeType: mime,
		MediaType: kind, Duration: float64(file.Duration), AddedAt: time.Now().UnixMilli(),
	}, true
}

func (t *telegramLibrary) add(item telegramItem) (bool, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, existing := range t.state.Items {
		if existing.FileUniqueID == item.FileUniqueID {
			return false, nil
		}
	}
	t.state.Items = append(t.state.Items, item)
	return true, t.writeStateLocked()
}

func (t *telegramLibrary) saveOffset(updateID int64) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	if updateID > t.state.LastUpdateID {
		t.state.LastUpdateID = updateID
	}
	return t.writeStateLocked()
}

func (t *telegramLibrary) lastUpdate() int64 {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.state.LastUpdateID
}

func (t *telegramLibrary) writeStateLocked() error {
	data, err := json.Marshal(t.state)
	if err != nil {
		return err
	}
	tmp := t.statePath + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, t.statePath)
}

func (t *telegramLibrary) item(id string) (telegramItem, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, item := range t.state.Items {
		if item.ID == id {
			return item, true
		}
	}
	return telegramItem{}, false
}

func (t *telegramLibrary) cachedFile(ctx context.Context, item telegramItem) (string, error) {
	if item.FileID == "" || item.FileUniqueID == "" {
		return "", errors.New("Telegram file reference is missing")
	}
	key := sha256.Sum256([]byte(item.FileUniqueID))
	filename := hex.EncodeToString(key[:])
	final := filepath.Join(t.cacheDir, filename)
	t.cacheMu.Lock()
	defer t.cacheMu.Unlock()
	if info, err := os.Stat(final); err == nil && info.Mode().IsRegular() {
		return final, nil
	}
	if item.FileSize > maxTelegramCacheFile {
		return "", errors.New("Telegram media exceeds the configured 8 GB cache limit")
	}
	fileInfo, err := t.getFile(ctx, item.FileID)
	if err != nil {
		if item.FileSize > 20*1024*1024 && strings.Contains(t.cfg.TelegramAPIBaseURL, "api.telegram.org") {
			return "", errors.New("Telegram's hosted Bot API cannot download this file; use the local Bot API server")
		}
		return "", err
	}
	if fileInfo.Result.FileSize > maxTelegramCacheFile {
		return "", errors.New("Telegram media exceeds the configured 8 GB cache limit")
	}
	tmp := final + ".tmp"
	if fileInfo.Result.FilePath != "" && filepath.IsAbs(fileInfo.Result.FilePath) {
		source, err := t.checkedLocalTelegramFile(fileInfo.Result.FilePath)
		if err != nil {
			return "", err
		}
		if err := copyLocalFile(source, tmp, maxTelegramCacheFile); err != nil {
			_ = os.Remove(tmp)
			return "", err
		}
	} else {
		fileURL, err := t.fileURL(fileInfo.Result.FilePath)
		if err != nil {
			return "", err
		}
		response, err := getUpstream(ctx, t.stream, fileURL, "", nil)
		if err != nil {
			return "", err
		}
		defer response.Body.Close()
		if response.StatusCode < 200 || response.StatusCode >= 300 {
			if item.FileSize > 20*1024*1024 {
				return "", errors.New("Telegram's hosted Bot API cannot download this file; use the local Bot API server")
			}
			return "", fmt.Errorf("Telegram file server returned HTTP %d", response.StatusCode)
		}
		if response.ContentLength > maxTelegramCacheFile {
			return "", errors.New("Telegram media exceeds the configured 8 GB cache limit")
		}
		out, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
		if err != nil {
			return "", err
		}
		copied, copyErr := io.Copy(out, io.LimitReader(response.Body, maxTelegramCacheFile+1))
		closeErr := out.Close()
		if copyErr != nil {
			_ = os.Remove(tmp)
			return "", copyErr
		}
		if closeErr != nil {
			_ = os.Remove(tmp)
			return "", closeErr
		}
		if copied > maxTelegramCacheFile {
			_ = os.Remove(tmp)
			return "", errors.New("Telegram media exceeds the configured 8 GB cache limit")
		}
	}
	if err := os.Rename(tmp, final); err != nil {
		_ = os.Remove(tmp)
		return "", err
	}
	return final, nil
}

func (t *telegramLibrary) getFile(ctx context.Context, fileID string) (telegramFileReply, error) {
	var result telegramFileReply
	values := url.Values{"file_id": {fileID}}
	raw, err := t.apiCall(ctx, "getFile", values, t.client)
	if err != nil {
		return result, err
	}
	if err := json.Unmarshal(raw, &result); err != nil || !result.OK || result.Result.FilePath == "" {
		return result, errors.New("Telegram could not prepare this media file")
	}
	return result, nil
}

func (t *telegramLibrary) fileURL(filePath string) (string, error) {
	if filePath == "" || strings.ContainsRune(filePath, '\x00') {
		return "", errors.New("Telegram returned an invalid file path")
	}
	segments := strings.Split(strings.Trim(filePath, "/"), "/")
	for index, segment := range segments {
		if segment == ".." {
			return "", errors.New("Telegram returned an invalid file path")
		}
		segments[index] = url.PathEscape(segment)
	}
	return t.cfg.TelegramAPIBaseURL + "/file/bot" + t.cfg.TelegramBotToken + "/" + strings.Join(segments, "/"), nil
}

func (t *telegramLibrary) checkedLocalTelegramFile(filePath string) (string, error) {
	if t.cfg.TelegramLocalRoot == "" {
		return "", errors.New("Telegram returned a local file path; set TELEGRAM_LOCAL_FILE_ROOT and mount that directory")
	}
	root, err := filepath.Abs(t.cfg.TelegramLocalRoot)
	if err != nil {
		return "", err
	}
	root, err = filepath.EvalSymlinks(root)
	if err != nil {
		return "", err
	}
	resolved, err := filepath.Abs(filePath)
	if err != nil {
		return "", err
	}
	resolved, err = filepath.EvalSymlinks(resolved)
	if err != nil {
		return "", err
	}
	relative, err := filepath.Rel(root, resolved)
	if err != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return "", errors.New("Telegram local file is outside TELEGRAM_LOCAL_FILE_ROOT")
	}
	return resolved, nil
}

func copyLocalFile(source, dest string, max int64) error {
	input, err := os.Open(source)
	if err != nil {
		return err
	}
	defer input.Close()
	info, err := input.Stat()
	if err != nil || info.Size() > max {
		return errors.New("Telegram local file exceeds the configured cache limit")
	}
	output, err := os.OpenFile(dest, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(output, input)
	closeErr := output.Close()
	if copyErr != nil {
		return copyErr
	}
	return closeErr
}

func (t *telegramLibrary) apiCall(ctx context.Context, method string, values url.Values, client *http.Client) ([]byte, error) {
	if !safeSegment(method) {
		return nil, errors.New("invalid Telegram API method")
	}
	raw, err := queryURL(t.cfg.TelegramAPIBaseURL+"/bot"+t.cfg.TelegramBotToken, "/"+method, values)
	if err != nil {
		return nil, err
	}
	response, err := getUpstream(ctx, client, raw, "", nil)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	data, err := io.ReadAll(io.LimitReader(response.Body, 2*1024*1024+1))
	if err != nil {
		return nil, err
	}
	if len(data) > 2*1024*1024 {
		return nil, errors.New("Telegram response was too large")
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return nil, fmt.Errorf("Telegram API returned HTTP %d", response.StatusCode)
	}
	return data, nil
}

func (t *telegramLibrary) sendMessage(chatID int64, text string) {
	values := url.Values{"chat_id": {fmt.Sprint(chatID)}, "text": {text}}
	if _, err := t.apiCall(context.Background(), "sendMessage", values, t.client); err != nil {
		fmt.Fprintln(os.Stderr, "Telegram bot could not send a reply")
	}
}

func localFileResponse(filename, mime string, incoming *http.Request) (*http.Response, error) {
	file, err := os.Open(filename)
	if err != nil {
		return nil, err
	}
	info, err := file.Stat()
	if err != nil {
		file.Close()
		return nil, err
	}
	start, end := int64(0), info.Size()-1
	status := http.StatusOK
	if value := incoming.Header.Get("Range"); value != "" {
		if !strings.HasPrefix(value, "bytes=") || strings.Contains(value, ",") || info.Size() == 0 {
			file.Close()
			return rangeNotSatisfiable(info.Size()), nil
		}
		left, right, found := strings.Cut(strings.TrimPrefix(value, "bytes="), "-")
		if !found {
			file.Close()
			return rangeNotSatisfiable(info.Size()), nil
		}
		if left == "" {
			suffix, parseErr := strconv.ParseInt(right, 10, 64)
			if parseErr != nil || suffix <= 0 {
				file.Close()
				return rangeNotSatisfiable(info.Size()), nil
			}
			if suffix > info.Size() {
				suffix = info.Size()
			}
			start = info.Size() - suffix
		} else {
			parsed, parseErr := strconv.ParseInt(left, 10, 64)
			if parseErr != nil || parsed < 0 || parsed >= info.Size() {
				file.Close()
				return rangeNotSatisfiable(info.Size()), nil
			}
			start = parsed
			if right != "" {
				parsedEnd, parseErr := strconv.ParseInt(right, 10, 64)
				if parseErr != nil || parsedEnd < start {
					file.Close()
					return rangeNotSatisfiable(info.Size()), nil
				}
				end = parsedEnd
			}
		}
		if end >= info.Size() {
			end = info.Size() - 1
		}
		status = http.StatusPartialContent
		if _, err := file.Seek(start, io.SeekStart); err != nil {
			file.Close()
			return nil, err
		}
	}
	length := end - start + 1
	var body io.ReadCloser = file
	if status == http.StatusPartialContent {
		body = &limitedReadCloser{Reader: io.LimitReader(file, length), Closer: file}
	}
	header := make(http.Header)
	header.Set("Accept-Ranges", "bytes")
	header.Set("Content-Type", firstNonEmpty(mime, "application/octet-stream"))
	header.Set("Content-Length", fmt.Sprint(length))
	header.Set("Last-Modified", info.ModTime().UTC().Format(http.TimeFormat))
	if status == http.StatusPartialContent {
		header.Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", start, end, info.Size()))
	}
	return &http.Response{StatusCode: status, Header: header, Body: body, ContentLength: length}, nil
}

type limitedReadCloser struct {
	io.Reader
	io.Closer
}

func rangeNotSatisfiable(size int64) *http.Response {
	header := make(http.Header)
	header.Set("Content-Range", fmt.Sprintf("bytes */%d", size))
	header.Set("Accept-Ranges", "bytes")
	return &http.Response{StatusCode: http.StatusRequestedRangeNotSatisfiable, Header: header, Body: io.NopCloser(strings.NewReader("")), ContentLength: 0}
}

func telegramQuality(mime, filename string) string {
	if strings.EqualFold(mime, "audio/flac") || strings.EqualFold(filepath.Ext(filename), ".flac") {
		return "LOSSLESS"
	}
	return ""
}

func hasExtension(name string, extensions ...string) bool {
	name = strings.ToLower(name)
	for _, extension := range extensions {
		if strings.HasSuffix(name, extension) {
			return true
		}
	}
	return false
}
