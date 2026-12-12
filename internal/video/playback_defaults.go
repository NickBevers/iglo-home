package video

import "strings"

type PlaybackCategory string

const (
	AnimePlayback  PlaybackCategory = "anime"
	MoviesPlayback PlaybackCategory = "movies"
	SeriesPlayback PlaybackCategory = "series"
	DutchPlayback  PlaybackCategory = "dutch"
)

func PlaybackCategories() [4]PlaybackCategory {
	return [4]PlaybackCategory{AnimePlayback, MoviesPlayback, SeriesPlayback, DutchPlayback}
}

func (c PlaybackCategory) Label() string {
	switch c {
	case AnimePlayback:
		return "Anime"
	case MoviesPlayback:
		return "Movies"
	case SeriesPlayback:
		return "Series"
	case DutchPlayback:
		return "Dutch titles"
	}
	return ""
}

type TrackDefaults struct {
	Audio     string `json:"audio,omitempty"`
	Subtitles string `json:"subtitles,omitempty"`
}

const SourceAudio = "source"

func (c PlaybackCategory) Defaults() TrackDefaults {
	switch c {
	case AnimePlayback:
		return TrackDefaults{Audio: Japanese, Subtitles: English}
	case DutchPlayback:
		return TrackDefaults{Audio: Dutch, Subtitles: Dutch}
	default:
		return TrackDefaults{Audio: English, Subtitles: English}
	}
}

// Apply keeps the background configuration for any field set to Use default.
func (d TrackDefaults) Apply(l Languages) Languages {
	if d.Audio == SourceAudio {
		l.Audio = ""
	} else if d.Audio != "" {
		l.Audio = d.Audio
	}
	if d.Subtitles != "" {
		l.Subtitles = d.Subtitles
		l.StrictSubtitles = true
	}
	return l
}

func CategoryForPlayback(kind Kind, keys []string) PlaybackCategory {
	for _, key := range keys {
		switch strings.ToLower(strings.TrimSpace(key)) {
		case "anime", "anime movies", "anime films", "anime series":
			return AnimePlayback
		case "dutch", "nederlands", "dutch movies", "dutch series":
			return DutchPlayback
		}
	}
	if kind == Episode || kind == Series || kind == Season {
		return SeriesPlayback
	}
	return MoviesPlayback
}
