package provider

import (
	"context"
	"encoding/json"
	"encoding/base64"
	"encoding/xml"
	"io"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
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
	tokenOK *bool
	tokenError string
	tokenCheckedAt time.Time
	healthLatencyMS float64
	recoveryAttempts int
	lastRecoveryAttempt time.Time
	lastRecoverySuccess time.Time
	recoveryError string
	subscription string
	userID string
}

func NewTidal(settings config.Settings, client *http.Client) *Tidal {
	if client == nil {
		client = &http.Client{Timeout: time.Duration(settings.QobuzTimeoutSeconds * float64(time.Second))}
	}
	t := &Tidal{settings: settings, client: client, userID: ""}
	t.loadSavedToken()
	return t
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

func (t *Tidal) refreshLocked(ctx context.Context) (resultErr error) {
	t.recoveryAttempts++
	t.lastRecoveryAttempt=time.Now()
	defer func(){if resultErr!=nil{t.recoveryError=resultErr.Error()}else{t.lastRecoverySuccess=time.Now();t.recoveryError=""}}()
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
		User struct { UserID string `json:"userId"`; CountryCode string `json:"countryCode"` } `json:"user"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&payload); err != nil { return fmt.Errorf("invalid Tidal token response: %w", err) }
	if resp.StatusCode != http.StatusOK || payload.AccessToken == "" { return fmt.Errorf("Tidal token refresh rejected (HTTP %d)", resp.StatusCode) }
	t.settings.TidalAccessToken = payload.AccessToken
	if payload.RefreshToken != "" { t.settings.TidalRefreshToken = payload.RefreshToken }
	if payload.ExpiresIn <= 0 { payload.ExpiresIn = 86400 }
	t.settings.TidalTokenExpiresAt = time.Now().Unix() + payload.ExpiresIn
	if payload.User.UserID!="" { t.userID=payload.User.UserID }
	if payload.User.CountryCode!="" { t.settings.TidalCountryCode=strings.ToUpper(payload.User.CountryCode) }
	if err := t.writeSavedToken(savedTidalToken{AccessToken:t.settings.TidalAccessToken, RefreshToken:t.settings.TidalRefreshToken, ExpiresAt:t.settings.TidalTokenExpiresAt, UserID:t.userID, CountryCode:t.settings.TidalCountryCode}); err != nil { return fmt.Errorf("persist refreshed Tidal token: %w", err) }
	return nil
}

func (t *Tidal) request(ctx context.Context, path string, params url.Values) (map[string]any, int, error) {
	base, err := url.Parse(strings.TrimRight(t.settings.TidalAPIBaseURL, "/") + "/" + strings.TrimLeft(path, "/"))
	if err != nil || base.Scheme != "https" || base.Host == "" || base.User != nil {
		return nil, 0, fmt.Errorf("invalid Tidal API URL")
	}
	values := base.Query()
	values.Set("countryCode", t.settings.TidalCountryCode)
	for key, entries := range params {
		for _, value := range entries { values.Add(key, value) }
	}
	base.RawQuery = values.Encode()

	t.mu.Lock()
	token := t.settings.TidalAccessToken
	t.mu.Unlock()

	var lastErr error
	for attempt := 0; attempt < 3; attempt++ {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, base.String(), nil)
		if err != nil { return nil, 0, err }
		req.Header.Set("Accept", "application/json")
		req.Header.Set("Authorization", "Bearer " + token)
		resp, err := t.client.Do(req)
		if err != nil {
			lastErr = fmt.Errorf("Tidal request failed: %w", err)
		} else {
			raw, readErr := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
			resp.Body.Close()
			if readErr != nil {
				lastErr = fmt.Errorf("read Tidal response: %w", readErr)
			} else if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode == http.StatusBadGateway || resp.StatusCode == http.StatusServiceUnavailable || resp.StatusCode == http.StatusGatewayTimeout {
				if attempt == 2 { return nil, resp.StatusCode, fmt.Errorf("Tidal temporarily unavailable (HTTP %d)", resp.StatusCode) }
			} else {
				var body map[string]any
				if len(raw) == 0 { body = map[string]any{} } else if err := json.Unmarshal(raw, &body); err != nil {
					return nil, resp.StatusCode, fmt.Errorf("invalid Tidal response: %w", err)
				}
				return body, resp.StatusCode, nil
			}
		}
		if attempt == 2 { return nil, 0, lastErr }
		delay := time.Duration(200*(1<<attempt)) * time.Millisecond
		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			if !timer.Stop() { <-timer.C }
			return nil, 0, ctx.Err()
		case <-timer.C:
		}
	}
	return nil, 0, lastErr
}


var tidalQualityPlans = map[string][]string{"max":{"HI_RES_LOSSLESS","LOSSLESS","HIGH"},"lossless":{"LOSSLESS","HIGH"},"high":{"HIGH","LOW"},"low":{"LOW"}}

func (t *Tidal) Resolve(ctx context.Context, trackID, tier, audioMode string) (contract.Stream, error) {
	id:=strings.TrimSpace(strings.TrimPrefix(trackID,"tidal:"))
	if id=="" || strings.ContainsAny(id,"/?#") { return contract.Stream{},fmt.Errorf("invalid Tidal track ID") }
	if err:=t.ensureToken(ctx); err!=nil { return contract.Stream{},err }
	plan:=tidalQualityPlans[quality.Normalize(tier)]; if len(plan)==0 { plan=tidalQualityPlans["max"] }
	atmos:=strings.EqualFold(audioMode,"DOLBY_ATMOS") || strings.Contains(strings.ToLower(tier),"atmos") || strings.EqualFold(tier,"spatial")
	endpoints:=[]string{"tracks/"+url.PathEscape(id)+"/playbackinfopostpaywall","tracks/"+url.PathEscape(id)+"/playbackinfo"}
	var last error
	if atmos { for _,ep:=range endpoints { for _,q:=range []string{"LOSSLESS","HIGH","LOW","HI_RES_LOSSLESS"} { out,err:=t.playback(ctx,ep,q,true); if err==nil && (out.Codec=="eac3" || out.Codec=="ac4") {return out,nil}; if err!=nil {last=err} else {last=fmt.Errorf("Tidal did not return an Atmos rendition")} } } }
	for _,ep:=range endpoints { for _,q:=range plan { out,err:=t.playback(ctx,ep,q,false);if err==nil{return out,nil};last=err } }
	if last==nil {last=fmt.Errorf("Tidal did not return a playable stream")};return contract.Stream{},last
}

func (t *Tidal) playback(ctx context.Context, endpoint, requested string, atmos bool) (contract.Stream,error) {
	params:=url.Values{"playbackmode":{"STREAM"},"assetpresentation":{"FULL"},"audioquality":{requested}}
	if atmos {params.Set("audioMode","DOLBY_ATMOS")}
	body,status,err:=t.request(ctx,endpoint,params);if err!=nil{return contract.Stream{},err}
	if status==http.StatusUnauthorized {if err=t.refresh(ctx);err!=nil{return contract.Stream{},err};body,status,err=t.request(ctx,endpoint,params);if err!=nil{return contract.Stream{},err}}
	if status<200||status>=300{return contract.Stream{},fmt.Errorf("Tidal playback returned HTTP %d",status)}
	encoded:=strings.TrimSpace(fmt.Sprint(body["manifest"]));if encoded==""||encoded=="<nil>"{return contract.Stream{},fmt.Errorf("Tidal returned an empty playback manifest")}
	raw,err:=base64.StdEncoding.DecodeString(encoded);if err!=nil{raw,err=base64.RawStdEncoding.DecodeString(encoded)};if err!=nil{return contract.Stream{},fmt.Errorf("invalid Tidal playback manifest: %w",err)}
	mime:=strings.ToLower(stringField(body,"manifestMimeType"));aq:=strings.ToUpper(stringField(body,"audioQuality"));if aq==""{aq=requested}
	mode:=strings.ToUpper(stringField(body,"audioMode"));isAtmos:=atmos||mode=="DOLBY_ATMOS"
	depth,rate:=positiveInt(body["bitDepth"]),positiveInt(body["sampleRate"])
	streamURL,codec,container:="","","";var bitrate *int
	if strings.Contains(mime,"vnd.tidal.bts") {
		var bts struct{EncryptionType string `json:"encryptionType"`;URLs []string `json:"urls"`;Codecs string `json:"codecs"`;Bitrate int `json:"bitrate"`}
		if err:=json.Unmarshal(raw,&bts);err!=nil{return contract.Stream{},err}
		if bts.EncryptionType!=""&&!strings.EqualFold(bts.EncryptionType,"NONE"){return contract.Stream{},fmt.Errorf("Tidal returned an encrypted stream")}
		if len(bts.URLs)==0{return contract.Stream{},fmt.Errorf("Tidal manifest has no stream URL")};streamURL=bts.URLs[0]
		c:=strings.ToLower(bts.Codecs)
		switch {case strings.Contains(c,"eac3")||strings.Contains(c,"ec-3")||strings.Contains(c,"ec3"):codec,container,isAtmos="eac3","m4a",true;if rate==nil{rate=intPointer(48000)};if depth==nil{depth=intPointer(16)};v:=bts.Bitrate;if v<=0{v=768000};bitrate=&v
		case strings.Contains(c,"ac-4")||strings.Contains(c,"ac4"):codec,container,isAtmos="ac4","m4a",true;if rate==nil{rate=intPointer(48000)};if depth==nil{depth=intPointer(16)};v:=bts.Bitrate;if v<=0{v=448000};bitrate=&v
		case strings.Contains(c,"flac"):codec,container="flac","flac"
		default:codec,container="aac","m4a";if rate==nil{rate=intPointer(44100)};if depth==nil{depth=intPointer(16)};v:=bts.Bitrate;if v<=0{v=320000};bitrate=&v}
	} else if strings.Contains(mime,"dash+xml")||strings.HasPrefix(strings.TrimSpace(string(raw)),"<") {
		if len(raw)>64<<10 { return contract.Stream{},fmt.Errorf("Tidal DASH manifest exceeds 64 KiB limit") }
		directURL,mpdRate,mpdCodec,hasSegments,parseErr:=parseTidalDASHMetadata(string(raw))
		if parseErr!=nil { return contract.Stream{},fmt.Errorf("invalid Tidal DASH manifest") }
		if rate==nil&&mpdRate>0 { rate=intPointer(mpdRate) }
		c:=strings.ToLower(mpdCodec)
		switch {
		case strings.Contains(c,"eac3")||strings.Contains(c,"ec-3")||strings.Contains(c,"ec3"):
			codec,container,isAtmos="eac3","m4a",true
			if rate==nil {rate=intPointer(48000)};if depth==nil {depth=intPointer(16)};bitrate=intPointer(768000)
		case strings.Contains(c,"ac-4")||strings.Contains(c,"ac4"):
			codec,container,isAtmos="ac4","m4a",true
			if rate==nil {rate=intPointer(48000)};if depth==nil {depth=intPointer(16)};bitrate=intPointer(448000)
		case c!=""&&!strings.Contains(c,"flac"):
			codec,container="aac","m4a"
			if rate==nil {rate=intPointer(44100)};if depth==nil {depth=intPointer(16)};bitrate=intPointer(320000)
		default:
			codec,container="flac","flac"
			if depth==nil {if strings.Contains(aq,"HI_RES")||(rate!=nil&&*rate>48000){depth=intPointer(24)}else{depth=intPointer(16)}}
			if rate==nil {if depth!=nil&&*depth>=24{rate=intPointer(96000)}else{rate=intPointer(44100)}}
		}
		if directURL!=""&&!hasSegments { streamURL=directURL
		} else if hasSegments {
			label:=tidalStreamLabel(codec,depth,rate,aq,isAtmos)
			if isAtmos {details:="E-AC-3 JOC";if codec=="ac4"{details="AC-4"};label=fmt.Sprintf("Dolby Atmos (%s · %g kHz)",details,float64(*rate)/1000)}
			return contract.Stream{Format:codec,Quality:label,Codec:codec,Container:container,Manifest:"dash",ManifestData:string(raw),Encrypted:false,SampleRate:rate,BitDepth:depth,Bitrate:bitrate,IsAtmos:isAtmos,AudioMode:optionalString(mode)},nil
		} else { return contract.Stream{},fmt.Errorf("Tidal DASH manifest has no usable media URL") }
	} else {return contract.Stream{},fmt.Errorf("unsupported Tidal manifest type %q",mime)}
	u,err:=url.Parse(streamURL);if err!=nil||u.Scheme!="https"||u.Host==""||u.User!=nil{return contract.Stream{},fmt.Errorf("Tidal returned an unsafe stream URL")}
	if codec=="flac"{if depth==nil{if strings.Contains(aq,"HI_RES"){depth=intPointer(24)}else{depth=intPointer(16)}};if rate==nil{rate=intPointer(44100)}}
	label:=tidalStreamLabel(codec,depth,rate,aq,isAtmos);if mode==""&&isAtmos{mode="DOLBY_ATMOS"}
	return contract.Stream{URL:streamURL,Format:codec,Quality:label,Codec:codec,Container:container,Encrypted:false,SampleRate:rate,BitDepth:depth,Bitrate:bitrate,IsAtmos:isAtmos,AudioMode:optionalString(mode)},nil
}

func parseTidalDASHMetadata(mpd string)(directURL string,sampleRate int,codec string,hasSegments bool,err error) {
	decoder:=xml.NewDecoder(strings.NewReader(mpd))
	baseURLs:=make([]string,0,2)
	for {
		token,e:=decoder.Token()
		if e==io.EOF {break};if e!=nil{return "",0,"",false,e}
		switch item:=token.(type) {
		case xml.StartElement:
			switch item.Name.Local {
			case "Representation":
				for _,attr:=range item.Attr {switch attr.Name.Local {
					case "audioSamplingRate":if n,pe:=strconv.Atoi(attr.Value);pe==nil&&n>0{sampleRate=n}
					case "codecs":if attr.Value!=""{codec=strings.ToLower(attr.Value)}
				}}
			case "SegmentTemplate","SegmentList","SegmentTimeline":hasSegments=true
			case "BaseURL":
				var value string
				if e:=decoder.DecodeElement(&value,&item);e==nil {value=strings.TrimSpace(value);u,pe:=url.Parse(value);if pe==nil&&u.Scheme=="https"&&u.Host!=""&&u.User==nil{baseURLs=append(baseURLs,u.String())}}
			}
		}
	}
	if hasSegments&&len(baseURLs)==0{return "",0,"",false,fmt.Errorf("segmented Tidal DASH manifest has no absolute HTTPS BaseURL")}
	if !hasSegments&&len(baseURLs)==1{directURL=baseURLs[0]}
	return directURL,sampleRate,codec,hasSegments,nil
}

func positiveInt(v any)*int{switch n:=v.(type){case float64:if n>0{x:=int(n);return &x};case int:if n>0{x:=n;return &x}};return nil}
func intPointer(n int)*int{return &n}
func optionalString(s string)*string{if s==""{return nil};return &s}
func tidalStreamLabel(codec string,depth,rate *int,aq string,atmos bool)string{if atmos{label:="Dolby Atmos";if codec=="eac3"{label+=" (E-AC-3 JOC)"};if codec=="ac4"{label+=" (AC-4)"};if rate!=nil{label+=fmt.Sprintf(" · %g kHz",float64(*rate)/1000)};return label};if codec!="flac"{return "AAC 320 kbps"};prefix:="Lossless";if(depth!=nil&&*depth>=24)||(rate!=nil&&*rate>48000)||strings.Contains(aq,"HI_RES"){prefix="Hi-Res"};if depth!=nil&&rate!=nil{return fmt.Sprintf("%s · %d-bit / %g kHz",prefix,*depth,float64(*rate)/1000)};return prefix}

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

type TidalDeviceAuth struct {
	DeviceCode string `json:"deviceCode"`
	UserCode string `json:"userCode"`
	VerificationURI string `json:"verificationUri"`
	VerificationURIComplete string `json:"verificationUriComplete"`
	ExpiresIn int `json:"expiresIn"`
	Interval int `json:"interval"`
}

type TidalDeviceToken struct {
	AccessToken string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	TokenType string `json:"token_type"`
	ExpiresIn int64 `json:"expires_in"`
	UserID string `json:"user_id"`
	User struct { UserID string `json:"userId"`; CountryCode string `json:"countryCode"` } `json:"user"`
}

// StartDeviceLogin begins Tidal's OAuth device authorization flow.
func (t *Tidal) StartDeviceLogin(ctx context.Context) (TidalDeviceAuth, error) {
	endpoint, err := t.authEndpoint("device_authorization")
	if err != nil { return TidalDeviceAuth{}, err }
	form := url.Values{"client_id": {t.settings.TidalClientID}, "scope": {"r_usr w_usr w_sub"}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(form.Encode()))
	if err != nil { return TidalDeviceAuth{}, err }
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	resp, err := t.client.Do(req)
	if err != nil { return TidalDeviceAuth{}, fmt.Errorf("Tidal device authorization failed: %w", err) }
	defer resp.Body.Close()
	var pending TidalDeviceAuth
	if resp.StatusCode != http.StatusOK { return pending, fmt.Errorf("Tidal device authorization rejected (HTTP %d)", resp.StatusCode) }
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&pending); err != nil { return pending, fmt.Errorf("invalid Tidal device authorization response") }
	if pending.DeviceCode == "" || pending.UserCode == "" { return pending, fmt.Errorf("Tidal returned incomplete device authorization") }
	if pending.ExpiresIn <= 0 || pending.ExpiresIn > 1800 { pending.ExpiresIn = 300 }
	if pending.Interval < 2 || pending.Interval > 60 { pending.Interval = 2 }
	pending.VerificationURI = safeTidalVerificationURL(pending.VerificationURI, "https://link.tidal.com")
	pending.VerificationURIComplete = safeTidalVerificationURL(pending.VerificationURIComplete, "")
	return pending, nil
}

// PollDeviceLogin performs one OAuth device-code poll. A nil token means approval is pending.
func (t *Tidal) PollDeviceLogin(ctx context.Context, deviceCode string) (*TidalDeviceToken, error) {
	deviceCode = strings.TrimSpace(deviceCode)
	if deviceCode == "" || len(deviceCode) > 512 { return nil, fmt.Errorf("invalid Tidal device code") }
	endpoint, err := t.authEndpoint("token")
	if err != nil { return nil, err }
	form := url.Values{
		"client_id": {t.settings.TidalClientID},
		"client_secret": {t.settings.TidalClientSecret},
		"device_code": {deviceCode},
		"grant_type": {"urn:ietf:params:oauth:grant-type:device_code"},
		"scope": {"r_usr w_usr w_sub"},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(form.Encode()))
	if err != nil { return nil, err }
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	resp, err := t.client.Do(req)
	if err != nil { return nil, fmt.Errorf("Tidal device token poll failed: %w", err) }
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil { return nil, err }
	if resp.StatusCode == http.StatusOK {
		var token TidalDeviceToken
		if err := json.Unmarshal(raw, &token); err != nil || token.AccessToken == "" { return nil, fmt.Errorf("invalid Tidal device token response") }
		return &token, nil
	}
	var failure struct { Error string `json:"error"`; SubStatus int `json:"sub_status"` }
	_ = json.Unmarshal(raw, &failure)
	switch strings.ToLower(failure.Error) {
	case "authorization_pending", "slow_down":
		return nil, nil
	case "expired_token", "access_denied":
		return nil, fmt.Errorf("Tidal device authorization %s", strings.ToLower(failure.Error))
	}
	if resp.StatusCode == http.StatusBadRequest && failure.SubStatus == 1002 { return nil, nil }
	return nil, fmt.Errorf("Tidal device token poll rejected (HTTP %d)", resp.StatusCode)
}

func (t *Tidal) authEndpoint(path string) (string, error) {
	u, err := url.Parse(strings.TrimRight(t.settings.TidalAuthBaseURL, "/") + "/" + strings.TrimLeft(path, "/"))
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil { return "", fmt.Errorf("invalid Tidal auth URL") }
	return u.String(), nil
}

func safeTidalVerificationURL(raw, fallback string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" { return fallback }
	if !strings.Contains(raw, "://") { raw = "https://" + raw }
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.User != nil || !strings.EqualFold(u.Hostname(), "link.tidal.com") { return fallback }
	return u.String()
}

type savedTidalToken struct {
	AccessToken string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	ExpiresAt int64 `json:"expires_at"`
	UserID string `json:"user_id,omitempty"`
	CountryCode string `json:"country_code,omitempty"`
}

func (t *Tidal) tokenFilePath() string {
	return filepath.Join(t.settings.DataDir, "tidal-token.json")
}

func (t *Tidal) loadSavedToken() {
	if strings.TrimSpace(t.settings.DataDir)=="" { return }
	path := t.tokenFilePath()
	raw, err := os.ReadFile(path)
	if err != nil { return }
	var saved savedTidalToken
	if json.Unmarshal(raw, &saved) != nil || saved.AccessToken == "" { return }
	t.settings.TidalAccessToken = saved.AccessToken
	t.settings.TidalRefreshToken = saved.RefreshToken
	t.settings.TidalTokenExpiresAt = saved.ExpiresAt
	t.userID = saved.UserID
	if saved.CountryCode!="" { t.settings.TidalCountryCode=saved.CountryCode }
}

// SaveDeviceToken persists OAuth credentials with owner-only filesystem permissions.
func (t *Tidal) SaveDeviceToken(token TidalDeviceToken) error {
	if strings.TrimSpace(token.AccessToken) == "" || strings.TrimSpace(token.RefreshToken) == "" {
		return fmt.Errorf("Tidal returned incomplete credentials")
	}
	if token.ExpiresIn <= 0 || token.ExpiresIn > 365*24*60*60 { return fmt.Errorf("invalid Tidal token lifetime") }
	if strings.TrimSpace(t.settings.DataDir) == "" { return fmt.Errorf("Tidal token storage directory is not configured") }
	expiresAt := time.Now().Add(time.Duration(token.ExpiresIn)*time.Second).Unix()
	userID:=strings.TrimSpace(token.UserID);if userID==""{userID=strings.TrimSpace(token.User.UserID)}
	country:=strings.ToUpper(strings.TrimSpace(token.User.CountryCode));if country==""{country=t.settings.TidalCountryCode}
	saved := savedTidalToken{AccessToken:token.AccessToken, RefreshToken:token.RefreshToken, ExpiresAt:expiresAt, UserID:userID, CountryCode:country}
	if err := t.writeSavedToken(saved); err != nil { return err }
	t.mu.Lock()
	t.settings.TidalAccessToken = token.AccessToken
	t.settings.TidalRefreshToken = token.RefreshToken
	t.settings.TidalTokenExpiresAt = expiresAt
	t.userID = userID
	if token.User.CountryCode!="" { t.settings.TidalCountryCode=strings.ToUpper(token.User.CountryCode) }
	t.mu.Unlock()
	return nil
}

func (t *Tidal) writeSavedToken(saved savedTidalToken) error {
	if strings.TrimSpace(t.settings.DataDir) == "" { return fmt.Errorf("Tidal token storage directory is not configured") }
	raw, err := json.Marshal(saved)
	if err != nil { return err }
	dir := t.settings.DataDir
	if err := os.MkdirAll(dir, 0700); err != nil { return fmt.Errorf("create Tidal token directory: %w", err) }
	if err := os.Chmod(dir, 0700); err != nil { return fmt.Errorf("secure Tidal token directory: %w", err) }
	tmp, err := os.CreateTemp(dir, ".tidal-token-*")
	if err != nil { return fmt.Errorf("create Tidal token file: %w", err) }
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if err := tmp.Chmod(0600); err != nil { tmp.Close(); return err }
	if _, err := tmp.Write(raw); err != nil { tmp.Close(); return err }
	if err := tmp.Sync(); err != nil { tmp.Close(); return err }
	if err := tmp.Close(); err != nil { return err }
	if err := os.Rename(tmpName, t.tokenFilePath()); err != nil { return fmt.Errorf("save Tidal token: %w", err) }
	return nil
}

type TidalStatus struct {
	Configured bool `json:"configured"`
	Healthy bool `json:"healthy"`
	TokenOK *bool `json:"token_ok"`
	TokenError string `json:"token_error,omitempty"`
	TokenCheckedAt *time.Time `json:"token_checked_at,omitempty"`
	Subscription string `json:"subscription,omitempty"`
	CountryCode string `json:"country_code,omitempty"`
	UserID string `json:"user_id,omitempty"`
	HealthLatencyMS float64 `json:"health_latency_ms,omitempty"`
	RecoveryAttempts int `json:"recovery_attempts"`
	LastRecoveryAttempt *time.Time `json:"last_recovery_attempt,omitempty"`
	LastRecoverySuccess *time.Time `json:"last_recovery_success,omitempty"`
	RecoveryError string `json:"recovery_error,omitempty"`
}

func (t *Tidal) Status() TidalStatus {
	t.mu.Lock()
	defer t.mu.Unlock()
	configured:=t.settings.TidalAccessToken!=""||t.settings.TidalRefreshToken!=""
	status:=TidalStatus{Configured:configured,Healthy:configured&&t.tokenOK!=nil&&*t.tokenOK,TokenOK:t.tokenOK,TokenError:t.tokenError,Subscription:t.subscription,CountryCode:t.settings.TidalCountryCode,UserID:t.userID,HealthLatencyMS:t.healthLatencyMS,RecoveryAttempts:t.recoveryAttempts,RecoveryError:t.recoveryError}
	if !t.lastRecoveryAttempt.IsZero(){attempt:=t.lastRecoveryAttempt;status.LastRecoveryAttempt=&attempt}
	if !t.lastRecoverySuccess.IsZero(){success:=t.lastRecoverySuccess;status.LastRecoverySuccess=&success}
	if !t.tokenCheckedAt.IsZero(){checked:=t.tokenCheckedAt;status.TokenCheckedAt=&checked}
	return status
}

// CheckHealth validates the current OAuth session against Tidal and records account metadata.
func (t *Tidal) CheckHealth(ctx context.Context) TidalStatus {
	started:=time.Now()
	if err:=t.ensureToken(ctx);err!=nil{return t.recordHealthFailure(err,started)}
	body,status,err:=t.request(ctx,"sessions",nil)
	if err!=nil{return t.recordHealthFailure(err,started)}
	if status==http.StatusUnauthorized {
		if err:=t.refresh(ctx);err!=nil{return t.recordHealthFailure(err,started)}
		body,status,err=t.request(ctx,"sessions",nil)
		if err!=nil{return t.recordHealthFailure(err,started)}
	}
	if status!=http.StatusOK{return t.recordHealthFailure(fmt.Errorf("Tidal session check returned HTTP %d",status),started)}
	t.mu.Lock()
	if country:=strings.ToUpper(strings.TrimSpace(stringField(body,"countryCode")));country!=""{t.settings.TidalCountryCode=country}
	if userID:=strings.TrimSpace(stringField(body,"userId"));userID!=""{t.userID=userID}
	t.subscription=""
	userID:=t.userID
	t.mu.Unlock()
	if userID!="" {
		params:=url.Values{"countryCode":{t.settings.TidalCountryCode}}
		sub,subStatus,subErr:=t.request(ctx,"users/"+url.PathEscape(userID)+"/subscription",params)
		if subErr==nil&&subStatus==http.StatusOK {
			subscription:=""
			if nested,ok:=sub["subscription"].(map[string]any);ok{subscription=stringField(nested,"type")}
			if subscription==""{subscription=stringField(sub,"status")}
			if subscription!=""{t.mu.Lock();t.subscription="Tidal "+subscription;t.mu.Unlock()}
		}
	}
	t.mu.Lock()
	if t.subscription==""{t.subscription="Tidal ("+t.settings.TidalCountryCode+")"}
	ok:=true;t.tokenOK=&ok;t.tokenError="";t.tokenCheckedAt=time.Now();t.healthLatencyMS=float64(time.Since(started).Microseconds())/1000
	t.mu.Unlock()
	return t.Status()
}

func (t *Tidal) recordHealthFailure(err error, started time.Time) TidalStatus {
	t.mu.Lock()
	ok:=false;t.tokenOK=&ok;t.tokenError=err.Error();t.tokenCheckedAt=time.Now();t.healthLatencyMS=float64(time.Since(started).Microseconds())/1000
	t.mu.Unlock()
	return t.Status()
}

// Logout removes persisted credentials and clears the in-memory session.
func (t *Tidal) Logout() error {
	t.mu.Lock()
	defer t.mu.Unlock()
	if strings.TrimSpace(t.settings.DataDir)!="" { if err:=os.Remove(t.tokenFilePath());err!=nil&&!os.IsNotExist(err){return fmt.Errorf("remove Tidal token file: %w",err)} }
	t.settings.TidalAccessToken=""
	t.settings.TidalRefreshToken=""
	t.settings.TidalTokenExpiresAt=0
	t.userID=""
	t.subscription=""
	t.tokenOK=nil
	t.tokenError=""
	t.tokenCheckedAt=time.Time{}
	t.healthLatencyMS=0
	t.recoveryAttempts=0
	t.lastRecoveryAttempt=time.Time{}
	t.lastRecoverySuccess=time.Time{}
	t.recoveryError=""
	return nil
}

const defaultTidalHealthInterval = 5 * time.Minute

// RunHealthMonitor checks a configured Tidal account immediately and then periodically.
// It exits when ctx is cancelled and skips checks when no account is connected.
func (t *Tidal) RunHealthMonitor(ctx context.Context, interval time.Duration, onResult func(TidalStatus)) {
	if interval <= 0 { interval = defaultTidalHealthInterval }
	check := func() {
		if !t.Status().Configured { return }
		checkCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
		status := t.CheckHealth(checkCtx)
		cancel()
		if onResult != nil { onResult(status) }
	}
	check()
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			check()
		}
	}
}
