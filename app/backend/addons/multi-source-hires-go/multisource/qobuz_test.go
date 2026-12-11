package multisource

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestQobuzResolve(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/a/stream/12345" {
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
		if got := r.URL.Query().Get("quality"); got != "HI_RES" {
			t.Fatalf("unexpected quality: %s", got)
		}
		if r.Header.Get("Accept") != "application/json" {
			t.Fatal("missing JSON Accept header")
		}
		fmt.Fprint(w, `{"url":"https://cdn.example/audio.flac","sampleRate":96000,"bitDepth":24}`)
	}))
	defer server.Close()

	resolver := &QobuzResolver{BaseURL: server.URL + "/a", Client: server.Client()}
	got, err := resolver.Resolve(context.Background(), "qb:12345", "LOSSLESS")
	if err != nil {
		t.Fatal(err)
	}
	if got == nil {
		t.Fatal("expected a resolved stream")
	}
	if got.URL != "https://cdn.example/audio.flac" || got.Provider != "Qobuz" {
		t.Fatalf("unexpected result: %#v", got)
	}
	if got.Quality != "Lossless · 24-bit / 96 kHz" {
		t.Fatalf("unexpected quality label: %q", got.Quality)
	}
}

func TestQobuzRejectsInvalidIDsAndUnsafeURLs(t *testing.T) {
	t.Run("invalid ID", func(t *testing.T) {
		resolver := &QobuzResolver{BaseURL: "https://example.test", Client: http.DefaultClient}
		if _, err := resolver.Resolve(context.Background(), "qb:../../etc/passwd", "LOSSLESS"); err == nil {
			t.Fatal("expected invalid ID error")
		}
	})
	t.Run("non-HTTPS media URL", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			fmt.Fprint(w, `{"url":"http://cdn.example/audio.flac"}`)
		}))
		defer server.Close()
		resolver := &QobuzResolver{BaseURL: server.URL, Client: server.Client()}
		got, err := resolver.Resolve(context.Background(), "123", "LOW")
		if err != nil || got != nil {
			t.Fatalf("expected unsafe URL to be rejected, got %#v, %v", got, err)
		}
	})
	t.Run("encrypted stream", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			fmt.Fprint(w, `{"url":"https://cdn.example/audio.flac","encrypted":true}`)
		}))
		defer server.Close()
		resolver := &QobuzResolver{BaseURL: server.URL, Client: server.Client()}
		got, err := resolver.Resolve(context.Background(), "123", "LOW")
		if err != nil || got != nil {
			t.Fatalf("expected encrypted stream to be rejected, got %#v, %v", got, err)
		}
	})
}

func TestQobuzQualityMapping(t *testing.T) {
	cases := map[string]string{
		"LOSSLESS": "LOSSLESS",
		"HI_RES": "LOSSLESS",
		"HIGH": "HIGH",
		"LOW": "LOW",
		"unknown": "LOSSLESS",
	}
	for input, want := range cases {
		if got := normaliseQobuzQuality(input); got != want {
			t.Errorf("normaliseQobuzQuality(%q) = %q, want %q", input, got, want)
		}
	}
}
