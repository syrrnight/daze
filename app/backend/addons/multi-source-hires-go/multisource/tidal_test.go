package multisource

import (
	"context"
	"encoding/binary"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func flacProbeHeader() []byte {
	data := make([]byte, 42)
	copy(data[:4], "fLaC")
	data[4] = 0x00 // STREAMINFO block
	data[7] = 34
	packed := uint64(96000)<<44 | uint64(1)<<41 | uint64(23)<<36 | uint64(96000*180)
	binary.BigEndian.PutUint64(data[18:26], packed)
	return data
}

func TestTidalResolveVerifiesFLAC(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/track/123456789012345" {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		if r.Header.Get("Range") != "bytes=0-63" {
			t.Errorf("unexpected range: %s", r.Header.Get("Range"))
		}
		w.Header().Set("Content-Range", "bytes 0-41/1000000")
		w.WriteHeader(http.StatusPartialContent)
		_, _ = w.Write(flacProbeHeader())
	}))
	defer server.Close()

	resolver := &TidalResolver{IndexURL: server.URL, Client: server.Client()}
	got, err := resolver.Resolve(context.Background(), "td:123456789012345")
	if err != nil {
		t.Fatal(err)
	}
	if got == nil {
		t.Fatal("expected a verified FLAC stream")
	}
	if got.Codec != "flac" || got.SampleRate != 96000 || got.BitDepth != 24 || got.Provider != "Tidal" {
		t.Fatalf("unexpected stream: %#v", got)
	}
}

func TestTidalRejectsShortTrackIDs(t *testing.T) {
	resolver := &TidalResolver{IndexURL: "https://tracks.example", Client: http.DefaultClient}
	if _, err := resolver.Resolve(context.Background(), "td:12345"); err == nil {
		t.Fatal("expected invalid ID error")
	}
}

func ExampleNewTidalResolver() {
	resolver := NewTidalResolver(nil)
	fmt.Println(resolver.IndexURL != "")
	// Output: true
}
