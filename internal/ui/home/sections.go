package home

import (
	"fmt"

	"github.com/NickBevers/iglo-home/internal/theme"
)

// The destinations of the rail, in order.
const (
	Films = iota
	Music
	Games
	Settings
	SectionCount
)

// Section is one destination: its state and what it holds. A section with
// groups can be entered; the others only describe what is planned.
type Section struct {
	Label   string
	Status  string
	Ready   bool
	Launch  bool
	Summary string
	Planned []string
	Groups  []Group
}

// Enterable reports whether OK moves the focus into the section.
func (s Section) Enterable() bool {
	return len(s.Groups) > 0
}

// Group is a page of facts in a section.
type Group struct {
	Label string
	Facts []Fact
}

type Fact struct {
	Label string
	Value string
}

// Build is what this program knows about itself and its screen.
type Build struct {
	Version  string
	Output   string
	Platform string
	Go       string
	TV       bool
}

const plannedCaption = "Planned"

// Sections returns the destinations with their real state in this build.
func Sections(build Build) []Section {
	inputFacts := []Fact{
		{Label: "In this build", Value: "Keyboard in the web view"},
		{Label: "OK", Value: "Enter"},
		{Label: "Back", Value: "Backspace or Escape"},
		{Label: "Home", Value: "Home key"},
	}
	if build.TV {
		inputFacts[0].Value = "HDMI CEC and Linux input"
		inputFacts[1].Value = "OK or Enter"
		inputFacts[2].Value = "Back or Backspace"
	}
	return []Section{
		Films: {
			Label:   "Films and series",
			Status:  "Coming in phase 2",
			Summary: "Films and series will come from Jellyfin on Iglo-OS and play with mpv. To sign in, the TV shows a code and you approve it on your phone.",
			Planned: []string{
				"Continue watching and next up",
				"Recently added in each library",
				"Series, seasons and episodes",
				"Search",
			},
		},
		Music: {
			Label:   "Music",
			Status:  "Coming in phase 3",
			Summary: "Music will play on iglo-music-player, its own service. It keeps playing while the TV shows something else, and your phone can start it too.",
			Planned: []string{
				"Artists, albums, genres and playlists",
				"The queue, with shuffle and repeat",
				"Now playing, with the cover",
				"Search",
			},
		},
		Games: {
			Label:   "Games",
			Status:  "Coming in phase 4",
			Summary: "Games will stream from Wolf on Iglo-OS through Moonlight. When a game ends, the TV comes back here.",
			Planned: []string{
				"The apps that Wolf offers",
				"Streaming in HEVC, decoded by the Pi",
			},
		},
		Settings: {
			Label:  "Settings",
			Status: "Read only in this build",
			Ready:  true,
			Groups: []Group{
				{Label: "Build", Facts: []Fact{
					{Label: "Version", Value: build.Version},
					{Label: "Platform", Value: build.Platform},
					{Label: "Go", Value: build.Go},
				}},
				{Label: "Display", Facts: []Fact{
					{Label: "Output", Value: build.Output},
					{Label: "Menus drawn at", Value: fmt.Sprintf("%d × %d", theme.Width, theme.Height)},
					{Label: "Safe area", Value: fmt.Sprintf("%d percent of each edge", 100*theme.SafeX/theme.Width)},
					{Label: "Smallest text", Value: fmt.Sprintf("%d px", theme.MinText)},
				}},
				{Label: "Input", Facts: inputFacts},
				{Label: "Services", Facts: []Fact{
					{Label: "Jellyfin", Value: "Coming in phase 2"},
					{Label: "iglo-music-player", Value: "Coming in phase 3"},
					{Label: "Wolf and Moonlight", Value: "Coming in phase 4"},
				}},
			},
		},
	}
}
