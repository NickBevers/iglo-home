package jellyfin

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"
)

type Playback struct {
	URL       string
	Headers   http.Header
	ItemID    string
	SourceID  string
	SessionID string
	Method    string
}

type PlaybackState struct {
	Position time.Duration
	Paused   bool
	Failed   bool
}

type profile struct {
	Name                string
	MaxStreamingBitrate int
	DirectPlayProfiles  []directProfile
	TranscodingProfiles []transcodeProfile
	CodecProfiles       []codecProfile
}

type directProfile struct{ Type, Container, VideoCodec, AudioCodec string }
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
			{Type: "Video", Container: "mkv,mp4,m4v,mov,mpegts,ts", VideoCodec: "h264,hevc", AudioCodec: "aac,ac3,eac3,truehd,dts,opus,flac,mp3,vorbis,pcm_s16le,pcm_s24le"},
		},
		TranscodingProfiles: []transcodeProfile{
			{Type: "Video", Context: "Streaming", Protocol: "hls", Container: "ts", VideoCodec: "h264", AudioCodec: "aac,ac3,eac3"},
		},
		CodecProfiles: []codecProfile{
			{Type: "Video", Codec: "h264", Conditions: []condition{
				{Condition: "LessThanEqual", Property: "VideoBitDepth", Value: "8", IsRequired: true},
				{Condition: "LessThanEqual", Property: "Width", Value: "1920", IsRequired: true},
				{Condition: "LessThanEqual", Property: "Height", Value: "1088", IsRequired: true},
			}},
		},
	}
}

// PreparePlayback negotiates a direct or HLS playback URL. Authorization
// stays in the request header even when Jellyfin returns it in the URL.
func (c *Client) PreparePlayback(ctx context.Context, itemID string) (Playback, error) {
	if c.token == "" || !validSegment(itemID) {
		return Playback{}, errors.New("invalid Jellyfin playback request")
	}
	body := struct {
		UserID             string
		DeviceProfile      profile
		EnableDirectPlay   bool
		EnableDirectStream bool
		EnableTranscoding  bool
	}{c.userID, piProfile(), true, false, true}
	var result struct {
		PlaySessionID string
		MediaSources  []struct {
			ID                 string
			SupportsDirectPlay bool
			TranscodingURL     string
		}
	}
	if err := c.json(ctx, http.MethodPost, "/Items/"+itemID+"/PlaybackInfo", nil, body, &result); err != nil {
		return Playback{}, err
	}
	for _, source := range result.MediaSources {
		if !source.SupportsDirectPlay || !validSegment(source.ID) {
			continue
		}
		address := c.endpoint("/Videos/"+itemID+"/stream", url.Values{
			"Static": {"true"}, "MediaSourceId": {source.ID},
		})
		return Playback{URL: address, Headers: c.headers(), ItemID: itemID, SourceID: source.ID, SessionID: result.PlaySessionID, Method: "DirectPlay"}, nil
	}
	for _, source := range result.MediaSources {
		if !validSegment(source.ID) {
			continue
		}
		address := c.transcodeURL(itemID, source.TranscodingURL)
		if address != "" {
			return Playback{URL: address, Headers: c.headers(), ItemID: itemID, SourceID: source.ID, SessionID: result.PlaySessionID, Method: "Transcode"}, nil
		}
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
