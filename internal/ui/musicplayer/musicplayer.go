// Package musicplayer draws the TV version of Iglo Music's Now Playing screen.
package musicplayer

import (
	"image"
	"image/color"
	"image/draw"

	"github.com/NickBevers/iglo-home/internal/input"
	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/paint"
	"github.com/NickBevers/iglo-home/internal/ui/text"
)

const (
	NowPlaying = iota
	Queue
	Library
	Previous
	Toggle
	Next
	Stop
)

var labels = [...]string{"Now playing", "Queue", "Library", "Previous", "Play", "Next", "Stop"}

type State struct {
	Title, Artist, Album string
	Position, Duration   string
	Progress             int
	Playing, Connected   bool
	Upcoming, Notice     string
}

type Screen struct{ fonts *text.Fonts }

func New() (*Screen, error) {
	fonts, err := text.New()
	if err != nil {
		return nil, err
	}
	return &Screen{fonts}, nil
}

// Move changes focus across the tabs or the transport controls.
func Move(focus, count int, key input.Kind) int {
	switch key {
	case input.Left:
		if focus != NowPlaying && focus != Previous {
			return focus - 1
		}
	case input.Right:
		if focus != Library && focus+1 < count {
			return focus + 1
		}
	case input.Up:
		if focus >= Previous {
			return NowPlaying
		}
	case input.Down:
		if focus <= Library && count > Toggle {
			return Toggle
		}
	}
	return focus
}

func (s *Screen) Draw(dst *image.RGBA, state State, focus int, cover image.Image) image.Rectangle {
	paint.Fill(dst, dst.Bounds(), theme.MusicBackground)
	s.fonts.Draw(dst, image.Pt(theme.Left, theme.HeaderBaseline), theme.HeaderSize, theme.MusicText, "Iglo Music")
	s.drawConnection(dst, state.Connected)
	for entry := NowPlaying; entry <= Library; entry++ {
		s.drawEntry(dst, state, entry, focus)
	}
	s.DrawCover(dst, cover)
	s.drawTrack(dst, state)
	s.drawProgress(dst, state)
	if state.Title != "" {
		for entry := Previous; entry <= Stop; entry++ {
			s.drawEntry(dst, state, entry, focus)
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
	if before.Notice != state.Notice || before.Upcoming != state.Upcoming {
		damage = append(damage, s.drawFooter(dst, state))
	}
	return damage
}

func (s *Screen) DrawCover(dst *image.RGBA, cover image.Image) image.Rectangle {
	box := image.Rect(theme.Left, theme.MusicCoverTop, theme.Left+theme.MusicCoverSize, theme.MusicCoverTop+theme.MusicCoverSize)
	paint.Fill(dst, box, theme.MusicBackground)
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
	paint.Fill(dst, area, theme.MusicBackground)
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
	if limit := area.Dx(); s.fonts.Width(size, label) > limit {
		runes := []rune(label)
		for len(runes) > 0 && s.fonts.Width(size, string(runes)+"…") > limit {
			runes = runes[:len(runes)-1]
		}
		label = string(runes) + "…"
	}
	s.fonts.Draw(clipped, image.Pt(x, baseline), size, ink, label)
}

func (s *Screen) drawProgress(dst *image.RGBA, state State) image.Rectangle {
	area := image.Rect(theme.MusicPanelLeft, theme.MusicProgressY, theme.Right, theme.MusicControlsY)
	paint.Fill(dst, area, theme.MusicBackground)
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
	paint.Fill(dst, area, theme.MusicBackground)
	label, ink := "Player unavailable", theme.MusicMuted
	if connected {
		label, ink = "Connected", theme.MusicMint
	}
	s.fonts.Draw(dst, image.Pt(theme.SectionMetadataRight-s.fonts.Width(theme.MinText, label), s.fonts.CenteredBaseline(theme.MinText, theme.SectionHeaderCenterY, label)), theme.MinText, ink, label)
	return area
}

func (s *Screen) drawFooter(dst *image.RGBA, state State) image.Rectangle {
	area := image.Rect(theme.MusicPanelLeft, theme.MusicNoticeY-theme.MusicMetaSize, theme.Right, theme.Bottom)
	paint.Fill(dst, area, theme.MusicBackground)
	label := state.Notice
	if label == "" && state.Upcoming != "" {
		label = "Up next  ·  " + state.Upcoming
	}
	s.drawLine(dst, theme.MusicNoticeY, theme.MinText, theme.MusicMuted, label)
	return area
}

func (s *Screen) drawEntry(dst *image.RGBA, state State, entry, focus int) image.Rectangle {
	label := labels[entry]
	fill, ink := theme.MusicSurface, theme.MusicText
	if entry == NowPlaying || entry == Toggle {
		fill, ink = theme.MusicMint, theme.MusicOnMint
	}
	if entry <= Library {
		width := (theme.MusicTabsWidth - 2*theme.MusicTabGap) / 3
		x := theme.Left + entry*(width+theme.MusicTabGap)
		box := image.Rect(x, theme.MusicTabsTop, x+width, theme.MusicTabsTop+theme.MusicTabHeight)
		button(dst, box, theme.RowRadius, entry == focus, fill)
		s.center(dst, box, box.Min.Y+theme.MusicTabHeight/2+theme.MinText/3, ink, label)
		return box
	}
	x := theme.MusicPanelLeft + (entry-Previous)*(theme.MusicControlSize+theme.MusicControlGap)
	box := image.Rect(x, theme.MusicControlsY, x+theme.MusicControlSize, theme.MusicControlsY+theme.MusicControlSize)
	damage := image.Rect(box.Min.X, box.Min.Y, box.Max.X, theme.MusicControlLabelY+theme.MinText/2)
	paint.Fill(dst, damage, theme.MusicBackground)
	button(dst, box, theme.MusicControlSize/2, entry == focus, fill)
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

func button(dst *image.RGBA, box image.Rectangle, radius int, focused bool, fill color.RGBA) {
	paint.Fill(dst, box, theme.MusicBackground)
	if focused {
		paint.Outlined(dst, box, radius, theme.FocusRing, theme.MusicText, fill)
	} else {
		paint.Rounded(dst, box, radius, fill)
	}
}
