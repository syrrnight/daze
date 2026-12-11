package provider

import (
	"context"
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/syrrnight/daze/hires-addon/config"
	"github.com/syrrnight/daze/hires-addon/contract"
	"github.com/syrrnight/daze/hires-addon/quality"
)

type Qobuz struct {
	settings config.Settings
	client *http.Client
	mu sync.RWMutex
	status QobuzStatus
}

type QobuzStatus struct {
	Configured bool `json:"configured"`
	Healthy bool `json:"healthy"`
	UserID string `json:"user_id,omitempty"`
	CheckedAt *time.Time `json:"checked_at,omitempty"`
	LatencyMS float64 `json:"latency_ms,omitempty"`
	LastError string `json:"last_error,omitempty"`
}

func NewQobuz(settings config.Settings, client *http.Client) *Qobuz {
	if client == nil {
		client = &http.Client{Timeout: time.Duration(settings.QobuzTimeoutSeconds * float64(time.Second))}
	}
	q := &Qobuz{settings: settings, client: client}
	q.loadSavedCredentials()
	return q
}

type qobuzSavedCredentials struct {
	UserAuthToken string `json:"user_auth_token"`
	UserID        string `json:"user_id"`
}

func (q *Qobuz) loadSavedCredentials() {
	path := q.settings.TokenPath()
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 {
		return
	}
	data, err := os.ReadFile(path)
	if err != nil { return }
	var saved qobuzSavedCredentials
	if json.Unmarshal(data, &saved) != nil || strings.TrimSpace(saved.UserAuthToken) == "" || strings.TrimSpace(saved.UserID) == "" {
		return
	}
	q.settings.QobuzUserAuthToken = strings.TrimSpace(saved.UserAuthToken)
	q.settings.QobuzUserID = strings.TrimSpace(saved.UserID)
}

func (q *Qobuz) saveCredentials(token, userID string) error {
	path := q.settings.TokenPath()
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil { return fmt.Errorf("create Qobuz token directory: %w", err) }
	data, err := json.Marshal(qobuzSavedCredentials{UserAuthToken: token, UserID: userID})
	if err != nil { return err }
	file, err := os.CreateTemp(dir, ".qobuz-token-*")
	if err != nil { return fmt.Errorf("create Qobuz token file: %w", err) }
	temp := file.Name()
	defer os.Remove(temp)
	if err := file.Chmod(0600); err != nil { file.Close(); return err }
	if _, err := file.Write(data); err != nil { file.Close(); return err }
	if err := file.Sync(); err != nil { file.Close(); return err }
	if err := file.Close(); err != nil { return err }
	if err := os.Rename(temp, path); err != nil { return fmt.Errorf("replace Qobuz token file: %w", err) }
	return nil
}

func (q *Qobuz) Search(ctx context.Context, query, tier string, limit int) ([]contract.Track, error) {
	query = strings.TrimSpace(query)
	if query == "" { return []contract.Track{}, nil }
	if len(query) > 200 { return nil, fmt.Errorf("search query is too long") }
	if limit < 1 { limit = q.settings.SearchLimit }
	if limit > 50 { limit = 50 }
	token, userID, err := q.login(ctx)
	if err != nil { return nil, err }
	params := url.Values{
		"query": {query},
		"limit": {strconv.Itoa(limit)},
		"app_id": {q.settings.QobuzAppID},
	}
	body, err := q.get(ctx, "track/search", params, token)
	if err != nil { return nil, err }
	tracksObject, _ := body["tracks"].(map[string]any)
	items, _ := tracksObject["items"].([]any)
	tracks := make([]contract.Track, 0, len(items))
	for _, raw := range items {
		item, ok := raw.(map[string]any); if !ok { continue }
		id := strings.TrimSpace(fmt.Sprint(item["id"]))
		title := strings.TrimSpace(fmt.Sprint(item["title"]))
		if id == "" || id == "<nil>" || title == "" { continue }
		if item["streamable"] == false { continue }
		if version, ok := item["version"].(string); ok && strings.TrimSpace(version) != "" && !strings.Contains(strings.ToLower(title), strings.ToLower(version)) {
			title += " (" + strings.TrimSpace(version) + ")"
		}
		performer, _ := item["performer"].(map[string]any)
		artist := stringField(performer, "name")
		album, _ := item["album"].(map[string]any)
		if artist == "" { albumArtist, _ := album["artist"].(map[string]any); artist = stringField(albumArtist, "name") }
		image, _ := album["image"].(map[string]any)
		artwork := firstString(image, "large", "small", "thumbnail")
		duration := intField(item, "duration")
		hires := item["hires_streamable"] == true || item["hires"] == true
		if depth := intField(item, "maximum_bit_depth"); depth > 0 && depth < 24 { hires = false }
		format, audioQuality := quality.SearchLabels(hires, tier, false)
		mode := "STEREO"
		track := contract.Track{ID:id, Title:title, Artist:artist, Album:stringField(album,"title"), Format:format, AudioQuality:audioQuality, AudioModes:[]string{mode}, AudioMode:&mode}
		if duration > 0 { seconds := float64(duration); track.Duration = &seconds }
		if artwork != "" { track.ArtworkURL = &artwork; track.AlbumArtworkURL = &artwork }
		if isrc, ok := item["isrc"].(string); ok && strings.TrimSpace(isrc) != "" { track.ISRC = &isrc }
		tracks = append(tracks, track)
	}
	_ = userID
	return tracks, nil
}

func (q *Qobuz) login(ctx context.Context) (string, string, error) {
	q.mu.RLock()
	token, userID := strings.TrimSpace(q.settings.QobuzUserAuthToken), strings.TrimSpace(q.settings.QobuzUserID)
	q.mu.RUnlock()
	if token != "" && userID != "" {
		params := url.Values{"user_id":{userID}, "user_auth_token":{token}, "app_id":{q.settings.QobuzAppID}}
		if body, err := q.get(ctx, "user/login", params, ""); err == nil {
			if next, ok := body["user_auth_token"].(string); ok && next != "" { token = next }
			if user, ok := body["user"].(map[string]any); ok { if id := stringField(user,"id"); id != "" { userID=id } }
			q.mu.Lock(); q.settings.QobuzUserAuthToken=token; q.settings.QobuzUserID=userID; q.mu.Unlock()
			return token,userID,nil
		} else if !q.settings.CanPasswordLogin() {
			return "", "", fmt.Errorf("Qobuz saved account authentication failed: %w", err)
		}
	}
	if !q.settings.CanPasswordLogin() {
		return "","",fmt.Errorf("Qobuz credentials are not configured or saved authentication failed")
	}
	password := q.settings.QobuzPasswordValue()
	params := url.Values{"email":{q.settings.QobuzEmail}, "password":{password}, "app_id":{q.settings.QobuzAppID}}
	body, err := q.get(ctx, "user/login", params, "")
	if err != nil { return "","",err }
	token, _ = body["user_auth_token"].(string)
	user, _ := body["user"].(map[string]any)
	userID = stringField(user,"id")
	if token == "" { return "","",fmt.Errorf("Qobuz login returned no account token") }
	q.mu.Lock(); q.settings.QobuzUserAuthToken=token; q.settings.QobuzUserID=userID; q.mu.Unlock()
	if err := q.saveCredentials(token, userID); err != nil { return "", "", fmt.Errorf("Qobuz login succeeded but credential persistence failed: %w", err) }
	return token,userID,nil
}

func (q *Qobuz) get(ctx context.Context, path string, params url.Values, token string) (map[string]any,error) {
	base, err := url.Parse(strings.TrimRight(q.settings.QobuzBaseURL,"/") + "/" + strings.TrimLeft(path,"/"))
	if err != nil || base.Scheme != "https" || base.Host == "" || base.User != nil { return nil,fmt.Errorf("invalid Qobuz API URL") }
	values := base.Query(); for key, entries := range params { for _, value := range entries { values.Add(key,value) } }; base.RawQuery=values.Encode()
	req,err:=http.NewRequestWithContext(ctx,http.MethodGet,base.String(),nil);if err!=nil{return nil,err}
	req.Header.Set("Accept","application/json");req.Header.Set("User-Agent",q.settings.QobuzUserAgent);req.Header.Set("X-App-Id",q.settings.QobuzAppID)
	if token!="" { req.Header.Set("X-User-Auth-Token",token) }
	resp,err:=q.client.Do(req);if err!=nil{return nil,fmt.Errorf("Qobuz request failed: %w",err)};defer resp.Body.Close()
	var body map[string]any
	if err:=json.NewDecoder(resp.Body).Decode(&body);err!=nil{return nil,fmt.Errorf("invalid Qobuz response: %w",err)}
	if resp.StatusCode<200||resp.StatusCode>=300 { return nil,fmt.Errorf("Qobuz returned HTTP %d",resp.StatusCode) }
	if body["status"]=="error" { return nil,fmt.Errorf("Qobuz rejected the request: %v",body["message"]) }
	return body,nil
}

func stringField(object map[string]any,key string) string { if object==nil{return ""};value,_:=object[key].(string);return strings.TrimSpace(value) }
func firstString(object map[string]any,keys ...string) string { for _,key:=range keys { if value:=stringField(object,key); strings.HasPrefix(value,"https://") { return value } };return "" }
func intField(object map[string]any,key string) int { if object==nil{return 0};switch value:=object[key].(type){case float64:return int(value);case json.Number:n,_:=value.Int64();return int(n);case string:n,_:=strconv.Atoi(value);return n};return 0 }

// passwordDigest is kept here for parity tests; Qobuz password login sends the MD5
// digest, never the plaintext password.
func passwordDigest(password string) string { sum:=md5.Sum([]byte(password));return hex.EncodeToString(sum[:]) }


// Resolve returns a signed, full-length Qobuz stream at the best available
// rendition for the requested quality tier.
func (q *Qobuz) Resolve(ctx context.Context, trackID, tier string) (contract.Stream, error) {
	trackID = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(trackID), "qobuz:"))
	if !regexp.MustCompile(`^[0-9]{1,24}$`).MatchString(trackID) {
		return contract.Stream{}, fmt.Errorf("invalid Qobuz track ID")
	}
	if strings.TrimSpace(q.settings.QobuzAppSecret) == "" {
		return contract.Stream{}, fmt.Errorf("Qobuz app secret is required to sign stream requests")
	}
	token, _, err := q.login(ctx)
	if err != nil { return contract.Stream{}, err }
	var lastErr error
	for _, formatID := range quality.FormatPlan(tier) {
		timestamp := strconv.FormatInt(time.Now().Unix(), 10)
		intent := "stream"
		signatureInput := "trackgetFileUrlformat_id" + strconv.Itoa(formatID) + "intent" + intent + "track_id" + trackID + timestamp + q.settings.QobuzAppSecret
		sum := md5.Sum([]byte(signatureInput))
		params := url.Values{
			"track_id": {trackID},
			"format_id": {strconv.Itoa(formatID)},
			"intent": {intent},
			"request_ts": {timestamp},
			"request_sig": {hex.EncodeToString(sum[:])},
			"app_id": {q.settings.QobuzAppID},
		}
		body, requestErr := q.get(ctx, "track/getFileUrl", params, token)
		if requestErr != nil { lastErr = requestErr; continue }
		streamURL := strings.TrimSpace(stringField(body, "url"))
		if streamURL == "" { lastErr = fmt.Errorf("Qobuz returned no stream URL"); continue }
		if body["sample"] == true || strings.Contains(strings.ToLower(streamURL), "range=20-30") || strings.Contains(strings.ToLower(streamURL), "range%3d20-30") {
			return contract.Stream{}, fmt.Errorf("Qobuz returned a preview sample, not a full track")
		}
		parsed, parseErr := url.Parse(streamURL)
		if parseErr != nil || parsed.Scheme != "https" || parsed.Host == "" || parsed.User != nil {
			return contract.Stream{}, fmt.Errorf("Qobuz returned an unsafe stream URL")
		}
		actualFormat := intField(body, "format_id")
		if actualFormat == 0 { actualFormat = formatID }
		var depth *int
		if n := intField(body, "bit_depth"); n > 0 { depth = &n }
		var sampleRate *float64
		switch n := body["sampling_rate"].(type) {
		case float64: if n > 0 { sampleRate = &n }
		case json.Number: if v, e := n.Float64(); e == nil && v > 0 { sampleRate = &v }
		case string: if v, e := strconv.ParseFloat(n, 64); e == nil && v > 0 { sampleRate = &v }
		}
		meta := quality.Stream(actualFormat, depth, sampleRate, stringField(body, "mime_type"), false)
		return contract.Stream{
			URL: parsed.String(), Format: meta.Format, Quality: meta.Quality,
			Codec: meta.Codec, Container: meta.Container, Manifest: "none",
			Encrypted: false, SampleRate: meta.SampleRate, BitDepth: meta.BitDepth,
			Bitrate: meta.Bitrate, IsAtmos: meta.IsAtmos,
		}, nil
	}
	if lastErr != nil { return contract.Stream{}, lastErr }
	return contract.Stream{}, fmt.Errorf("Qobuz has no playable rendition for this track")
}


// Status returns the most recent Qobuz account health snapshot.
func (q *Qobuz) Status() QobuzStatus {
	q.mu.RLock()
	defer q.mu.RUnlock()
	status:=q.status
	status.Configured=q.settings.QobuzConfigured()
	if status.CheckedAt!=nil { checked:=*status.CheckedAt; status.CheckedAt=&checked }
	return status
}

// CheckHealth validates the configured Qobuz account. Invalid saved credentials
// automatically fall back to password login when password credentials are available.
func (q *Qobuz) CheckHealth(ctx context.Context) QobuzStatus {
	started:=time.Now()
	_,userID,err:=q.login(ctx)
	checked:=time.Now()
	q.mu.RLock(); configured:=q.settings.QobuzConfigured(); q.mu.RUnlock()
	status:=QobuzStatus{Configured:configured,Healthy:err==nil,UserID:userID,CheckedAt:&checked,LatencyMS:float64(time.Since(started).Microseconds())/1000}
	if err!=nil { status.LastError=err.Error() }
	q.mu.Lock()
	q.status=status
	q.mu.Unlock()
	return status
}


// Logout clears locally stored Qobuz credentials. It does not revoke the session at Qobuz.
func (q *Qobuz) Logout() error {
	q.mu.Lock()
	path := q.settings.TokenPath()
	q.settings.QobuzUserAuthToken = ""
	q.settings.QobuzUserID = ""
	q.status = QobuzStatus{}
	q.mu.Unlock()
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("remove saved Qobuz credentials: %w", err)
	}
	return nil
}

// RunHealthMonitor checks the account immediately and then at the configured interval.
func (q *Qobuz) RunHealthMonitor(ctx context.Context, interval time.Duration, onResult func(QobuzStatus)) {
	if interval<=0 { interval=6*time.Hour }
	check:=func(){
		checkCtx,cancel:=context.WithTimeout(ctx,time.Duration(q.settings.QobuzTimeoutSeconds*float64(time.Second)))
		status:=q.CheckHealth(checkCtx)
		cancel()
		if onResult!=nil { onResult(status) }
	}
	check()
	ticker:=time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done(): return
		case <-ticker.C: check()
		}
	}
}
