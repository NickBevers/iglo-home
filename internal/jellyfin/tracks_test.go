package jellyfin

import (
	"strings"
	"testing"

	"github.com/NickBevers/iglo-home/internal/video"
)

func TestDutchOriginalOverridesEnglishDefaults(t *testing.T) {
	client, err := New("https://jellyfin.example", "device", "version")
	if err != nil {
		t.Fatal(err)
	}
	languages := video.Languages{Audio: video.English, Subtitles: video.English, StrictSubtitles: true, PreferOriginalDutch: true}
	streams := []mediaStream{
		{Index: 1, Type: "Audio", Language: "eng", IsDefault: true},
		{Index: 2, Type: "Audio", Language: "nl-BE", IsOriginal: true},
		{Index: 3, Type: "Subtitle", Language: "eng", IsDefault: true},
	}
	picks := selectTracks(streams, languages)
	if picks.audio == nil || picks.audio.Index != 2 || picks.subtitle != nil || !picks.disableSubtitles {
		t.Fatalf("expected original Dutch audio and subtitles off: %+v", picks)
	}
	streams = append(streams, mediaStream{Index: 4, Type: "Subtitle", Language: "nld", IsExternal: true, Codec: "subrip"})
	picks = selectTracks(streams, languages)
	tracks := client.directTracks("item", "source", picks)
	if tracks == nil || tracks.AudioOrder == nil || *tracks.AudioOrder != 1 ||
		!strings.HasSuffix(tracks.SelectSubtitle, "/Videos/item/source/Subtitles/4/Stream.srt") {
		t.Fatalf("expected the Dutch sidecar and second audio track: %+v", tracks)
	}
}
