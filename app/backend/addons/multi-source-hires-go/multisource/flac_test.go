package multisource

import (
	"encoding/binary"
	"testing"
)

func flacFixture(rate uint32, channels, depth uint8, samples uint64) []byte {
	data := make([]byte, 42)
	copy(data, "fLaC")
	data[4] = 0
	data[7] = 34
	packed := uint64(rate)<<44 | uint64(channels-1)<<41 | uint64(depth-1)<<36 | samples
	binary.BigEndian.PutUint64(data[18:26], packed)
	return data
}

func TestParseStreamInfo(t *testing.T) {
	got, ok := ParseStreamInfo(flacFixture(192000, 2, 24, 547*192000))
	if !ok { t.Fatal("expected valid FLAC header") }
	if got.SampleRate != 192000 || got.Channels != 2 || got.BitDepth != 24 { t.Fatalf("unexpected metadata: %+v", got) }
	if got.Duration < 546.99 || got.Duration > 547.01 { t.Fatalf("duration = %f", got.Duration) }
}

func TestParseStreamInfoRejectsInvalidHeaders(t *testing.T) {
	valid := flacFixture(44100, 2, 16, 1000)
	if _, ok := ParseStreamInfo(valid[:20]); ok { t.Fatal("accepted truncated header") }
	if _, ok := ParseStreamInfo(make([]byte, 42)); ok { t.Fatal("accepted non-FLAC header") }
	valid[4] = 1
	if _, ok := ParseStreamInfo(valid); ok { t.Fatal("accepted non-STREAMINFO first block") }
}

func TestQualityLabel(t *testing.T) {
	if got := QualityLabel(AudioDescription{Codec:"flac", SampleRate:192000, BitDepth:24}); got != "Lossless · 24-bit / 192 kHz" { t.Fatalf("label = %q", got) }
	if got := QualityLabel(AudioDescription{Codec:"mp3"}); got != "MP3 320 kbps" { t.Fatalf("label = %q", got) }
}
