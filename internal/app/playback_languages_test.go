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
			got, err := playbackLanguages(context.Background(), languageCatalog{keys: tc.keys}, "item", video.Languages{}, tc.configured)
			if err != nil || got != tc.want {
				t.Fatalf("languages = %+v, %v; want %+v", got, err, tc.want)
			}
		})
	}
}
