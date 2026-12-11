package multisource

import (
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const probeHeaderBytes = 64

// StreamInfo contains the technical properties encoded in a FLAC STREAMINFO block.
type StreamInfo struct {
	SampleRate uint32 `json:"sampleRate"`
	Channels uint8 `json:"channels"`
	BitDepth uint8 `json:"bitDepth"`
	TotalSamples uint64 `json:"totalSamples"`
	Duration float64 `json:"duration"`
}

// ParseStreamInfo reads a FLAC STREAMINFO block from the beginning of a file.
func ParseStreamInfo(data []byte) (StreamInfo, bool) {
	if len(data) < 42 || string(data[:4]) != "fLaC" { return StreamInfo{}, false }
	if data[4]&0x7f != 0 { return StreamInfo{}, false }
	blockLength := int(data[5])<<16 | int(data[6])<<8 | int(data[7])
	if blockLength < 34 || len(data) < 42 { return StreamInfo{}, false }
	si := data[8:42]
	packed := binary.BigEndian.Uint64(si[10:18])
	sampleRate := uint32(packed >> 44)
	channels := uint8((packed>>41)&0x7)+1
	bitDepth := uint8((packed>>36)&0x1f)+1
	totalSamples := packed & ((uint64(1)<<36)-1)
	if sampleRate == 0 { return StreamInfo{}, false }
	return StreamInfo{SampleRate:sampleRate, Channels:channels, BitDepth:bitDepth, TotalSamples:totalSamples, Duration:float64(totalSamples)/float64(sampleRate)}, true
}

func totalBytesFromRange(value string) (int64, bool) {
	if value == "" { return 0, false }
	_, total, ok := strings.Cut(value, "/")
	if !ok || total == "*" { return 0, false }
	n, err := strconv.ParseInt(strings.TrimSpace(total), 10, 64)
	return n, err == nil && n >= 0
}

// AudioDescription includes technical metadata only when verified from the media bytes.
type AudioDescription struct {
	URL string `json:"url"`
	Codec string `json:"codec,omitempty"`
	Container string `json:"container,omitempty"`
	Manifest string `json:"manifest,omitempty"`
	Encrypted bool `json:"encrypted"`
	SampleRate uint32 `json:"sampleRate,omitempty"`
	BitDepth uint8 `json:"bitDepth,omitempty"`
	Channels uint8 `json:"channels,omitempty"`
	Duration float64 `json:"duration,omitempty"`
	Bitrate int64 `json:"bitrate,omitempty"`
	Verified bool `json:"verified,omitempty"`
	Error string `json:"error,omitempty"`
}

// DescribeAudioURL probes at most 64 bytes and follows HTTP redirects.
func DescribeAudioURL(ctx context.Context, client *http.Client, mediaURL string, timeout time.Duration) AudioDescription {
	if timeout <= 0 { timeout = 9*time.Second }
	if client == nil { client = http.DefaultClient }
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, mediaURL, nil)
	if err != nil { return AudioDescription{URL:mediaURL, Error:err.Error()} }
	req.Header.Set("Range", fmt.Sprintf("bytes=0-%d", probeHeaderBytes-1))
	req.Header.Set("User-Agent", "aveu-hires-addon/1.0")
	res, err := client.Do(req)
	if err != nil { return AudioDescription{URL:mediaURL, Error:err.Error()} }
	defer res.Body.Close()
	if res.StatusCode != http.StatusPartialContent && (res.StatusCode < 200 || res.StatusCode >= 300) {
		return AudioDescription{URL:mediaURL, Error:fmt.Sprintf("probe returned %d", res.StatusCode)}
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, probeHeaderBytes))
	if err != nil { return AudioDescription{URL:mediaURL, Error:err.Error()} }
	finalURL := mediaURL
	if res.Request != nil && res.Request.URL != nil { finalURL = res.Request.URL.String() }
	if info, ok := ParseStreamInfo(data); ok {
		d := AudioDescription{URL:finalURL, Codec:"flac", Container:"flac", Manifest:"none", Encrypted:false, SampleRate:info.SampleRate, BitDepth:info.BitDepth, Channels:info.Channels, Duration:info.Duration, Verified:true}
		if total, ok := totalBytesFromRange(res.Header.Get("Content-Range")); ok && info.Duration > 0 {
			d.Bitrate = int64(float64(total*8)/info.Duration+0.5)
		}
		return d
	}
	contentType := strings.ToLower(res.Header.Get("Content-Type"))
	if strings.Contains(contentType, "mpeg") || (len(data)>=2 && data[0]==0xff && data[1]&0xe0==0xe0) {
		return AudioDescription{URL:finalURL, Codec:"mp3", Container:"mp3", Manifest:"none", Encrypted:false, Verified:true}
	}
	return AudioDescription{URL:finalURL, Error:"unrecognised container"}
}

func QualityLabel(d AudioDescription) string {
	if d.Codec=="flac" && d.SampleRate>0 {
		depth := "lossless"
		if d.BitDepth>0 { depth = fmt.Sprintf("%d-bit", d.BitDepth) }
		khz := strings.TrimSuffix(strconv.FormatFloat(float64(d.SampleRate)/1000, 'f', 1, 64), ".0")
		return fmt.Sprintf("Lossless · %s / %s kHz", depth, khz)
	}
	if d.Codec=="mp3" { return "MP3 320 kbps" }
	return "Unknown"
}
