package multisource

import (
	"context"
	"encoding/base64"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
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
