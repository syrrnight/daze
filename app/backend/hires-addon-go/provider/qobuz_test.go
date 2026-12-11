package provider

import (
	"context"
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/syrrnight/daze/hires-addon/config"
)

func TestResolveSignsRequestAndReturnsStream(t *testing.T) {
	var gotSignature, gotFormat, gotTrackID, gotTimestamp string
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/user/login":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"user_auth_token": "fresh-token",
				"user": map[string]any{"id": "42"},
			})
		case "/track/getFileUrl":
			if r.Header.Get("X-User-Auth-Token") != "fresh-token" {
				t.Errorf("missing auth token header")
			}
			gotSignature = r.URL.Query().Get("request_sig")
			gotFormat = r.URL.Query().Get("format_id")
			gotTrackID = r.URL.Query().Get("track_id")
			gotTimestamp = r.URL.Query().Get("request_ts")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"url": "https://media.example.test/full.flac",
				"format_id": 27,
				"mime_type": "audio/flac",
				"bit_depth": 24,
				"sampling_rate": 96,
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	settings := config.Defaults()
	settings.QobuzBaseURL = server.URL
	settings.QobuzAppSecret = "test-app-secret"
	settings.QobuzUserAuthToken = "old-token"
	settings.QobuzUserID = "42"
	client := server.Client()
	q := NewQobuz(settings, client)

	stream, err := q.Resolve(context.Background(), "qobuz:123456", "max")
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}
	if stream.URL != "https://media.example.test/full.flac" || stream.Format != "flac" || stream.Codec != "flac" {
		t.Fatalf("unexpected stream: %#v", stream)
	}
	if gotTrackID != "123456" || gotFormat != "27" {
		t.Fatalf("request track/format = %q/%q", gotTrackID, gotFormat)
	}
	if gotTimestamp == "" { t.Fatal("missing request timestamp") }
	expected := "trackgetFileUrlformat_id27intentstreamtrack_id123456" + gotTimestamp + settings.QobuzAppSecret
	sum := md5.Sum([]byte(expected))
	if gotSignature != hex.EncodeToString(sum[:]) {
		t.Fatalf("signature = %q, want %q", gotSignature, hex.EncodeToString(sum[:]))
	}
}

func TestResolveRejectsInvalidTrackIDsBeforeNetwork(t *testing.T) {
	settings := config.Defaults()
	settings.QobuzAppSecret = "test-app-secret"
	q := NewQobuz(settings, nil)
	for _, id := range []string{"", "../123", "123/456", "not-a-track"} {
		if _, err := q.Resolve(context.Background(), id, "max"); err == nil {
			t.Errorf("Resolve(%q) unexpectedly succeeded", id)
		}
	}
}

func TestResolveRejectsPreviewAndInsecureURLs(t *testing.T) {
	for _, tc := range []struct {
		name string
		body map[string]any
	}{
		{name: "preview", body: map[string]any{"url": "https://media.example.test/file?range=20-30", "sample": true, "format_id": 27}},
		{name: "insecure", body: map[string]any{"url": "http://media.example.test/file", "format_id": 27}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/user/login" {
					_ = json.NewEncoder(w).Encode(map[string]any{"user_auth_token": "token", "user": map[string]any{"id": "42"}})
					return
				}
				_ = json.NewEncoder(w).Encode(tc.body)
			}))
			defer server.Close()
			settings := config.Defaults()
			settings.QobuzBaseURL = server.URL
			settings.QobuzAppSecret = "test-app-secret"
			settings.QobuzUserAuthToken = "token"
			settings.QobuzUserID = "42"
			client := server.Client()
			q := NewQobuz(settings, client)
			if _, err := q.Resolve(context.Background(), "123456", "max"); err == nil {
				t.Fatal("Resolve() unexpectedly accepted an unsafe stream")
			}
		})
	}
}



func TestQobuzHealthAndPasswordRecovery(t *testing.T) {
	var passwordLogin bool
	server:=httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
		if r.URL.Path!="/user/login" { http.NotFound(w,r); return }
		if r.URL.Query().Get("user_auth_token")=="stale-token" {
			w.WriteHeader(http.StatusUnauthorized)
			_ = json.NewEncoder(w).Encode(map[string]any{"status":"error","message":"invalid token"})
			return
		}
		if r.URL.Query().Get("email")=="listener@example.test" && r.URL.Query().Get("password")==passwordDigest("secret") {
			passwordLogin=true
			_ = json.NewEncoder(w).Encode(map[string]any{"user_auth_token":"recovered-token","user":map[string]any{"id":"user-7"}})
			return
		}
		w.WriteHeader(http.StatusUnauthorized)
		_ = json.NewEncoder(w).Encode(map[string]any{"status":"error","message":"unauthorized"})
	}))
	defer server.Close()
	settings:=config.Defaults()
	settings.QobuzBaseURL=server.URL
	settings.QobuzAppSecret="app-secret"
	settings.QobuzUserAuthToken="stale-token"
	settings.QobuzUserID="user-7"
	settings.QobuzEmail="listener@example.test"
	settings.QobuzPassword="secret"
	settings.DataDir=t.TempDir()
	q:=NewQobuz(settings,server.Client())
	status:=q.CheckHealth(context.Background())
	if !status.Configured||!status.Healthy||status.UserID!="user-7"||status.CheckedAt==nil||status.LatencyMS<=0 {
		t.Fatalf("unexpected Qobuz health status: %#v",status)
	}
	if !passwordLogin { t.Fatal("Qobuz did not recover through password login") }
	if q.settings.QobuzUserAuthToken!="recovered-token" { t.Fatal("recovered Qobuz token was not retained in memory") }
	if !q.Status().Healthy { t.Fatal("health snapshot was not retained") }
	info,err:=os.Stat(settings.TokenPath())
	if err!=nil { t.Fatalf("recovered credentials were not persisted: %v",err) }
	if info.Mode().Perm()!=0600 { t.Fatalf("token file permissions = %o, want 600",info.Mode().Perm()) }
	reloaded:=settings
	reloaded.QobuzUserAuthToken=""
	reloaded.QobuzUserID=""
	restored:=NewQobuz(reloaded,server.Client())
	if restored.settings.QobuzUserAuthToken!="recovered-token"||restored.settings.QobuzUserID!="user-7" {
		t.Fatalf("saved Qobuz credentials were not reloaded: token=%q user=%q",restored.settings.QobuzUserAuthToken,restored.settings.QobuzUserID)
	}
}

func TestQobuzHealthReportsInvalidSavedTokenWithoutPassword(t *testing.T) {
	server:=httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
		w.WriteHeader(http.StatusUnauthorized)
		_ = json.NewEncoder(w).Encode(map[string]any{"status":"error","message":"invalid token"})
	}))
	defer server.Close()
	settings:=config.Defaults()
	settings.QobuzBaseURL=server.URL
	settings.QobuzAppSecret="app-secret"
	settings.QobuzUserAuthToken="stale-token"
	settings.QobuzUserID="user-7"
	q:=NewQobuz(settings,server.Client())
	status:=q.CheckHealth(context.Background())
	if status.Healthy||status.LastError=="" { t.Fatalf("invalid account was not reported: %#v",status) }
}


func TestQobuzHealthMonitorChecksImmediatelyAndStops(t *testing.T) {
	server:=httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
		_ = json.NewEncoder(w).Encode(map[string]any{"user_auth_token":"token","user":map[string]any{"id":"monitor-user"}})
	}))
	defer server.Close()
	settings:=config.Defaults();settings.QobuzBaseURL=server.URL;settings.QobuzAppSecret="app-secret";settings.QobuzUserAuthToken="token";settings.QobuzUserID="monitor-user"
	q:=NewQobuz(settings,server.Client())
	ctx,cancel:=context.WithCancel(context.Background())
	result:=make(chan QobuzStatus,1)
	go q.RunHealthMonitor(ctx,time.Hour,func(status QobuzStatus){result<-status;cancel()})
	select {
	case status:=<-result:
		if !status.Healthy||status.UserID!="monitor-user" { t.Fatalf("initial Qobuz health check failed: %#v",status) }
	case <-time.After(2*time.Second):
		cancel()
		t.Fatal("Qobuz health monitor did not check immediately")
	}
}
