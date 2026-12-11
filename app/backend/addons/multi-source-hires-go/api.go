package main

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/syrrnight/daze/migration/multi-source-hires/multisource"
)

var manifest = map[string]any{
	"id": "app.aveu.night.multi-source-hires", "name": "aveu Multi-Source Hi-Res", "version": "1.0.0",
	"description": "Searches multiple catalogues and resolves lossless and hi-res audio with provider fallback.",
	"resources": []string{"search", "stream"}, "aveuAuth": false, "checkValidLossless": 0, "allowDownloads": 1,
	"settings": []any{
		map[string]any{"key":"quality","type":"select","default":"lossless","options":[]any{map[string]string{"label":"Lossless (FLAC, up to 24/192)","value":"lossless"},map[string]string{"label":"High (FLAC, up to 24/96)","value":"high"},map[string]string{"label":"Low (data saver)","value":"low"}}},
		map[string]any{"key":"atmos","type":"select","default":"stereo","options":[]any{map[string]string{"label":"Stereo only","value":"stereo"},map[string]string{"label":"Dolby Atmos when available","value":"auto"}}},
	},
}

type apiHandler struct {
	client *http.Client
	qobuz *multisource.QobuzResolver
	tidal *multisource.TidalResolver
	arcod *multisource.ArcodResolver
	monochrome *multisource.MonochromeResolver
	metadata *multisource.Cache[multisource.Track]
	dash *multisource.Cache[string]
	search func(context.Context, *http.Client, string, string) ([]multisource.Track, error)
}

func newAPIHandler() http.Handler {
	client := &http.Client{Timeout: 8*time.Second}
	return (&apiHandler{client:client,qobuz:multisource.NewQobuzResolver(client),tidal:multisource.NewTidalResolver(client),arcod:multisource.NewArcodResolver(client),monochrome:multisource.NewMonochromeResolver(),metadata:multisource.NewCache[multisource.Track](30*time.Minute,2000),dash:multisource.NewCache[string](2*time.Hour,256),search:multisource.SearchCatalogues}).routes()
}

func (h *apiHandler) routes() http.Handler {
	if h.metadata == nil { h.metadata = multisource.NewCache[multisource.Track](30*time.Minute,2000) }
	if h.dash == nil { h.dash = multisource.NewCache[string](2*time.Hour,256) }
	if h.arcod == nil { h.arcod = multisource.NewArcodResolver(h.client) }
	if h.monochrome == nil { h.monochrome = multisource.NewMonochromeResolver() }
	mux := http.NewServeMux()
	mux.HandleFunc("/",h.handle)
	return cors(mux)
}

func cors(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter,r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin","*")
		w.Header().Set("Access-Control-Allow-Methods","GET, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers","Content-Type, X-Admin-Token")
		if r.Method == http.MethodOptions { w.WriteHeader(http.StatusNoContent); return }
		next.ServeHTTP(w,r)
	})
}

func writeJSON(w http.ResponseWriter,status int,body any) {
	w.Header().Set("Content-Type","application/json; charset=utf-8")
	w.Header().Set("Cache-Control","no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func (h *apiHandler) handle(w http.ResponseWriter,r *http.Request) {
	path := strings.TrimRight(r.URL.Path,"/")
	if strings.HasPrefix(path,"/auth/tidal/") {
		if r.Method!=http.MethodPost { w.Header().Set("Allow","POST, OPTIONS");writeJSON(w,http.StatusMethodNotAllowed,map[string]string{"error":"method not allowed"});return }
		if !authorizedTidalAdmin(r) { writeJSON(w,http.StatusUnauthorized,map[string]string{"error":"unauthorized"});return }
		if h.tidal==nil||h.tidal.Native==nil { writeJSON(w,http.StatusServiceUnavailable,map[string]string{"error":"Tidal authentication is not configured"});return }
		switch path {
		case "/auth/tidal/device":
			pending,err:=h.tidal.Native.StartDeviceAuth(r.Context());if err!=nil{writeJSON(w,http.StatusBadGateway,map[string]string{"error":"could not start Tidal device login"});return}
			writeJSON(w,http.StatusOK,pending)
		case "/auth/tidal/poll":
			authorized,err:=h.tidal.Native.PollDeviceAuth(r.Context());if err!=nil{if authorized{writeJSON(w,http.StatusInternalServerError,map[string]string{"status":"authorized","warning":"token persistence failed"})}else{writeJSON(w,http.StatusBadRequest,map[string]string{"error":"Tidal device login failed or expired"})};return}
			status:="pending";if authorized{status="authorized"}
			writeJSON(w,http.StatusOK,map[string]string{"status":status})
		default: writeJSON(w,http.StatusNotFound,map[string]string{"error":"not found"})
		}
		return
	}
	if r.Method != http.MethodGet {
		w.Header().Set("Allow","GET, OPTIONS")
		writeJSON(w,http.StatusMethodNotAllowed,map[string]string{"error":"method not allowed"})
		return
	}
	if path == "" || path == "/manifest.json" { writeJSON(w,http.StatusOK,manifest); return }
	switch {
	case strings.HasPrefix(path,"/dash/") && strings.HasSuffix(path,".mpd"):
		id:=strings.TrimSuffix(strings.TrimPrefix(path,"/dash/"),".mpd")
		if len(id)!=24 { writeJSON(w,http.StatusNotFound,map[string]string{"error":"manifest not found"}); return }
		if _,err:=hex.DecodeString(id);err!=nil { writeJSON(w,http.StatusNotFound,map[string]string{"error":"manifest not found"}); return }
		mpd,ok:=h.dash.Get(id);if !ok { writeJSON(w,http.StatusNotFound,map[string]string{"error":"manifest expired or not found"}); return }
		w.Header().Set("Content-Type","application/dash+xml; charset=utf-8")
		w.Header().Set("Cache-Control","private, max-age=300")
		w.WriteHeader(http.StatusOK);_,_=w.Write([]byte(mpd))
	case path == "/health":
		writeJSON(w,http.StatusOK,map[string]any{"ok":true,"service":"multi-source-hires-go"})
	case path == "/search":
		query := strings.TrimSpace(r.URL.Query().Get("q"))
		if query == "" { writeJSON(w,http.StatusOK,map[string]any{"tracks":[]multisource.Track{}}); return }
		tracks,err := h.search(r.Context(),h.client,query,os.Getenv("MONOCHROME_INDEX_BASE_URL"))
		for _,track := range tracks { h.metadata.Set(track.ID,track) }
		if err != nil { writeJSON(w,http.StatusOK,map[string]any{"tracks":[]multisource.Track{},"error":err.Error()}); return }
		writeJSON(w,http.StatusOK,map[string]any{"tracks":tracks})
	case strings.HasPrefix(path,"/stream/"):
		id := strings.TrimPrefix(path,"/stream/")
		var stream *multisource.ResolvedStream
		var err error
		switch {
		case strings.HasPrefix(id,"qb:"): stream,err = h.qobuz.Resolve(r.Context(),id,r.URL.Query().Get("quality"))
		case strings.HasPrefix(id,"td:"): stream,err = h.tidal.ResolveQuality(r.Context(),id,r.URL.Query().Get("quality"),r.URL.Query().Get("atmos"))
		case strings.HasPrefix(id,"ar:"): stream,err = h.arcod.Resolve(r.Context(),id,r.URL.Query().Get("quality"))
		case strings.HasPrefix(id,"mc:"): stream,err = h.monochrome.Resolve(id)
		case strings.HasPrefix(id,"dz:"),strings.HasPrefix(id,"ne:"): stream,err = h.resolveCross(r.Context(),id,r.URL.Query().Get("quality"))
		default: writeJSON(w,http.StatusNotFound,map[string]string{"error":"not available in this addon"}); return
		}
		if err != nil { writeJSON(w,http.StatusBadGateway,map[string]string{"error":"provider resolution failed"}); return }
		if stream == nil { writeJSON(w,http.StatusNotFound,map[string]string{"error":"not available in this addon"}); return }
		if stream.Manifest=="dash" {
			if stream.ManifestData==""||len(stream.ManifestData)>64<<10 { writeJSON(w,http.StatusBadGateway,map[string]string{"error":"invalid DASH manifest"}); return }
			sum:=sha256.Sum256([]byte(stream.ManifestData));manifestID:=hex.EncodeToString(sum[:])[:24]
			h.dash.Set(manifestID,stream.ManifestData)
			stream.ManifestData=""
			stream.URL=dashManifestURL(r,manifestID)
		}
		writeJSON(w,http.StatusOK,stream)
	default:
		writeJSON(w,http.StatusNotFound,map[string]string{"error":"not found"})
	}
}


func (h *apiHandler) resolveCross(ctx context.Context,id,quality string)(*multisource.ResolvedStream,error) {
	meta,ok:=h.metadata.Get(id)
	if !ok || strings.TrimSpace(meta.Title)=="" { return nil,nil }
	query:=strings.TrimSpace(meta.Artist+" "+meta.Title)
	type result struct{ tracks []multisource.Track }
	results:=make([]result,2)
	var wg sync.WaitGroup
	wg.Add(2)
	go func(){defer wg.Done();results[0].tracks,_=multisource.SearchMonochrome(ctx,h.client,query,os.Getenv("MONOCHROME_INDEX_BASE_URL"))}()
	go func(){defer wg.Done();results[1].tracks,_=multisource.SearchArcod(ctx,h.client,query,os.Getenv("ARCOD_BASE_URL"))}()
	wg.Wait()
	var best *multisource.Track
	bestScore:=0
	for _,group:=range results {
		for i:=range group.tracks {
			candidate:=&group.tracks[i]
			score:=crossMatchScore(meta,*candidate)
			if score>bestScore { bestScore=score;best=candidate }
		}
	}
	if best==nil { return nil,nil }
	switch {
	case strings.HasPrefix(best.ID,"mc:"): return h.monochrome.Resolve(best.ID)
	case strings.HasPrefix(best.ID,"ar:"): return h.arcod.Resolve(ctx,best.ID,quality)
	default: return nil,nil
	}
}

func crossMatchScore(source,candidate multisource.Track) int {
	norm:=func(v string) string { return strings.TrimSpace(strings.ToLower(multisourceText(v))) }
	if norm(source.Title)==""||norm(source.Title)!=norm(candidate.Title) { return 0 }
	if !artistNamesOverlap(source.Artist,candidate.Artist) { return 0 }
	score:=60
	if source.Duration>0&&candidate.Duration>0 {
		drift:=source.Duration-candidate.Duration
		if drift<0 { drift=-drift }
		switch {case drift<=3:score+=40;case drift<=10:score+=20;case drift<=45:score+=8;default:return 0}
	} else { score+=15 }
	return score
}

func multisourceText(value string) string {
	var b strings.Builder
	for _,r:=range strings.ToLower(value) {
		if r>='a'&&r<='z'||r>='0'&&r<='9'||r>=0x00c0&&r<=0x024f { b.WriteRune(r) } else { b.WriteByte(' ') }
	}
	return b.String()
}

func artistNamesOverlap(a,b string) bool {
	parts:=func(value string) map[string]bool {
		out:=map[string]bool{}
		for _,part:=range strings.FieldsFunc(strings.ToLower(value),func(r rune)bool{return r==','||r==';'||r=='&'||r=='/'}) {
			n:=strings.TrimSpace(multisourceText(part));if len(n)>2 {out[n]=true}
		}
		return out
	}
	left,right:=parts(a),parts(b)
	for name:=range left { if right[name] { return true } }
	return false
}

func dashManifestURL(r *http.Request,id string)string{
	path:="/dash/"+id+".mpd"
	if configured:=strings.TrimRight(strings.TrimSpace(os.Getenv("PUBLIC_BASE_URL")),"/");configured!=""{
		base,err:=url.Parse(configured)
		if err==nil&&(base.Scheme=="https"||base.Scheme=="http")&&base.Host!=""&&base.User==nil{
			return configured+path
		}
	}
	host:=strings.TrimSpace(r.Host)
	parsed,err:=url.Parse("https://"+host)
	if err!=nil||parsed.Host==""||parsed.User!=nil||parsed.Path!=""||parsed.Host!=host{return path}
	scheme:="http"
	if r.TLS!=nil||strings.EqualFold(strings.TrimSpace(r.Header.Get("X-Forwarded-Proto")),"https"){scheme="https"}
	return (&url.URL{Scheme:scheme,Host:host,Path:path}).String()
}

func authorizedTidalAdmin(r *http.Request)bool{
	expected:=strings.TrimSpace(os.Getenv("TIDAL_DEVICE_AUTH_TOKEN"))
	provided:=r.Header.Get("X-Admin-Token")
	if expected==""||len(expected)!=len(provided){return false}
	return subtle.ConstantTimeCompare([]byte(expected),[]byte(provided))==1
}
