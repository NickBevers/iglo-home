// Package musicplayer draws the TV version of Iglo Music's Now Playing screen.
package musicplayer

import (
	"image"
	"image/color"
	"image/draw"

	"github.com/NickBevers/iglo-home/internal/input"
	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/musicplayer/backdrop"
	"github.com/NickBevers/iglo-home/internal/ui/paint"
	"github.com/NickBevers/iglo-home/internal/ui/text"
)

const (
	Queue = iota
	Library
	Previous
	Toggle
	Next
	Stop
	Video
)

var labels = [...]string{"Queue", "Library", "Previous", "Play", "Next", "Stop", "Video"}

type State struct {
	Title, Artist, Album string
	Position, Duration   string
	Progress             int
	Playing, Connected   bool
	VideoAvailable       bool
	Upcoming, Notice     string
}

type Screen struct {
	fonts        *text.Fonts
	scene        *backdrop.Scene
	showBackdrop bool
}

func New() (*Screen, error) {
	fonts, err := text.New()
	if err != nil {
		return nil, err
	}
	return &Screen{fonts: fonts}, nil
}

// Move changes focus between transport controls and the shortcuts below them.
func Move(focus, count int, key input.Kind) int {
	switch key {
	case input.Left:
		if focus != Queue && focus != Previous {
			return focus - 1
		}
	case input.Right:
		if focus != Library && focus+1 < count {
			return focus + 1
		}
	case input.Down:
		if focus >= Previous {
			return Queue
		}
	case input.Up:
		if focus <= Library && count > Toggle {
			return Toggle
		}
	}
	return focus
}

func (s *Screen) SetBackdrop(enabled bool) error {
	if enabled && s.scene == nil {
		scene, err := backdrop.New()
		if err != nil {
			return err
		}
		s.scene = scene
	}
	s.showBackdrop = enabled
	return nil
}

func (s *Screen) AdvanceBackdrop() bool {
	return s.showBackdrop && s.scene.Advance(theme.MusicBackdropFrame)
}

func (s *Screen) fill(dst *image.RGBA, area image.Rectangle) {
	if s.showBackdrop {
		s.scene.Draw(dst, area)
	} else {
		paint.Fill(dst, area, theme.MusicBackground)
	}
}

func (s *Screen) Draw(dst *image.RGBA, state State, focus int, cover image.Image) image.Rectangle {
	s.fill(dst, dst.Bounds())
	s.fonts.Draw(dst, image.Pt(theme.Left, theme.HeaderBaseline), theme.HeaderSize, theme.MusicText, "Iglo Music"+theme.Separator+"Now playing")
	s.drawConnection(dst, state.Connected)
	for entry := Queue; entry <= Library; entry++ {
		s.drawEntry(dst, state, entry, focus)
	}
	s.DrawCover(dst, cover)
	s.drawTrack(dst, state)
	s.drawProgress(dst, state)
	if state.Title != "" {
		for entry := Previous; entry <= Stop; entry++ {
			s.drawEntry(dst, state, entry, focus)
		}
		if state.VideoAvailable {
			s.drawEntry(dst, state, Video, focus)
		}
	}
	s.drawFooter(dst, state)
	return dst.Bounds()
}

func (s *Screen) DrawFocus(dst *image.RGBA, state State, previous, focus int) []image.Rectangle {
	return []image.Rectangle{s.drawEntry(dst, state, previous, focus), s.drawEntry(dst, state, focus, focus)}
}

func (s *Screen) DrawChanges(dst *image.RGBA, before, state State, focus int) []image.Rectangle {
	var damage []image.Rectangle
	if before.Connected != state.Connected {
		damage = append(damage, s.drawConnection(dst, state.Connected))
	}
	if before.Title != state.Title || before.Artist != state.Artist || before.Album != state.Album {
		damage = append(damage, s.drawTrack(dst, state))
	}
	if before.Progress != state.Progress || before.Position != state.Position || before.Duration != state.Duration {
		damage = append(damage, s.drawProgress(dst, state))
	}
	if before.Playing != state.Playing && state.Title != "" {
		damage = append(damage, s.drawEntry(dst, state, Toggle, focus))
	}
	if before.Upcoming != state.Upcoming {
		damage = append(damage, s.drawEntry(dst, state, Queue, focus))
	}
	if before.Notice != state.Notice {
		damage = append(damage, s.drawFooter(dst, state))
	}
	return damage
}

func (s *Screen) DrawCover(dst *image.RGBA, cover image.Image) image.Rectangle {
	box := image.Rect(theme.Left, theme.MusicCoverTop, theme.Left+theme.MusicCoverSize, theme.MusicCoverTop+theme.MusicCoverSize)
	s.fill(dst, box)
	paint.Rounded(dst, box, theme.RowRadius, theme.MusicSurface)
	if cover != nil {
		at := box.Min.Add(box.Size().Sub(cover.Bounds().Size()).Div(2))
		draw.Draw(dst, image.Rectangle{Min: at, Max: at.Add(cover.Bounds().Size())}.Intersect(box), cover, cover.Bounds().Min, draw.Src)
		return box
	}
	center := box.Min.Add(box.Size().Div(2))
	radius := theme.MusicControlSize
	paint.Outlined(dst, image.Rectangle{Min: center.Sub(image.Pt(radius, radius)), Max: center.Add(image.Pt(radius, radius))}, radius, theme.FocusRing, theme.MusicRangeTrack, theme.MusicRaised)
	radius = theme.MusicIconSize
	paint.Rounded(dst, image.Rectangle{Min: center.Sub(image.Pt(radius, radius)), Max: center.Add(image.Pt(radius, radius))}, radius, theme.MusicMint)
	return box
}

func (s *Screen) drawTrack(dst *image.RGBA, state State) image.Rectangle {
	area := image.Rect(theme.MusicPanelLeft, theme.MusicCoverTop, theme.Right, theme.MusicProgressY)
	s.fill(dst, area)
	title := state.Title
	if title == "" {
		title = "Nothing playing"
	}
	s.drawLine(dst, theme.MusicTitleTop, theme.MusicTitleSize, theme.MusicText, title)
	s.drawLine(dst, theme.MusicArtistY, theme.MusicMetaSize, theme.MusicText, state.Artist)
	s.drawLine(dst, theme.MusicAlbumY, theme.MinText, theme.MusicMuted, state.Album)
	return area
}

func (s *Screen) drawLine(dst *image.RGBA, baseline, size int, ink color.RGBA, label string) {
	x := theme.MusicPanelLeft
	area := image.Rect(x, baseline-size, theme.Right, baseline+size/3)
	clipped := dst.SubImage(area).(*image.RGBA)
	s.fonts.Draw(clipped, image.Pt(x, baseline), size, ink, s.fit(label, size, area.Dx()))
}

func (s *Screen) fit(label string, size, limit int) string {
	if s.fonts.Width(size, label) > limit {
		runes := []rune(label)
		for len(runes) > 0 && s.fonts.Width(size, string(runes)+"…") > limit {
			runes = runes[:len(runes)-1]
		}
		label = string(runes) + "…"
	}
	return label
}

func (s *Screen) drawProgress(dst *image.RGBA, state State) image.Rectangle {
	area := image.Rect(theme.MusicPanelLeft, theme.MusicProgressY, theme.Right, theme.MusicControlsY)
	s.fill(dst, area)
	if state.Title == "" {
		return area
	}
	bar := image.Rect(area.Min.X, area.Min.Y, area.Max.X, area.Min.Y+theme.MusicProgressH)
	paint.Rounded(dst, bar, theme.MusicProgressH/2, theme.MusicRangeTrack)
	bar.Max.X = bar.Min.X + bar.Dx()*state.Progress/1000
	paint.Rounded(dst, bar, theme.MusicProgressH/2, theme.MusicMint)
	s.fonts.Draw(dst, image.Pt(area.Min.X, theme.MusicTimeY), theme.MinText, theme.MusicMuted, state.Position)
	s.fonts.Draw(dst, image.Pt(area.Max.X-s.fonts.Width(theme.MinText, state.Duration), theme.MusicTimeY), theme.MinText, theme.MusicMuted, state.Duration)
	return area
}

func (s *Screen) drawConnection(dst *image.RGBA, connected bool) image.Rectangle {
	area := image.Rect(theme.SectionMetadataRight-theme.ClockWidth, theme.SafeY, theme.SectionMetadataRight, theme.HeaderBaseline+theme.HeaderSpacing)
	s.fill(dst, area)
	label, ink := "Player unavailable", theme.MusicMuted
	if connected {
		label, ink = "Connected", theme.MusicMint
	}
	s.fonts.Draw(dst, image.Pt(theme.SectionMetadataRight-s.fonts.Width(theme.MinText, label), s.fonts.CenteredBaseline(theme.MinText, theme.SectionHeaderCenterY, label)), theme.MinText, ink, label)
	return area
}

func (s *Screen) drawFooter(dst *image.RGBA, state State) image.Rectangle {
	area := image.Rect(theme.MusicPanelLeft, theme.MusicNoticeY-theme.MusicMetaSize, theme.Right, theme.Bottom)
	s.fill(dst, area)
	s.drawLine(dst, theme.MusicNoticeY, theme.MinText, theme.MusicMuted, state.Notice)
	return area
}

func (s *Screen) drawEntry(dst *image.RGBA, state State, entry, focus int) image.Rectangle {
	label := labels[entry]
	fill, ink := theme.MusicSurface, theme.MusicText
	if entry == Toggle {
		fill, ink = theme.MusicMint, theme.MusicOnMint
	}
	if entry <= Library {
		x := theme.Right - theme.MusicLibraryWidth
		box := image.Rect(x, theme.MusicShortcutTop, theme.Right, theme.MusicShortcutTop+theme.MusicShortcutHeight)
		if entry == Queue {
			box.Min.X, box.Max.X = theme.MusicPanelLeft, x-theme.MusicBrowseGap
		}
		s.button(dst, box, box.Dy()/2, entry == focus, fill)
		mid := box.Min.Y + box.Dy()/2
		if entry == Library {
			s.center(dst, box, s.fonts.CenteredBaseline(theme.MinText, mid, label), ink, label)
		} else {
			x = box.Min.X + theme.MusicControlGap
			for i := -1; i <= 1; i++ {
				y := mid + i*theme.MusicProgressH
				paint.Rounded(dst, image.Rect(x, y, x+theme.MusicIconSize, y+theme.MusicQueueStroke), theme.MusicQueueStroke/2, theme.MusicMint)
			}
			x += theme.MusicIconSize + theme.MusicBrowseGap
			s.fonts.Draw(dst, image.Pt(x, s.fonts.CenteredBaseline(theme.MinText, mid, label)), theme.MinText, theme.MusicText, label)
			if state.Upcoming != "" {
				x += s.fonts.Width(theme.MinText, label) + theme.MusicControlGap
				text := "Up next" + theme.Separator + state.Upcoming
				limit := box.Max.X - theme.MusicControlGap - x
				s.fonts.Draw(dst, image.Pt(x, s.fonts.CenteredBaseline(theme.MinText, mid, text)), theme.MinText, theme.MusicMuted, s.fit(text, theme.MinText, limit))
			}
		}
		return box
	}
	x := theme.MusicPanelLeft + (entry-Previous)*(theme.MusicControlSize+theme.MusicControlGap)
	box := image.Rect(x, theme.MusicControlsY, x+theme.MusicControlSize, theme.MusicControlsY+theme.MusicControlSize)
	damage := image.Rect(box.Min.X, box.Min.Y, box.Max.X, theme.MusicControlLabelY+theme.MinText/2)
	s.fill(dst, damage)
	s.button(dst, box, theme.MusicControlSize/2, entry == focus, fill)
	icon(dst, box.Min.Add(box.Size().Div(2)), entry, state.Playing, ink)
	if entry == Toggle && state.Playing {
		label = "Pause"
	}
	s.center(dst, box, theme.MusicControlLabelY, theme.MusicText, label)
	return damage
}

func (s *Screen) center(dst *image.RGBA, box image.Rectangle, baseline int, ink color.RGBA, label string) {
	x := (box.Min.X + box.Max.X - s.fonts.Width(theme.MinText, label)) / 2
	s.fonts.Draw(dst, image.Pt(x, baseline), theme.MinText, ink, label)
}

func (s *Screen) button(dst *image.RGBA, box image.Rectangle, radius int, focused bool, fill color.RGBA) {
	s.fill(dst, box)
	if focused {
		paint.Outlined(dst, box, radius, theme.FocusRing, theme.MusicText, fill)
	} else {
		paint.Rounded(dst, box, radius, fill)
	}
}
