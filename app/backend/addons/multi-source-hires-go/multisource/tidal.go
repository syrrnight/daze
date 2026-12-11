package multisource

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strings"
)

type TidalResolver struct {
	IndexURL string
	Client *http.Client
	Native *NativeTidalResolver
}

func NewTidalResolver(client *http.Client) *TidalResolver {
	if client == nil {
		client = http.DefaultClient
	}
	index := strings.TrimRight(os.Getenv("TIDAL_INDEX_BASE_URL"), "/")
	if index == "" {
		index = "https://tracks.monochrome.st"
	}
	return &TidalResolver{IndexURL: index, Client: client, Native: NewNativeTidalResolverFromEnv(client)}
}

// Resolve verifies that the Tidal index returns a directly playable FLAC stream.
func (r *TidalResolver) Resolve(ctx context.Context, id string) (*ResolvedStream, error) { return r.ResolveQuality(ctx,id,"max","") }

func (r *TidalResolver) ResolveQuality(ctx context.Context,id,quality,atmos string)(*ResolvedStream,error){
	if r != nil && r.Native != nil { return r.Native.ResolveWithMode(ctx,id,quality,atmos) }
	trackID := strings.TrimPrefix(strings.TrimSpace(id), "td:")
	if len(trackID) < 15 || !qobuzTrackID.MatchString(trackID) {
		return nil, fmt.Errorf("invalid Tidal track ID")
	}
	if r == nil || r.Client == nil {
		return nil, fmt.Errorf("Tidal resolver is not configured")
	}
	base, err := url.Parse(strings.TrimRight(r.IndexURL, "/"))
	if err != nil || base.Scheme != "https" || base.Host == "" {
		return nil, fmt.Errorf("invalid Tidal index URL")
	}
	base.Path += "/track/" + trackID
	description := DescribeAudioURL(ctx, r.Client, base.String(), 9_000_000_000)
	if description.Error != "" {
		return nil, nil
	}
	if description.Codec != "flac" || description.SampleRate == 0 || description.BitDepth == 0 {
		return nil, nil
	}
	return &ResolvedStream{
		URL: description.URL, Codec: "flac", Container: "flac",
		Manifest: "none", Encrypted: false, SampleRate: description.SampleRate,
		BitDepth: description.BitDepth, Bitrate: description.Bitrate,
		Format: "flac", Quality: QualityLabel(description), Provider: "Tidal",
	}, nil
}
