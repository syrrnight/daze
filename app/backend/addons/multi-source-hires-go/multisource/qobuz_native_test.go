package multisource

import (
	"context"
	"crypto/md5"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
)

func TestNativeQobuzSignsRequestsAndFallsBackQuality(t *testing.T) {
	var requested []string
	server:=httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
		switch r.URL.Path {
		case "/user/login":
			if r.URL.Query().Get("user_id")!="123"{t.Errorf("missing user ID")}
			if r.Header.Get("X-App-Id")!="app"{t.Errorf("missing app ID header")}
			_,_=w.Write([]byte(`{"user_auth_token":"fresh-token"}`))
		case "/track/getFileUrl":
			formatID:=r.URL.Query().Get("format_id");requested=append(requested,formatID)
			ts:=r.URL.Query().Get("request_ts")
			raw:="trackgetFileUrlformat_id"+formatID+"intentstreamtrack_id42"+ts+"secret"
			sum:=md5.Sum([]byte(raw))
			if got,want:=r.URL.Query().Get("request_sig"),hex.EncodeToString(sum[:]);got!=want{t.Errorf("signature = %s, want %s",got,want)}
			if r.Header.Get("X-User-Auth-Token")!="fresh-token"{t.Errorf("auth token header not refreshed")}
			if formatID=="27"{http.Error(w,"not available",http.StatusBadRequest);return}
			_,_=fmt.Fprintf(w,`{"url":"https://cdn.example/track.flac","format_id":7,"bit_depth":24,"sampling_rate":96}`)
		default:http.NotFound(w,r)
		}
	}))
	defer server.Close()
	resolver:=&NativeQobuzResolver{BaseURL:server.URL,AppID:"app",AppSecret:"secret",UserID:"123",Token:"old-token",Client:server.Client()}
	stream,err:=resolver.Resolve(context.Background(),"qb:42","max")
	if err!=nil{t.Fatal(err)}
	if stream==nil||stream.Provider!="Qobuz"||stream.Codec!="flac"||stream.SampleRate!=96000||stream.BitDepth!=24{t.Fatalf("unexpected stream: %#v",stream)}
	if len(requested)!=2||requested[0]!="27"||requested[1]!="7"{t.Fatalf("quality fallback order = %#v",requested)}
}

func TestNativeQobuzRejectsPreviewAndUnsafeURL(t *testing.T) {
	for _,payload:=range []string{
		`{"url":"https://cdn.example/sample.flac","sample":true,"format_id":6}`,
		`{"url":"http://cdn.example/track.flac","format_id":6}`,
	} {
		t.Run(strconv.Itoa(len(payload)),func(t *testing.T){
			server:=httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
				if r.URL.Path=="/user/login"{_,_=w.Write([]byte(`{"user_auth_token":"token"}`));return}
				_,_=w.Write([]byte(payload))
			}))
			defer server.Close()
			resolver:=&NativeQobuzResolver{BaseURL:server.URL,AppID:"app",AppSecret:"secret",UserID:"1",Token:"token",Client:server.Client()}
			if stream,err:=resolver.Resolve(context.Background(),"qb:1","lossless");err==nil&&stream!=nil{t.Fatalf("accepted invalid stream: %#v",stream)}
		})
	}
}

func TestNativeQobuzRequiresCompleteCredentials(t *testing.T) {
	t.Setenv("QOBUZ_APP_SECRET",""); t.Setenv("QOBUZ_USER_AUTH_TOKEN",""); t.Setenv("QOBUZ_USER_ID","")
	if got:=NewNativeQobuzResolverFromEnv(nil);got!=nil{
		t.Fatal("native resolver should not activate without configured account credentials")
	}
}
