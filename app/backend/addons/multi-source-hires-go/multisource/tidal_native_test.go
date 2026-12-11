package multisource

import (
	"context"
	"encoding/base64"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestNativeTidalPlaybackAndQualityFallback(t *testing.T){
	manifest:=base64.StdEncoding.EncodeToString([]byte(`{"urls":["https://cdn.example/audio.flac"],"encryptionType":"NONE","codecs":"flac"}`))
	var requests []string
	server:=httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
		if r.Header.Get("Authorization")!="Bearer access"{t.Errorf("missing bearer token")}
		requests=append(requests,r.URL.Path+":"+r.URL.Query().Get("audioquality"))
		if r.URL.Query().Get("audioquality")=="HI_RES_LOSSLESS"{http.NotFound(w,r);return}
		_,_=fmt.Fprintf(w,`{"manifest":%q,"manifestMimeType":"application/vnd.tidal.bts","audioQuality":"LOSSLESS","bitDepth":16,"sampleRate":44100}`,manifest)
	}))
	defer server.Close()
	resolver:=&NativeTidalResolver{APIBase:server.URL,AuthBase:server.URL,Client:server.Client(),AccessToken:"access",CountryCode:"US"}
	stream,err:=resolver.Resolve(context.Background(),"td:123","max")
	if err!=nil{t.Fatal(err)}
	if stream==nil||stream.URL!="https://cdn.example/audio.flac"||stream.Provider!="Tidal"||stream.BitDepth!=16{t.Fatalf("unexpected stream %#v",stream)}
	if len(requests)!=2||requests[0]!="/tracks/123/playbackinfopostpaywall:HI_RES_LOSSLESS"||requests[1]!="/tracks/123/playbackinfopostpaywall:LOSSLESS"{t.Fatalf("unexpected requests %#v",requests)}
}

func TestNativeTidalRejectsEncryptedManifest(t *testing.T){
	manifest:=base64.StdEncoding.EncodeToString([]byte(`{"urls":["https://cdn.example/audio.flac"],"encryptionType":"AES","codecs":"flac"}`))
	body:=map[string]any{"manifest":manifest,"manifestMimeType":"application/vnd.tidal.bts"}
	if stream,err:=parseNativeTidalManifest(body,"LOSSLESS");err==nil&&stream!=nil{t.Fatalf("accepted encrypted stream %#v",stream)}
}

func TestNativeTidalRejectsNonHTTPSMediaURL(t *testing.T){
	manifest:=base64.StdEncoding.EncodeToString([]byte(`{"urls":["http://cdn.example/audio.flac"],"encryptionType":"NONE","codecs":"flac"}`))
	body:=map[string]any{"manifest":manifest,"manifestMimeType":"application/vnd.tidal.bts"}
	if stream,err:=parseNativeTidalManifest(body,"LOSSLESS");err==nil&&stream!=nil{t.Fatalf("accepted insecure stream %#v",stream)}
}

func TestNativeTidalPreservesSegmentedDASHManifest(t *testing.T){
	mpd:=`<?xml version="1.0"?><MPD xmlns="urn:mpeg:dash:schema:mpd:2011"><Period><AdaptationSet mimeType="audio/mp4"><BaseURL>https://cdn.example/audio/</BaseURL><Representation id="1" codecs="flac" audioSamplingRate="96000"><SegmentTemplate initialization="init.mp4" media="seg-$Number$.m4s" duration="96000" timescale="96000"/></Representation></AdaptationSet></Period></MPD>`
	encoded:=base64.StdEncoding.EncodeToString([]byte(mpd))
	stream,err:=parseNativeTidalManifest(map[string]any{"manifest":encoded,"manifestMimeType":"application/dash+xml","audioQuality":"HI_RES_LOSSLESS","bitDepth":24}, "HI_RES_LOSSLESS")
	if err!=nil{t.Fatal(err)}
	if stream.Manifest!="dash"||stream.ManifestData!=mpd||stream.URL!=""{t.Fatalf("expected retained DASH manifest, got %#v",stream)}
	if stream.Codec!="flac"||stream.SampleRate!=96000||stream.BitDepth!=24{t.Fatalf("wrong DASH metadata: %#v",stream)}
}

func TestNativeTidalUsesDirectSingleFileDASHURL(t *testing.T){
	mpd:=`<MPD><Period><AdaptationSet><Representation codecs="flac" audioSamplingRate="96000"><BaseURL>https://cdn.example/full.flac</BaseURL></Representation></AdaptationSet></Period></MPD>`
	encoded:=base64.StdEncoding.EncodeToString([]byte(mpd))
	stream,err:=parseNativeTidalManifest(map[string]any{"manifest":encoded,"manifestMimeType":"application/dash+xml","audioQuality":"HI_RES_LOSSLESS"}, "HI_RES_LOSSLESS")
	if err!=nil{t.Fatal(err)}
	if stream.Manifest!="none"||stream.URL!="https://cdn.example/full.flac"{t.Fatalf("expected direct URL, got %#v",stream)}
}

func TestNativeTidalDoesNotTreatMultipleBaseURLsAsDirectFile(t *testing.T){
	mpd:=`<MPD><Period><AdaptationSet><BaseURL>https://cdn.example/audio/</BaseURL><Representation codecs="flac"><BaseURL>https://cdn.example/audio/track.flac</BaseURL></Representation></AdaptationSet></Period></MPD>`
	encoded:=base64.StdEncoding.EncodeToString([]byte(mpd))
	stream,err:=parseNativeTidalManifest(map[string]any{"manifest":encoded,"manifestMimeType":"application/dash+xml"}, "LOSSLESS")
	if err!=nil{t.Fatal(err)}
	if stream.Manifest!="dash"||stream.ManifestData!=mpd{t.Fatalf("expected DASH manifest for multiple BaseURLs, got %#v",stream)}
}

func TestNativeTidalAtmosFirstWhenRequested(t *testing.T){
	manifest:=base64.StdEncoding.EncodeToString([]byte(`{"urls":["https://cdn.example/atmos.eac3"],"encryptionType":"NONE","codecs":"eac3"}`))
	var gotMode,gotQuality string
	server:=httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
		gotMode=r.URL.Query().Get("audioMode");gotQuality=r.URL.Query().Get("audioquality")
		_,_=fmt.Fprintf(w,`{"manifest":%q,"manifestMimeType":"application/vnd.tidal.bts","audioQuality":"LOSSLESS","bitDepth":16,"sampleRate":48000}`,manifest)
	}))
	defer server.Close()
	resolver:=&NativeTidalResolver{APIBase:server.URL,Client:server.Client(),AccessToken:"access",CountryCode:"US"}
	stream,err:=resolver.ResolveWithMode(context.Background(),"td:123","max","auto")
	if err!=nil{t.Fatal(err)}
	if stream==nil||stream.Codec!="eac3"||stream.Quality==""{t.Fatalf("expected Atmos stream, got %#v",stream)}
	if gotMode!="DOLBY_ATMOS"||gotQuality!="LOSSLESS"{t.Fatalf("unexpected Atmos request: mode=%q quality=%q",gotMode,gotQuality)}
}

func TestNativeTidalTokenPersistenceIsPrivate(t *testing.T){
	path:=filepath.Join(t.TempDir(),"tidal.json")
	source:=&NativeTidalResolver{TokenFile:path,AccessToken:"access-secret",RefreshToken:"refresh-secret",ExpiresAt:time.Now().Add(time.Hour),UserID:"42",CountryCode:"GB"}
	if err:=source.saveTokenFile();err!=nil{t.Fatal(err)}
	info,err:=os.Stat(path);if err!=nil{t.Fatal(err)}
	if info.Mode().Perm()&0077!=0{t.Fatalf("token file permissions are too open: %o",info.Mode().Perm())}
	loaded:=&NativeTidalResolver{TokenFile:path};loaded.loadTokenFile()
	if loaded.AccessToken!="access-secret"||loaded.RefreshToken!="refresh-secret"||loaded.UserID!="42"||loaded.CountryCode!="GB"{t.Fatalf("token state was not restored: %#v",loaded)}
}
