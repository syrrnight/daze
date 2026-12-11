package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/syrrnight/daze/migration/multi-source-hires/multisource"
)

func testHandler() http.Handler {
	return (&apiHandler{
		client:http.DefaultClient,
		search:func(_ context.Context,_ *http.Client,q,_ string)([]multisource.Track,error) {
			return []multisource.Track{{ID:"mc:123",Title:q,Artist:"Artist",Format:"flac",AudioQuality:"LOSSLESS",Source:"Monochrome"}},nil
		},
	}).routes()
}

func TestManifestAndHealth(t *testing.T) {
	for _,path := range []string{"/manifest.json","/health"} {
		r:=httptest.NewRequest(http.MethodGet,path,nil)
		w:=httptest.NewRecorder()
		testHandler().ServeHTTP(w,r)
		if w.Code!=http.StatusOK { t.Fatalf("%s: status %d",path,w.Code) }
		var body map[string]any
		if err:=json.Unmarshal(w.Body.Bytes(),&body); err!=nil { t.Fatal(err) }
	}
}

func TestSearchContract(t *testing.T) {
	r:=httptest.NewRequest(http.MethodGet,"/search?q=miles+davis",nil)
	w:=httptest.NewRecorder()
	testHandler().ServeHTTP(w,r)
	if w.Code!=http.StatusOK { t.Fatalf("status %d",w.Code) }
	var body struct { Tracks []multisource.Track `json:"tracks"` }
	if err:=json.Unmarshal(w.Body.Bytes(),&body); err!=nil { t.Fatal(err) }
	if len(body.Tracks)!=1 || body.Tracks[0].ID!="mc:123" { t.Fatalf("unexpected tracks: %#v",body.Tracks) }
}

func TestMethodAndNotFound(t *testing.T) {
	w:=httptest.NewRecorder()
	testHandler().ServeHTTP(w,httptest.NewRequest(http.MethodPost,"/search",nil))
	if w.Code!=http.StatusMethodNotAllowed { t.Fatalf("got %d",w.Code) }
	w=httptest.NewRecorder()
	testHandler().ServeHTTP(w,httptest.NewRequest(http.MethodGet,"/missing",nil))
	if w.Code!=http.StatusNotFound { t.Fatalf("got %d",w.Code) }
}

func TestMonochromeSearchMapping(t *testing.T) {
	server:=httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request) {
		if r.URL.Path!="/search" || r.URL.Query().Get("q")!="test query" { t.Errorf("unexpected request: %s",r.URL.String()) }
		w.Header().Set("Content-Type","application/json")
		_,_=w.Write([]byte(`{"tracks":[{"trackId":123,"title":"Song","artistNames":["A","B"],"duration":210000,"artwork":"https://img.example/a.jpg"},{"trackId":124,"title":"Unavailable","playable":false}]}`))
	}))
	defer server.Close()
	tracks,err:=multisource.SearchMonochrome(context.Background(),server.Client(),"test query",server.URL)
	if err!=nil { t.Fatal(err) }
	if len(tracks)!=1 || tracks[0].ID!="mc:123" || tracks[0].Duration!=210 { t.Fatalf("unexpected mapping: %#v",tracks) }
}

func TestCrossMatchScore(t *testing.T) {
	source:=multisource.Track{Title:"Beyoncé - Halo (feat. Jay-Z)",Artist:"Beyoncé",Duration:261}
	candidate:=multisource.Track{Title:"Beyoncé - Halo (feat. Jay-Z)",Artist:"Beyoncé",Duration:263}
	if score:=crossMatchScore(source,candidate);score!=100 { t.Fatalf("score = %d, want 100",score) }
	candidate.Artist="Different Artist"
	if score:=crossMatchScore(source,candidate);score!=0 { t.Fatalf("artist mismatch score = %d",score) }
	candidate.Artist="Beyoncé"
	candidate.Duration=400
	if score:=crossMatchScore(source,candidate);score!=0 { t.Fatalf("duration mismatch score = %d",score) }
}


func TestDashManifestEndpoint(t *testing.T){
	const id="0123456789abcdef01234567"
	mpd:=`<MPD><Period><BaseURL>https://cdn.example/</BaseURL><SegmentTemplate media="seg-$Number$.m4s"/></Period></MPD>`
	handler:=(&apiHandler{dash:multisource.NewCache[string](time.Hour,4)}).routes()
	// routes creates its own cache only when one was not supplied.
	w:=httptest.NewRecorder()
	handler.ServeHTTP(w,httptest.NewRequest(http.MethodGet,"/dash/"+id+".mpd",nil))
	if w.Code!=http.StatusNotFound{t.Fatalf("missing manifest status = %d",w.Code)}
	// Seed the same cache instance through a handler with explicit ownership.
	cache:=multisource.NewCache[string](time.Hour,4);cache.Set(id,mpd)
	handler=(&apiHandler{dash:cache}).routes()
	w=httptest.NewRecorder()
	handler.ServeHTTP(w,httptest.NewRequest(http.MethodGet,"/dash/"+id+".mpd",nil))
	if w.Code!=http.StatusOK||w.Body.String()!=mpd{t.Fatalf("DASH response status=%d body=%q",w.Code,w.Body.String())}
	if got:=w.Header().Get("Content-Type");!strings.Contains(got,"application/dash+xml"){t.Fatalf("content type = %q",got)}
}

func TestStreamReturnsLocalURLForSegmentedTidalDASH(t *testing.T){
	mpd:=`<MPD xmlns="urn:mpeg:dash:schema:mpd:2011"><Period><AdaptationSet><BaseURL>https://cdn.example/audio/</BaseURL><Representation codecs="flac" audioSamplingRate="96000"><SegmentTemplate initialization="init.mp4" media="seg-$Number$.m4s"/></Representation></AdaptationSet></Period></MPD>`
	encoded:=base64.StdEncoding.EncodeToString([]byte(mpd))
	upstream:=httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
		if !strings.Contains(r.URL.Path,"playbackinfo"){http.NotFound(w,r);return}
		_,_=fmt.Fprintf(w,`{"manifest":%q,"manifestMimeType":"application/dash+xml","audioQuality":"HI_RES_LOSSLESS","bitDepth":24}`,encoded)
	}))
	defer upstream.Close()
	client:=upstream.Client()
	h:=(&apiHandler{
		client:client,
		tidal:&multisource.TidalResolver{Native:&multisource.NativeTidalResolver{APIBase:upstream.URL,AuthBase:upstream.URL,Client:client,AccessToken:"access",CountryCode:"US"}},
		dash:multisource.NewCache[string](time.Hour,4),
		search:func(context.Context,*http.Client,string,string)([]multisource.Track,error){return nil,nil},
	}).routes()
	req:=httptest.NewRequest(http.MethodGet,"https://addon.example/stream/td:123?quality=max",nil)
	req.Header.Set("X-Forwarded-Proto","https")
	w:=httptest.NewRecorder();h.ServeHTTP(w,req)
	if w.Code!=http.StatusOK{t.Fatalf("stream status=%d body=%s",w.Code,w.Body.String())}
	var stream struct{URL string `json:"url"`;Manifest string `json:"manifest"`;ManifestData string `json:"manifestData"`;SampleRate uint32 `json:"sampleRate"`}
	if err:=json.Unmarshal(w.Body.Bytes(),&stream);err!=nil{t.Fatal(err)}
	if stream.Manifest!="dash"||stream.ManifestData!=""||stream.SampleRate!=96000||!strings.HasPrefix(stream.URL,"https://addon.example/dash/"){t.Fatalf("unexpected DASH stream response: %#v",stream)}
	manifestReq:=httptest.NewRequest(http.MethodGet,strings.TrimPrefix(stream.URL,"https://addon.example"),nil)
	manifestW:=httptest.NewRecorder();h.ServeHTTP(manifestW,manifestReq)
	if manifestW.Code!=http.StatusOK||manifestW.Body.String()!=mpd{t.Fatalf("manifest status=%d body=%q",manifestW.Code,manifestW.Body.String())}
}

func TestTidalDeviceLoginRequiresAdminToken(t *testing.T){
	t.Setenv("TIDAL_DEVICE_AUTH_TOKEN","")
	h:=(&apiHandler{}).routes()
	w:=httptest.NewRecorder()
	h.ServeHTTP(w,httptest.NewRequest(http.MethodPost,"/auth/tidal/device",nil))
	if w.Code!=http.StatusUnauthorized{t.Fatalf("unauthorized device login status=%d",w.Code)}
}

func TestTidalDeviceLoginFlow(t *testing.T){
	t.Setenv("TIDAL_DEVICE_AUTH_TOKEN","admin-secret")
	polls:=0
	upstream:=httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
		switch r.URL.Path{
		case "/device_authorization":
			_,_=w.Write([]byte(`{"deviceCode":"device-code","userCode":"ABCD-EFGH","verificationUri":"link.tidal.com","verificationUriComplete":"https://link.tidal.com/ABCD","expiresIn":300,"interval":2}`))
		case "/token":
			if r.FormValue("grant_type")=="urn:ietf:params:oauth:grant-type:device_code"{
				polls++
				if polls==1{w.WriteHeader(http.StatusBadRequest);_,_=w.Write([]byte(`{"error":"authorization_pending"}`));return}
				_,_=w.Write([]byte(`{"access_token":"new-access","refresh_token":"new-refresh","expires_in":3600,"user":{"userId":"42","countryCode":"GB"}}`));return
			}
			http.Error(w,"unexpected grant",http.StatusBadRequest)
		default:http.NotFound(w,r)
		}
	}))
	defer upstream.Close()
	client:=upstream.Client()
	native:=&multisource.NativeTidalResolver{AuthBase:upstream.URL,APIBase:upstream.URL,Client:client,ClientID:"client",ClientSecret:"secret",DeviceAuthSecret:"admin-secret"}
	h:=(&apiHandler{client:client,tidal:&multisource.TidalResolver{Native:native}}).routes()
	request:=func(path string)*httptest.ResponseRecorder{
		req:=httptest.NewRequest(http.MethodPost,path,nil);req.Header.Set("X-Admin-Token","admin-secret")
		w:=httptest.NewRecorder();h.ServeHTTP(w,req);return w
	}
	start:=request("/auth/tidal/device")
	if start.Code!=http.StatusOK||!strings.Contains(start.Body.String(),"ABCD-EFGH"){t.Fatalf("device start status=%d body=%s",start.Code,start.Body.String())}
	time.Sleep(2100*time.Millisecond)
	pending:=request("/auth/tidal/poll")
	if pending.Code!=http.StatusOK||!strings.Contains(pending.Body.String(),"pending"){t.Fatalf("pending poll status=%d body=%s",pending.Code,pending.Body.String())}
	time.Sleep(2100*time.Millisecond)
	complete:=request("/auth/tidal/poll")
	if complete.Code!=http.StatusOK||!strings.Contains(complete.Body.String(),"authorized"){t.Fatalf("completed poll status=%d body=%s",complete.Code,complete.Body.String())}
	if native.AccessToken!="new-access"||native.RefreshToken!="new-refresh"||native.UserID!="42"||native.CountryCode!="GB"{t.Fatalf("tokens/session not stored in resolver: %#v",native)}
}
