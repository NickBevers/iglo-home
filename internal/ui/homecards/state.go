package homecards

import (
	"image"

	"github.com/NickBevers/iglo-home/internal/input"
	"github.com/NickBevers/iglo-home/internal/ui/home"
)

// The section numbers of the home sections are also those of their buttons.
const (
	NowPlaying  = home.SectionCount
	FirstResume = NowPlaying + 1
)

type LibraryState uint8

const (
	NotConfigured LibraryState = iota
	Loading
	Connected
	Disconnected
	SignIn
)

type Resume struct {
	ID, Title string
	Detail    string // under the tile
	Meta      string // above the large title
	Left      string // under the large title
	Progress  float64
	Artwork   image.Image
}

type Music struct {
	Title, Artist string
	Paused        bool
}

type Content struct {
	Library LibraryState
	Resume  []Resume
	Music   Music
	// Service names the video provider in the card copy. Empty means
	// Jellyfin.
	Service string
	// Button is the button that had the focus last. Up leads back to it.
	Button int
}

// jellyfin reports whether the copy is Jellyfin's, which signs in with
// Quick Connect. Other providers pair the TV with a code.
func (c Content) jellyfin() bool { return c.Service == "" || c.Service == "Jellyfin" }

func (c Content) service() string {
	if c.Service == "" {
		return "Jellyfin"
	}
	return c.Service
}

func (c Content) shelfCount() int {
	if len(c.Resume) > 0 {
		return len(c.Resume)
	}
	switch c.Library {
	case Connected, Disconnected, SignIn:
		return 1
	}
	return 0
}

func (c Content) lastButton() int {
	if c.Music.Title != "" {
		return NowPlaying
	}
	return home.Settings
}

func (c Content) ClampFocus(focus int) int {
	switch {
	case focus == NowPlaying && c.Music.Title == "":
		return home.Music
	case focus >= FirstResume && c.shelfCount() == 0:
		return home.Films
	case focus >= FirstResume+c.shelfCount():
		return FirstResume + c.shelfCount() - 1
	}
	return focus
}

func (c Content) Move(focus int, key input.Kind) int {
	onTile := focus >= FirstResume
	switch key {
	case input.Up:
		if onTile {
			return c.ClampFocus(c.Button)
		}
	case input.Down:
		if !onTile && c.shelfCount() > 0 {
			return FirstResume
		}
	case input.Left:
		if onTile {
			return max(FirstResume, focus-1)
		}
		return max(home.Films, focus-1)
	case input.Right:
		if onTile {
			return min(FirstResume+c.shelfCount()-1, focus+1)
		}
		return min(c.lastButton(), focus+1)
	}
	return focus
}
