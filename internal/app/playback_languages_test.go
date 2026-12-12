package app

import (
	"context"
	"testing"

	"github.com/NickBevers/iglo-home/internal/video"
)

type languageCatalog struct {
	video.Catalog
	keys []string
}

func (c languageCatalog) LibraryKeys(context.Context, string) ([]string, error) {
	return c.keys, nil
}

func TestCategoryPlaybackLanguages(t *testing.T) {
	for _, tc := range []struct {
		name       string
		keys       []string
		configured map[string]video.Languages
		want       video.Languages
	}{
		{"anime films", []string{"Anime Movies"}, nil, video.Languages{Audio: video.Japanese, Subtitles: video.English, StrictSubtitles: true}},
		{"series", []string{"Series"}, nil, video.Languages{Audio: video.English, Subtitles: video.English, PreferOriginalDutch: true, StrictSubtitles: true}},
		{"Dutch library", []string{"Nederlands"}, nil, video.Languages{Audio: video.Dutch, Subtitles: video.Dutch, StrictSubtitles: true}},
		{"configured library", []string{"Anime", "library123"}, map[string]video.Languages{"library123": {Audio: "fra", Subtitles: "off"}}, video.Languages{Audio: "fra", Subtitles: "off", StrictSubtitles: true}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := (&films{}).resolvePlaybackLanguages(context.Background(), languageCatalog{keys: tc.keys}, video.Item{ID: "item"}, video.Languages{}, tc.configured)
			if err != nil || got != tc.want {
				t.Fatalf("languages = %+v, %v; want %+v", got, err, tc.want)
			}
		})
	}
}

func TestPlaybackDefaultsSeparateFilmAndEpisodeOverrides(t *testing.T) {
	f := films{playbackDefaults: &playbackDefaults{values: map[video.PlaybackCategory]video.TrackDefaults{
		video.SeriesPlayback: {Audio: video.Japanese},
		video.DutchPlayback:  {Subtitles: "off"},
	}}}
	for _, tc := range []struct {
		kind                       video.Kind
		original, audio, subtitles string
	}{
		{video.Film, "eng", video.English, video.English},
		{video.Episode, "eng", video.Japanese, video.English},
		{video.Episode, "nld", video.Dutch, "off"},
	} {
		got, err := f.resolvePlaybackLanguages(t.Context(), languageCatalog{}, video.Item{Kind: tc.kind}, video.Languages{}, nil)
		if err != nil {
			t.Fatal(err)
		}
		got = got.ForOriginal(tc.original)
		if got.Audio != tc.audio || got.Subtitles != tc.subtitles {
			t.Fatalf("%s/%s got %+v", tc.kind, tc.original, got)
		}
	}
}
