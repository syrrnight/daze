package provider

import (
	"context"
	"crypto/md5"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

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
	// Keep the test TLS trust roots while preserving the production HTTPS check.
	client.Transport = &http.Transport{TLSClientConfig: &tls.Config{RootCAs: server.Client().Transport.(*http.Transport).TLSClientConfig.RootCAs}}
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
			transport := &http.Transport{TLSClientConfig: &tls.Config{RootCAs: server.Client().Transport.(*http.Transport).TLSClientConfig.RootCAs}}
			client.Transport = transport
			q := NewQobuz(settings, client)
			if _, err := q.Resolve(context.Background(), "123456", "max"); err == nil {
				t.Fatal("Resolve() unexpectedly accepted an unsafe stream")
			}
		})
	}
}

