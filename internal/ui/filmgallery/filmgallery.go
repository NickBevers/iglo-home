// Package filmgallery draws the lists of Films and series and the page of a series.
package filmgallery

import (
	"image"
	"time"

	"github.com/NickBevers/iglo-home/internal/ui/browser"
	"github.com/NickBevers/iglo-home/internal/ui/gamescene"
	"github.com/NickBevers/iglo-home/internal/ui/hero"
	"github.com/NickBevers/iglo-home/internal/ui/text"
)

type Screen struct {
	fonts, bold *text.Fonts
	hero        hero.Type
	scene       gamescene.Follower
	stencil     gamescene.Stencil
	// Clock, Animated and Settings are what the screen around the page knows.
	Clock    func() time.Time
	Animated func() bool
	Settings bool

	colours  map[string]colours // by artwork key
	pictures map[string]kept    // the same, for the cards that were last drawn
	order    []string           // of pictures, oldest first
	bytes    int                // of pictures
	own      gamescene.Look     // of the focused artwork
	shown    shown
}

// New takes the stills from outside, so that the pages share them.
func New(stills *gamescene.Stills) (*Screen, error) {
	shared, err := hero.New()
	if err != nil {
		return nil, err
	}
	return &Screen{fonts: shared.Regular, bold: shared.Bold, hero: shared,
		scene: gamescene.Follower{Stage: gamescene.NewStage(stills)}, own: plainLook(),
		colours: make(map[string]colours), pictures: make(map[string]kept), Clock: time.Now, Animated: func() bool { return false }}, nil
}

// Draw replaces the whole screen. The page of a series draws itself.
func (s *Screen) Draw(dst *image.RGBA, page browser.Page, layout Layout, focus int) image.Rectangle {
	if layout.Series != nil {
		return layout.Series.Page.Draw(dst, page, layout, focus)
	}
	s.drawList(dst, page, layout, focus)
	return dst.Bounds()
}

// DrawContents shows another list in the place of the one on screen.
func (s *Screen) DrawContents(dst *image.RGBA, page browser.Page, layout Layout, focus int) []image.Rectangle {
	return []image.Rectangle{s.Draw(dst, page, layout, focus)}
}

// DrawFocus shows a move of the remote, also to and from the header.
func (s *Screen) DrawFocus(dst *image.RGBA, page browser.Page, layout Layout, previous, focus int) []image.Rectangle {
	if layout.Series != nil {
		return layout.Series.Page.Update(dst, page, layout, focus)
	}
	return s.drawListFocus(dst, page, layout, previous, focus)
}

// DrawArtwork is for lists. The page of a series takes its own artwork.
func (s *Screen) DrawArtwork(dst *image.RGBA, page browser.Page, layout Layout, focus int, key string) []image.Rectangle {
	if layout.Series != nil {
		return layout.Series.Page.Update(dst, page, layout, focus)
	}
	return s.drawListArtwork(dst, page, layout, focus, key)
}
