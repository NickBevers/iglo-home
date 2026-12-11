package homecards

import (
	"image"

	"github.com/NickBevers/iglo-home/internal/input"
	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/home"
)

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
	ID, Title, Detail string
	Progress          float64
	Artwork           image.Image
}

type Music struct {
	Title, Artist string
	Paused        bool
	Artwork       image.Image
}

type Content struct {
	Library LibraryState
	Resume  []Resume
	Music   Music
	// Service names the video provider in the card copy. Empty means
	// Jellyfin.
	Service string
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
	lastTile := FirstResume + c.shelfCount() - 1
	switch key {
	case input.Up:
		switch {
		case focus == home.Settings:
			return focus
		case focus == NowPlaying:
			return home.Music
		case focus >= FirstResume:
			if c.Music.Title != "" {
				return NowPlaying
			}
			return min(home.Games, (focus-FirstResume+1)*home.Settings/theme.DashboardTiles)
		default:
			return home.Settings
		}
	case input.Down:
		switch {
		case focus == home.Settings:
			return home.Games
		case focus == NowPlaying && lastTile >= FirstResume:
			return FirstResume
		case focus < home.Settings && c.Music.Title != "":
			return NowPlaying
		case focus < home.Settings && lastTile >= FirstResume:
			return min(lastTile, FirstResume+focus*theme.DashboardTiles/home.Settings)
		}
	case input.Left:
		if focus < home.Settings {
			return max(home.Films, focus-1)
		}
		if focus >= FirstResume {
			return max(FirstResume, focus-1)
		}
	case input.Right:
		if focus < home.Settings {
			return min(home.Games, focus+1)
		}
		if focus >= FirstResume {
			return min(lastTile, focus+1)
		}
	}
	return focus
}
