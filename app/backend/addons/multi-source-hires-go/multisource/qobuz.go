package multisource

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
	"time"
)

var qobuzTrackID = regexp.MustCompile(`^\d+$`)

type QobuzResolver struct {
	BaseURL string
	Client  *http.Client
	Native  *NativeQobuzResolver
}

type ResolvedStream struct {
	URL        string `json:"url"`
	Codec      string `json:"codec,omitempty"`
	Container  string `json:"container,omitempty"`
	Manifest   string `json:"manifest"`
	ManifestData string `json:"-"`
	Encrypted  bool   `json:"encrypted"`
	SampleRate uint32 `json:"sampleRate,omitempty"`
	BitDepth   uint8  `json:"bitDepth,omitempty"`
	Bitrate    int64  `json:"bitrate,omitempty"`
	Format     string `json:"format,omitempty"`
	Quality    string `json:"quality,omitempty"`
	Provider   string `json:"provider"`
}

type qobuzPayload struct {
	URL        string `json:"url"`
	Codec      string `json:"codec"`
	Container  string `json:"container"`
	Encrypted  bool   `json:"encrypted"`
	SampleRate uint32 `json:"sampleRate"`
	BitDepth   uint8  `json:"bitDepth"`
	Bitrate    int64  `json:"bitrate"`
	Error      string `json:"error"`
}

func NewQobuzResolver(client *http.Client) *QobuzResolver {
	if client == nil {
		client = &http.Client{Timeout: 8 * time.Second}
	}
	base := strings.TrimRight(os.Getenv("QOBUZ_UPSTREAM_BASE_URL"), "/")
	if base == "" {
		base = "https://soundfean-musics.onrender.com/a"
	}
	native := NewNativeQobuzResolverFromEnv(client)
	return &QobuzResolver{BaseURL: base, Client: client, Native: native}
}

// Resolve fetches a Qobuz stream URL without exposing upstream error bodies.
func (r *QobuzResolver) Resolve(ctx context.Context, id, quality string) (*ResolvedStream, error) {
	if r != nil && r.Native != nil { return r.Native.Resolve(ctx, id, quality) }
	trackID := strings.TrimPrefix(strings.TrimSpace(id), "qb:")
	if !qobuzTrackID.MatchString(trackID) {
		return nil, fmt.Errorf("invalid Qobuz track ID")
	}
	if r == nil || r.Client == nil {
		return nil, fmt.Errorf("Qobuz resolver is not configured")
	}
	base, err := url.Parse(strings.TrimRight(r.BaseURL, "/"))
	if err != nil || (base.Scheme != "https" && base.Scheme != "http") || base.Host == "" {
		return nil, fmt.Errorf("invalid Qobuz upstream URL")
	}
	tier := normaliseQobuzQuality(quality)
	upstreamQuality := map[string]string{"LOSSLESS": "HI_RES", "HIGH": "LOSSLESS", "LOW": "LOW"}[tier]
	base.Path += "/stream/" + trackID
	query := base.Query()
	query.Set("quality", upstreamQuality)
	base.RawQuery = query.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base.String(), nil)
	if err != nil {
		return nil, fmt.Errorf("create Qobuz request: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	resp, err := r.Client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("Qobuz upstream request failed: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("Qobuz upstream returned HTTP %d", resp.StatusCode)
	}
	var payload qobuzPayload
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return nil, fmt.Errorf("decode Qobuz response: %w", err)
	}
	if payload.Error != "" || payload.URL == "" || payload.Encrypted {
		return nil, nil
	}
	streamURL, err := url.Parse(payload.URL)
	if err != nil || streamURL.Scheme != "https" || streamURL.Host == "" || streamURL.User != nil {
		return nil, nil
	}
	codec := payload.Codec
	if codec == "" {
		codec = "flac"
	}
	container := payload.Container
	if container == "" {
		container = "flac"
	}
	description := AudioDescription{Codec: codec, SampleRate: payload.SampleRate, BitDepth: payload.BitDepth}
	return &ResolvedStream{
		URL: payload.URL, Codec: codec, Container: container, Manifest: "none",
		Encrypted: false, SampleRate: payload.SampleRate, BitDepth: payload.BitDepth,
		Bitrate: payload.Bitrate, Format: codec, Quality: QualityLabel(description),
		Provider: "Qobuz",
	}, nil
}

func normaliseQobuzQuality(raw string) string {
	q := strings.ToUpper(strings.TrimSpace(raw))
	switch {
	case q == "HIGH" || strings.Contains(q, "HIGH"):
		return "HIGH"
	case q == "LOW" || strings.Contains(q, "LOW"):
		return "LOW"
	default:
		return "LOSSLESS"
	}
}
