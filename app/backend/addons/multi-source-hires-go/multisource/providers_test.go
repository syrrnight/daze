package multisource

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestSearchArcodMapsTracks(t *testing.T) {
	server:=httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request) {
		if r.URL.Path!="/api/search" || r.URL.Query().Get("q")!="test" { t.Errorf("unexpected request: %s",r.URL.String()) }
		w.Header().Set("Content-Type","application/json")
		_,_=w.Write([]byte(`{"data":{"tracks":{"items":[{"id":42,"title":"Song","streamable":true,"hires":true,"maximum_bit_depth":24,"duration":201,"performer":{"name":"Artist"},"album":{"title":"Album","image":{"large":"https://img.example/a.jpg"}}},{"id":43,"title":"Unavailable","streamable":false}]}}}`))
	}))
	defer server.Close()
	tracks,err:=SearchArcod(context.Background(),server.Client(),"test",server.URL)
	if err!=nil{t.Fatal(err)}
	if len(tracks)!=1||tracks[0].ID!="ar:42"||tracks[0].AudioQuality!="HI_RES_LOSSLESS"{t.Fatalf("unexpected tracks: %#v",tracks)}
}

func TestSearchNeteaseMetingFallback(t *testing.T) {
	server:=httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request) {
		if r.URL.Query().Get("server")!="netease"||r.URL.Query().Get("type")!="search"{t.Errorf("unexpected request: %s",r.URL.String())}
		w.Header().Set("Content-Type","application/json")
		_,_=w.Write([]byte(`[{"name":"Song","url":"https://music.example/song?id=77","artist":["A","B"],"album":"Album","pic":"https://img.example/a.jpg"}]`))
	}))
	defer server.Close()
	tracks,err:=SearchNetease(context.Background(),server.Client(),"test","",server.URL)
	if err!=nil{t.Fatal(err)}
	if len(tracks)!=1||tracks[0].ID!="ne:77"||tracks[0].Artist!="A, B"{t.Fatalf("unexpected tracks: %#v",tracks)}
}
