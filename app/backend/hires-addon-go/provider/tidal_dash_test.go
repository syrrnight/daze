package provider

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/syrrnight/daze/hires-addon/config"
)

func TestTidalResolveReturnsSegmentedDASHManifest(t *testing.T) {
	mpd := `<?xml version="1.0"?><MPD><Period><AdaptationSet><Representation codecs="flac" audioSamplingRate="96000"><BaseURL>https://media.example/audio/</BaseURL><SegmentTemplate media="segment-$Number$.m4s" initialization="init.mp4"/></Representation></AdaptationSet></Period></MPD>`
	server:=httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
		_ = json.NewEncoder(w).Encode(map[string]any{"manifest":base64.StdEncoding.EncodeToString([]byte(mpd)),"manifestMimeType":"application/dash+xml","audioQuality":"HI_RES_LOSSLESS","bitDepth":24})
	}))
	defer server.Close()
	settings:=config.Defaults();settings.TidalAPIBaseURL=server.URL;settings.TidalAccessToken="token"
	got,err:=NewTidal(settings,server.Client()).Resolve(context.Background(),"tidal:456","max","")
	if err!=nil{t.Fatal(err)}
	if got.Manifest!="dash"||got.ManifestData!=mpd||got.URL!=""{t.Fatalf("expected cached DASH payload, got %#v",got)}
	if got.Codec!="flac"||got.SampleRate==nil||*got.SampleRate!=96000{t.Fatalf("unexpected DASH audio metadata: %#v",got)}
	if !strings.Contains(got.ManifestData,"SegmentTemplate"){t.Fatal("DASH segment template was lost")}
}
