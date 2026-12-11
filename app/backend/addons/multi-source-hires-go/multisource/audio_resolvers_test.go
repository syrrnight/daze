package multisource

import (
	"context"
	"crypto/tls"
	"fmt"
	"net"
	"strings"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestMonochromeResolverBuildsTrackURL(t *testing.T) {
	r:=&MonochromeResolver{IndexURL:"https://tracks.example"}
	stream,err:=r.Resolve("mc:123456789012345")
	if err!=nil{t.Fatal(err)}
	if stream.URL!="https://tracks.example/track/123456789012345"||stream.Provider!="Monochrome"||stream.Codec!="flac"{t.Fatalf("unexpected stream: %#v",stream)}
	if _,err:=r.Resolve("mc:123");err==nil{t.Fatal("expected short ID to be rejected")}
}

func TestArcodResolverQualityFallbackAndFLACProbe(t *testing.T) {
	var qualities []string
	fixture:=flacFixture(96000,2,24,96000*180)
	server:=httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
		switch r.URL.Path {
		case "/api/player/stream/42":
			qualities=append(qualities,r.URL.Query().Get("quality"))
			if r.URL.Query().Get("quality")!="27"{http.Error(w,"not found",http.StatusNotFound);return}
			w.Header().Set("Content-Type","application/json")
			_,_=fmt.Fprintf(w,`{"url":%q}`,serverURL(r,"/media.flac"))
		case "/media.flac":
			w.Header().Set("Content-Type","audio/flac")
			w.Header().Set("Content-Range","bytes 0-63/10000000")
			w.WriteHeader(http.StatusPartialContent)
			_,_=w.Write(fixture)
		default:http.NotFound(w,r)
		}
	}))
	defer server.Close()
	testURL:=strings.Replace(server.URL,"127.0.0.1","audio.example",1)
	transport:=&http.Transport{TLSClientConfig:&tls.Config{InsecureSkipVerify:true},DialContext:func(ctx context.Context,network,addr string)(net.Conn,error){return (&net.Dialer{}).DialContext(ctx,network,server.Listener.Addr().String())}}
	client:=&http.Client{Transport:transport}
	r:=&ArcodResolver{BaseURL:testURL,Client:client}
	stream,err:=r.Resolve(context.Background(),"ar:42","lossless")
	if err!=nil{t.Fatal(err)}
	if stream==nil||stream.Provider!="Arcod"||stream.SampleRate!=96000||stream.BitDepth!=24{t.Fatalf("unexpected stream: %#v",stream)}
	if len(qualities)!=1||qualities[0]!="27"{t.Fatalf("quality chain = %#v",qualities)}
}

func serverURL(r *http.Request,path string) string {
	return "https://"+r.Host+path
}

func TestArcodResolverRejectsNonHTTPSBase(t *testing.T) {
	r:=&ArcodResolver{BaseURL:"http://127.0.0.1:8080",Client:http.DefaultClient}
	if _,err:=r.Resolve(context.Background(),"ar:42","lossless");err==nil{t.Fatal("expected insecure base to be rejected")}
}
