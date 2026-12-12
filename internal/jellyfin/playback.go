package jellyfin

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/NickBevers/iglo-home/internal/mpv"
	"github.com/NickBevers/iglo-home/internal/video"
)

type Playback struct {
	URL               string
	Headers           http.Header
	ItemID            string
	SourceID          string
	SessionID         string
	Method            string
	HDR               bool
	HDR10Scanout      bool
	FrameRate         float64
	Tracks            *mpv.Tracks
	SubtitlesDisabled bool
}

type PlaybackState struct {
	Position time.Duration
	Paused   bool
	Failed   bool
}

type Languages = video.Languages

type playbackInfo struct {
	PlaySessionID string
	MediaSources  []struct {
		ID                 string
		SupportsDirectPlay bool
		TranscodingURL     string
		MediaStreams       []mediaStream
	}
}

// Track fields and the subtitle route were checked against the live
// Jellyfin 12.4.0 OpenAPI schema on 2026-12-12.
type mediaStream struct {
	Index            int
	Type             string
	Language         string
	IsDefault        bool
	IsOriginal       bool
	IsForced         bool
	IsExternal       bool
	VideoRange       string
	VideoRangeType   string
	Codec            string
	BitDepth         int
	ColorRange       string
	ColorSpace       string
	PixelFormat      string
	RealFrameRate    float64
	AverageFrameRate float64
}

// PlaybackInfoDto checked against Jellyfin v12.4 on 2026-12-10.
type playbackRequest struct {
	UserID                                                  string
	DeviceProfile                                           profile
	EnableDirectPlay, EnableDirectStream, EnableTranscoding bool
	MediaSourceID                                           string `json:",omitempty"`
	AudioStreamIndex, SubtitleStreamIndex                   *int   `json:",omitempty"`
	AlwaysBurnInSubtitleWhenTranscoding                     bool   `json:",omitempty"`
}

type profile struct {
	Name                string
	MaxStreamingBitrate int
	DirectPlayProfiles  []directProfile
	TranscodingProfiles []transcodeProfile
	CodecProfiles       []codecProfile
	SubtitleProfiles    []subtitleProfile
}

type directProfile struct{ Type, Container, VideoCodec, AudioCodec string }
type subtitleProfile struct{ Format, Method string }
type transcodeProfile struct{ Type, Context, Protocol, Container, VideoCodec, AudioCodec string }
type codecProfile struct {
	Type, Codec string
	Conditions  []condition
}
type condition struct {
	Condition, Property, Value string
	IsRequired                 bool
}

// PlaybackInfo and the device profile fields were checked against Jellyfin
// v12.4 on 2026-12-10. The Pi 4 can decode High 10 HEVC but needs a server
// transcode for High 10 H.264. The H.264 direct profile stays at 1080p.
func piProfile() profile {
	return profile{
		Name: "Iglo Home Pi 4", MaxStreamingBitrate: 80_000_000,
		DirectPlayProfiles: []directProfile{
			{Type: "Video", Container: video.Pi4DirectContainers, VideoCodec: video.Pi4DirectVideoCodecs, AudioCodec: "aac,ac3,eac3,truehd,dts,opus,flac,mp3,vorbis,pcm_s16le,pcm_s24le"},
		},
		TranscodingProfiles: []transcodeProfile{
			{Type: "Video", Context: "Streaming", Protocol: "hls", Container: "ts", VideoCodec: "h264", AudioCodec: "aac,ac3,eac3"},
		},
		// Jellyfin 12.4.0 accepts embedded ASS for direct play with this
		// profile. Verified on the Pi with mpv 0.40.0 on 2026-12-11.
		SubtitleProfiles: []subtitleProfile{{Format: "ass", Method: "Embed"}},
		CodecProfiles: []codecProfile{
			{Type: "Video", Codec: video.Pi4H264, Conditions: []condition{
				{Condition: "LessThanEqual", Property: "VideoBitDepth", Value: strconv.Itoa(video.Pi4H264MaxBitDepth), IsRequired: true},
				{Condition: "LessThanEqual", Property: "Width", Value: strconv.Itoa(video.Pi4H264MaxWidth), IsRequired: true},
				{Condition: "LessThanEqual", Property: "Height", Value: strconv.Itoa(video.Pi4H264MaxHeight), IsRequired: true},
			}},
		},
	}
}

// PreparePlayback negotiates a direct or HLS playback URL. Authorization
// stays in the request header even when Jellyfin returns it in the URL.
func (c *Client) PreparePlayback(ctx context.Context, itemID string) (Playback, error) {
	return c.PreparePlaybackWithLanguages(ctx, itemID, Languages{})
}

func (c *Client) PreparePlaybackWithLanguages(ctx context.Context, itemID string, languages Languages) (Playback, error) {
	if c.token == "" || !validSegment(itemID) {
		return Playback{}, errors.New("invalid Jellyfin playback request")
	}
	body := playbackRequest{UserID: c.userID, DeviceProfile: piProfile(), EnableDirectPlay: true, EnableTranscoding: true}
	var result playbackInfo
	path := "/Items/" + itemID + "/PlaybackInfo"
	if err := c.json(ctx, http.MethodPost, path, nil, body, &result); err != nil {
		return Playback{}, err
	}
	for _, source := range result.MediaSources {
		if !source.SupportsDirectPlay || !validSegment(source.ID) {
			continue
		}
		address := c.endpoint("/Videos/"+itemID+"/stream", url.Values{
			"Static": {"true"}, "MediaSourceId": {source.ID},
		})
		playback := Playback{URL: address, Headers: c.headers(), ItemID: itemID, SourceID: source.ID, SessionID: result.PlaySessionID, Method: "DirectPlay"}
		for _, stream := range source.MediaStreams {
			if stream.Type != "Video" {
				continue
			}
			playback.HDR = strings.EqualFold(stream.VideoRange, "HDR")
			// VideoRangeType and stream fields checked against Jellyfin 12.4.0
			// on 2026-12-11. The Pi scanout uses the limited 4:2:0 PQ base layer.
			playback.HDR10Scanout = playback.HDR && (stream.VideoRangeType == "HDR10" || stream.VideoRangeType == "HDR10Plus") &&
				stream.Codec == "hevc" && stream.BitDepth == 10 &&
				(stream.ColorRange == "" || stream.ColorRange == "tv") &&
				(stream.ColorSpace == "" || stream.ColorSpace == "bt2020nc") &&
				(stream.PixelFormat == "" || stream.PixelFormat == "yuv420p10le")
			// Confirmed RealFrameRate and AverageFrameRate on Jellyfin
			// 12.4.0 with PQ and HLG episodes on 2026-12-11.
			playback.FrameRate = stream.AverageFrameRate
			if playback.FrameRate <= 0 {
				playback.FrameRate = stream.RealFrameRate
			}
			break
		}
		picks := selectTracks(source.MediaStreams, languages)
		playback.Tracks = c.directTracks(itemID, source.ID, picks)
		playback.SubtitlesDisabled = picks.disableSubtitles
		return playback, nil
	}
	for _, source := range result.MediaSources {
		if !validSegment(source.ID) {
			continue
		}
		address := c.transcodeURL(itemID, source.TranscodingURL)
		if address == "" {
			continue
		}
		selected := Playback{URL: address, Headers: c.headers(), ItemID: itemID, SourceID: source.ID, SessionID: result.PlaySessionID, Method: "Transcode"}
		picks := selectTracks(source.MediaStreams, languages)
		if picks.audio != nil {
			body.AudioStreamIndex = &picks.audio.Index
		}
		if picks.subtitle != nil {
			body.SubtitleStreamIndex = &picks.subtitle.Index
			body.AlwaysBurnInSubtitleWhenTranscoding = true
		} else if picks.disableSubtitles {
			disabled := -1
			body.SubtitleStreamIndex = &disabled
		}
		selected.SubtitlesDisabled = picks.disableSubtitles
		if body.AudioStreamIndex == nil && body.SubtitleStreamIndex == nil {
			return selected, nil
		}
		body.MediaSourceID = source.ID
		var preferred playbackInfo
		if err := c.json(ctx, http.MethodPost, path, nil, body, &preferred); err != nil {
			return Playback{}, err
		}
		for _, value := range preferred.MediaSources {
			if url := c.transcodeURL(itemID, value.TranscodingURL); value.ID == source.ID && url != "" {
				selected.URL, selected.SessionID = url, preferred.PlaySessionID
				return selected, nil
			}
		}
		return Playback{}, errors.New("Jellyfin could not use the requested audio or subtitles.")
	}
	return Playback{}, errors.New("Jellyfin did not provide a playable source")
}

func (c *Client) transcodeURL(itemID, rawURL string) string {
	address, err := url.Parse(rawURL)
	if err != nil || address.IsAbs() || address.Host != "" || address.User != nil {
		return ""
	}
	path := address.Path
	if c.base.Path != "" {
		path = strings.TrimPrefix(path, c.base.Path+"/")
	}
	parts := strings.Split(strings.TrimPrefix(path, "/"), "/")
	if len(parts) != 3 || !strings.EqualFold(parts[0], "videos") ||
		!strings.EqualFold(strings.ReplaceAll(parts[1], "-", ""), strings.ReplaceAll(itemID, "-", "")) ||
		!strings.EqualFold(parts[2], "master.m3u8") {
		return ""
	}
	query := address.Query()
	for key := range query {
		switch strings.ToLower(key) {
		case "apikey", "api_key", "access_token", "x-emby-token", "token":
			query.Del(key)
		}
	}
	return c.endpoint(path, query)
}

type playbackReport struct {
	ItemID, MediaSourceID, PlaySessionID, PlayMethod string
	PositionTicks                                    int64
	CanSeek, IsPaused, Failed                        bool
}

func (p Playback) report(state PlaybackState) playbackReport {
	return playbackReport{
		ItemID: p.ItemID, MediaSourceID: p.SourceID, PlaySessionID: p.SessionID, PlayMethod: p.Method,
		PositionTicks: max(0, int64(state.Position/100)), CanSeek: true, IsPaused: state.Paused, Failed: state.Failed,
	}
}

func (c *Client) Started(ctx context.Context, playback Playback, state PlaybackState) error {
	return c.json(ctx, http.MethodPost, "/Sessions/Playing", nil, playback.report(state), nil)
}

func (c *Client) Progress(ctx context.Context, playback Playback, state PlaybackState) error {
	return c.json(ctx, http.MethodPost, "/Sessions/Playing/Progress", nil, playback.report(state), nil)
}

func (c *Client) Stopped(ctx context.Context, playback Playback, state PlaybackState) error {
	return c.json(ctx, http.MethodPost, "/Sessions/Playing/Stopped", nil, playback.report(state), nil)
}
