package video

import (
	"strings"

	"golang.org/x/text/language"
)

const (
	English  = "eng,en"
	Japanese = "jpn,ja"
	Dutch    = "nld,dut,nl"
)

type Languages struct {
	Audio     string
	Subtitles string
	// PreferOriginalDutch uses the source's default audio language when it is Dutch.
	PreferOriginalDutch bool
	DutchTrackDefaults  TrackDefaults
	// StrictSubtitles leaves subtitles off when no preferred language is available.
	StrictSubtitles bool
}

func (l Languages) ForOriginal(tag string) Languages {
	if l.PreferOriginalDutch && MatchesLanguage(tag, Dutch) {
		l.Audio, l.Subtitles, l.StrictSubtitles = Dutch, Dutch, true
		l = l.DutchTrackDefaults.Apply(l)
	}
	return l
}

// MatchesLanguage compares languages across two and three letter codes and
// regional variants. A regional preference also accepts a generic track.
func MatchesLanguage(tag, preferences string) bool {
	actual, err := language.Parse(strings.TrimSpace(tag))
	if err != nil || actual == language.Und {
		return false
	}
	base, _, _ := actual.Raw()
	if base.String() == "und" {
		return false
	}
	for _, preference := range strings.Split(preferences, ",") {
		want, err := language.Parse(strings.TrimSpace(preference))
		if err != nil || want == language.Und {
			continue
		}
		wantBase, _, _ := want.Raw()
		if base == wantBase {
			return true
		}
	}
	return false
}
