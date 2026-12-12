package jellyfin

import (
	"fmt"
	"strings"

	"github.com/NickBevers/iglo-home/internal/mpv"
	"github.com/NickBevers/iglo-home/internal/video"
)

type trackPicks struct {
	audio, subtitle           *mediaStream
	audioOrder, subtitleOrder int
	disableSubtitles          bool
}

func selectTracks(streams []mediaStream, languages Languages) trackPicks {
	languages = languages.ForOriginal(originalAudio(streams))
	picks := trackPicks{disableSubtitles: languages.StrictSubtitles || strings.EqualFold(languages.Subtitles, "off")}
	audioOrder, subtitleOrder := 0, 0
	for i := range streams {
		track := &streams[i]
		switch track.Type {
		case "Audio":
			if picks.audio == nil && video.MatchesLanguage(track.Language, languages.Audio) {
				picks.audio, picks.audioOrder = track, audioOrder
			}
			if !track.IsExternal {
				audioOrder++
			}
		case "Subtitle":
			if (picks.subtitle == nil || picks.subtitle.IsForced && !track.IsForced) && video.MatchesLanguage(track.Language, languages.Subtitles) {
				picks.subtitle, picks.subtitleOrder = track, subtitleOrder
			}
			if !track.IsExternal {
				subtitleOrder++
			}
		}
	}
	return picks
}

func originalAudio(streams []mediaStream) string {
	var first, preferred *mediaStream
	for i := range streams {
		track := &streams[i]
		if track.Type != "Audio" {
			continue
		}
		if track.IsOriginal && track.Language != "" {
			return track.Language
		}
		if preferred == nil && track.IsDefault && track.Language != "" {
			preferred = track
		}
		if first == nil {
			first = track
		}
	}
	if preferred != nil {
		return preferred.Language
	}
	if first != nil {
		return first.Language
	}
	return ""
}

func (c *Client) directTracks(itemID, sourceID string, picks trackPicks) *mpv.Tracks {
	var tracks mpv.Tracks
	if picks.audio != nil && !picks.audio.IsExternal {
		tracks.AudioOrder = &picks.audioOrder
	}
	if sub := picks.subtitle; sub != nil {
		if !sub.IsExternal {
			tracks.SubtitleOrder = &picks.subtitleOrder
		} else if format := subtitleFormat(sub.Codec); format != "" && sub.Index >= 0 {
			path := fmt.Sprintf("/Videos/%s/%s/Subtitles/%d/Stream.%s", itemID, sourceID, sub.Index, format)
			tracks.SelectSubtitle = c.endpoint(path, nil)
			tracks.ExternalSubtitles = []string{tracks.SelectSubtitle}
		}
	}
	if tracks.AudioOrder == nil && tracks.SubtitleOrder == nil && tracks.SelectSubtitle == "" {
		return nil
	}
	return &tracks
}

func subtitleFormat(codec string) string {
	switch codec {
	case "subrip", "srt":
		return "srt"
	case "webvtt", "vtt":
		return "vtt"
	case "ass", "ssa":
		return codec
	default:
		return ""
	}
}
