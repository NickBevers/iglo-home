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

func (p *playbackDefaults) save(category video.PlaybackCategory, next video.TrackDefaults) error {
	if p == nil || next == p.values[category] {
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
		page[i] = playbackCategory(category, p.value(category))
	}
	return page
}

func playbackCategory(category video.PlaybackCategory, configured video.TrackDefaults) playbackdefaults.Category {
	builtin := category.Defaults()
	return playbackdefaults.Category{Label: category.Label(), Audio: defaultLabel(configured.Audio, builtin.Audio), Subtitles: defaultLabel(configured.Subtitles, builtin.Subtitles)}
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
