package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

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
