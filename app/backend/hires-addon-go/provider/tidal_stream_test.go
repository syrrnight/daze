package provider

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/syrrnight/daze/hires-addon/config"
)

func TestTidalResolveBTSFlac(t *testing.T) {
	manifest, _ := json.Marshal(map[string]any{"encryptionType":"NONE","urls":[]string{"https://media.example/track.flac"},"codecs":"flac"})
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
		if r.URL.Path != "/tracks/123/playbackinfopostpaywall" { http.NotFound(w,r);return }
		_ = json.NewEncoder(w).Encode(map[string]any{"manifest":base64.StdEncoding.EncodeToString(manifest),"manifestMimeType":"application/vnd.tidal.bts","audioQuality":"HI_RES_LOSSLESS","bitDepth":24,"sampleRate":96000})
	}))
	defer server.Close()
	settings:=config.Defaults();settings.TidalAPIBaseURL=server.URL;settings.TidalAccessToken="token"
	got,err:=NewTidal(settings,server.Client()).Resolve(context.Background(),"tidal:123","max","")
	if err!=nil{t.Fatal(err)}
	if got.URL!="https://media.example/track.flac"||got.Codec!="flac"||got.BitDepth==nil||*got.BitDepth!=24||got.SampleRate==nil||*got.SampleRate!=96000{t.Fatalf("unexpected stream: %#v",got)}
}

func TestTidalResolveRejectsEncryptedManifest(t *testing.T) {
	manifest,_:=json.Marshal(map[string]any{"encryptionType":"AES","urls":[]string{"https://media.example/track.flac"},"codecs":"flac"})
	server:=httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
		_ = json.NewEncoder(w).Encode(map[string]any{"manifest":base64.StdEncoding.EncodeToString(manifest),"manifestMimeType":"application/vnd.tidal.bts"})
	}))
	defer server.Close()
	settings:=config.Defaults();settings.TidalAPIBaseURL=server.URL;settings.TidalAccessToken="token"
	if _,err:=NewTidal(settings,server.Client()).Resolve(context.Background(),"123","max","");err==nil{t.Fatal("expected encrypted manifest rejection")}
}

func TestTidalResolveRejectsInsecureStreamURL(t *testing.T) {
	manifest,_:=json.Marshal(map[string]any{"encryptionType":"NONE","urls":[]string{"http://media.example/track.flac"},"codecs":"flac"})
	server:=httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
		_ = json.NewEncoder(w).Encode(map[string]any{"manifest":base64.StdEncoding.EncodeToString(manifest),"manifestMimeType":"application/vnd.tidal.bts"})
	}))
	defer server.Close()
	settings:=config.Defaults();settings.TidalAPIBaseURL=server.URL;settings.TidalAccessToken="token"
	if _,err:=NewTidal(settings,server.Client()).Resolve(context.Background(),"123","max","");err==nil{t.Fatal("expected insecure URL rejection")}
}
