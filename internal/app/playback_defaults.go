package app

import (
	"encoding/json"
	"errors"
	"os"
	"slices"

	"github.com/NickBevers/iglo-home/internal/ui/settings/playbackdefaults"
	"github.com/NickBevers/iglo-home/internal/video"
)

type playbackDefaults struct {
	path   string
	values map[video.PlaybackCategory]video.TrackDefaults
}

var audioDefaults = []string{"", video.English, video.Japanese, video.Dutch, "fra,fr", "deu,de", "spa,es", video.SourceAudio}
var subtitleDefaults = []string{"", video.English, video.Japanese, video.Dutch, "fra,fr", "deu,de", "spa,es", "off"}

func readPlaybackDefaults(path string) (*playbackDefaults, error) {
	p := &playbackDefaults{path: path, values: make(map[video.PlaybackCategory]video.TrackDefaults)}
	if path == "" {
		return p, nil
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return p, nil
	}
	if err != nil {
		return p, err
	}
	var saved map[video.PlaybackCategory]video.TrackDefaults
	if err := json.Unmarshal(data, &saved); err != nil {
		return p, err
	}
	for category, values := range saved {
		if category.Label() == "" || !slices.Contains(audioDefaults, values.Audio) || !slices.Contains(subtitleDefaults, values.Subtitles) {
			return p, errors.New("invalid playback defaults")
		}
	}
	p.values = saved
	return p, nil
}

func (p *playbackDefaults) change(category video.PlaybackCategory, subtitle bool, step int) error {
	if p == nil {
		return nil
	}
	current := p.values[category]
	next := current
	if subtitle {
		next.Subtitles = cycleDefault(subtitleDefaults, current.Subtitles, step)
	} else {
		next.Audio = cycleDefault(audioDefaults, current.Audio, step)
	}
	if next == current {
		return nil
	}
	values := make(map[video.PlaybackCategory]video.TrackDefaults, len(p.values)+1)
	for key, value := range p.values {
		values[key] = value
	}
	if next == (video.TrackDefaults{}) {
		delete(values, category)
	} else {
		values[category] = next
	}
	if p.path != "" {
		body, err := json.Marshal(values)
		if err != nil {
			return err
		}
		if err := writePreference(p.path, string(body)); err != nil {
			return err
		}
	}
	p.values = values
	return nil
}

func cycleDefault(choices []string, value string, step int) string {
	index := max(0, slices.Index(choices, value))
	return choices[(index+step+len(choices))%len(choices)]
}

func (p *playbackDefaults) value(category video.PlaybackCategory) video.TrackDefaults {
	if p == nil {
		return video.TrackDefaults{}
	}
	return p.values[category]
}

func (p *playbackDefaults) screen() playbackdefaults.Categories {
	var page playbackdefaults.Categories
	for i, category := range video.PlaybackCategories() {
		configured, builtin := p.value(category), category.Defaults()
		page[i] = playbackdefaults.Category{Label: category.Label(), Audio: defaultLabel(configured.Audio, builtin.Audio), Subtitles: defaultLabel(configured.Subtitles, builtin.Subtitles)}
	}
	return page
}

func defaultLabel(choice, fallback string) string {
	switch choice {
	case "":
		if fallback == "" {
			return "Use default"
		}
		return "Default (" + defaultLabel(fallback, "") + ")"
	case video.English:
		return "English"
	case video.Japanese:
		return "Japanese"
	case video.Dutch:
		return "Dutch"
	case "fra,fr":
		return "French"
	case "deu,de":
		return "German"
	case "spa,es":
		return "Spanish"
	case video.SourceAudio:
		return "Source default"
	case "off":
		return "Off"
	}
	return choice
}
