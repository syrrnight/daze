package contract

type QualityOption struct { Value string `json:"value"`; Label string `json:"label"` }
type Setting struct {
	Key string `json:"key"`
	Type string `json:"type"`
	Label string `json:"label"`
	Default string `json:"default"`
	Options []QualityOption `json:"options"`
}
type Manifest struct {
	ID string `json:"id"`
	Name string `json:"name"`
	Version string `json:"version"`
	Resources []string `json:"resources"`
	AllowDownloads int `json:"allowDownloads"`
	CheckValidLossless int `json:"checkValidLossless"`
	AveuAuth bool `json:"aveuAuth"`
	Settings []Setting `json:"settings"`
}
type Track struct {
	ID string `json:"id"`
	Title string `json:"title"`
	Artist string `json:"artist"`
	Album string `json:"album"`
	Duration *float64 `json:"duration,omitempty"`
	ArtworkURL *string `json:"artworkURL,omitempty"`
	AlbumArtworkURL *string `json:"albumArtworkURL,omitempty"`
	Format string `json:"format"`
	AudioQuality string `json:"audioQuality"`
	AudioMode *string `json:"audioMode,omitempty"`
	AudioModes []string `json:"audioModes"`
	StreamURL *string `json:"streamURL,omitempty"`
	ISRC *string `json:"isrc,omitempty"`
}
type SearchResponse struct { Tracks []Track `json:"tracks"` }
type Stream struct {
	URL string `json:"url"`
	Format string `json:"format"`
	Quality string `json:"quality"`
	Codec string `json:"codec"`
	Container string `json:"container"`
	Manifest string `json:"manifest"`
	ManifestData string `json:"-"`
	Encrypted bool `json:"encrypted"`
	SampleRate *int `json:"sampleRate,omitempty"`
	BitDepth *int `json:"bitDepth,omitempty"`
	Bitrate *int `json:"bitrate,omitempty"`
	IsAtmos bool `json:"isAtmos"`
	AudioMode *string `json:"audioMode,omitempty"`
	ExpiresAt *string `json:"expiresAt,omitempty"`
	Error *string `json:"error,omitempty"`
}
type Error struct { Error string `json:"error"`; Code string `json:"code"`; Message *string `json:"message,omitempty"` }
