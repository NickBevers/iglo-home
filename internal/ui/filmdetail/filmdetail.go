// Package filmdetail draws the playback choices and artwork for one title.
package filmdetail

import (
	"image"
	"image/color"
	"image/draw"
	"time"

	"github.com/NickBevers/iglo-home/internal/input"
	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/artwork"
	"github.com/NickBevers/iglo-home/internal/ui/paint"
	"github.com/NickBevers/iglo-home/internal/ui/text"
	"github.com/NickBevers/iglo-home/internal/ui/topbar"
)

type State struct {
	Title, Breadcrumb, Metadata, Overview, Notice string
	Episode                                       bool
	Progress                                      float64
	Actions                                       []string
}

type Screen struct {
	fonts *text.Fonts
}

func New() (*Screen, error) {
	fonts, err := text.New()
	return &Screen{fonts: fonts}, err
}

func ArtworkSize(episode bool) image.Point {
	if episode {
		return image.Pt(theme.FilmDetailEpisodeWidth, theme.FilmDetailEpisodeHeight)
	}
	return image.Pt(theme.FilmDetailPosterWidth, theme.FilmDetailPosterHeight)
}

func Move(focus, count int, kind input.Kind) int {
	switch kind {
	case input.Left:
		if focus == 1 {
			return 0
		}
	case input.Right:
		if focus == 0 && count > 1 {
			return 1
		}
	case input.Down:
		if focus < 2 && count > 2 {
			return 2
		}
	case input.Up:
		if focus == 2 {
			return 0
		}
	}
	return focus
}

func (s *Screen) Draw(dst *image.RGBA, state State, focus int, poster, backdrop image.Image, now time.Time) image.Rectangle {
	paint.Fill(dst, dst.Bounds(), theme.Background)
	if backdrop != nil {
		band := image.Rect(0, 0, theme.Width, theme.FilmDetailBackdropHeight)
		artwork.FillClipped(dst, band, backdrop)
		for y := range band.Dy() {
			alpha := theme.FilmDetailBackdropShade + (255-theme.FilmDetailBackdropShade)*y/(band.Dy()-1)
			shade := color.RGBA{R: uint8(int(theme.Background.R) * alpha / 255), G: uint8(int(theme.Background.G) * alpha / 255),
				B: uint8(int(theme.Background.B) * alpha / 255), A: uint8(alpha)}
			row := image.Rect(band.Min.X, y, band.Max.X, y+1)
			draw.Draw(dst, row, image.NewUniform(shade), image.Point{}, draw.Over)
		}
	}
	topbar.DrawTime(dst, s.fonts, now)
	header := image.Rect(theme.Left, theme.SafeY, theme.Right-theme.ClockWidth, theme.HeaderBaseline+theme.HeaderSpacing)
	s.line(dst, header, theme.HeaderBaseline, theme.HeaderSize, theme.Secondary, "‹ "+state.Breadcrumb)

	s.DrawPoster(dst, state, poster)

	body, top := content(state)
	titleY := top + theme.FilmDetailTitleSize
	for i, line := range titleLines(s.fonts, body.Dx(), state.Title) {
		s.line(dst, body, titleY+i*theme.FilmDetailTitleLine, theme.FilmDetailTitleSize, theme.Text, line)
	}
	metadataY := s.actionTop(state) - theme.FilmDetailActionGap
	s.line(dst, body, metadataY, theme.MinText, theme.Secondary, state.Metadata)
	for i := range state.Actions {
		s.drawAction(dst, state, i, i == focus)
	}
	overviewY := s.actionBox(state, len(state.Actions)-1).Max.Y + theme.FilmDetailGap
	if state.Notice != "" {
		s.line(dst, body, overviewY, theme.FilmDetailTextSize, theme.Secondary, state.Notice)
		overviewY += theme.FilmDetailTextLine
	}
	lines := s.fonts.Wrap(theme.FilmDetailTextSize, body.Dx(), state.Overview)
	visible := max(0, (theme.Bottom-overviewY)/theme.FilmDetailTextLine+1)
	for i, line := range lines[:min(visible, len(lines))] {
		if i+1 == visible && visible < len(lines) {
			line += "…"
		}
		s.line(dst, body, overviewY+i*theme.FilmDetailTextLine, theme.FilmDetailTextSize, theme.Secondary, line)
	}
	return dst.Bounds()
}

func (s *Screen) DrawPoster(dst *image.RGBA, state State, poster image.Image) image.Rectangle {
	art := artRect(state.Episode)
	if poster == nil {
		paint.Outlined(dst, art, theme.RowRadius, 1, theme.DashboardTrack, theme.SelectedSurface)
		s.line(dst, art.Add(image.Pt(theme.FilmDetailActionInset, 0)), art.Min.Y+art.Dy()/2,
			theme.MinText, theme.Secondary, "No artwork")
	} else {
		artwork.FillClipped(dst, art, poster)
	}
	if state.Progress > 0 {
		bar := image.Rect(art.Min.X, art.Max.Y-theme.FilmProgressHeight, art.Max.X, art.Max.Y)
		paint.Fill(dst, bar, theme.DashboardTrack)
		bar.Max.X = bar.Min.X + int(float64(bar.Dx())*min(state.Progress, 1))
		paint.Fill(dst, bar, theme.Focus)
	}

	return art
}

func (s *Screen) DrawFocus(dst *image.RGBA, state State, before, focus int) []image.Rectangle {
	return []image.Rectangle{s.drawAction(dst, state, before, false), s.drawAction(dst, state, focus, true)}
}

func (s *Screen) DrawTime(dst *image.RGBA, now time.Time) image.Rectangle {
	return topbar.DrawTime(dst, s.fonts, now)
}

func artRect(episode bool) image.Rectangle {
	y := theme.FilmDetailTop
	if episode {
		y = theme.FilmDetailEpisodeTop
	}
	return image.Rectangle{Min: image.Pt(theme.Left, y), Max: image.Pt(theme.Left, y).Add(ArtworkSize(episode))}
}

func content(state State) (image.Rectangle, int) {
	art := artRect(state.Episode)
	top := art.Min.Y
	if !state.Episode {
		top += theme.FilmDetailGap * 2
	}
	return image.Rect(art.Max.X+theme.FilmDetailGap, theme.FilmDetailTop, theme.Right, theme.Bottom), top
}

func titleLines(fonts *text.Fonts, width int, title string) []string {
	lines := fonts.Wrap(theme.FilmDetailTitleSize, width, title)
	if len(lines) > 2 {
		lines[1] += "…"
		lines = lines[:2]
	}
	return lines
}

func (s *Screen) actionTop(state State) int {
	body, top := content(state)
	return top + max(1, len(titleLines(s.fonts, body.Dx(), state.Title)))*theme.FilmDetailTitleLine +
		theme.FilmDetailTextSize + theme.FilmDetailActionGap
}

func (s *Screen) actionBox(state State, index int) image.Rectangle {
	body, _ := content(state)
	x := body.Min.X + max(index, 0)%2*(theme.FilmDetailActionWidth+theme.FilmDetailActionGap)
	y := s.actionTop(state) + max(index, 0)/2*(theme.FilmDetailActionHeight+theme.FilmDetailActionGap)
	return image.Rect(x, y, x+theme.FilmDetailActionWidth, y+theme.FilmDetailActionHeight)
}

func (s *Screen) drawAction(dst *image.RGBA, state State, index int, focused bool) image.Rectangle {
	box := s.actionBox(state, index)
	border, fill, width := theme.DashboardTrack, theme.SelectedSurface, 1
	if focused {
		border, fill, width = theme.Focus, theme.FocusSurface, theme.FocusRing
	}
	paint.Outlined(dst, box, theme.RowRadius, width, border, fill)
	s.line(dst, box.Inset(theme.FilmDetailActionInset), box.Min.Y+(box.Dy()+theme.MinText)/2-2,
		theme.MinText, theme.Text, state.Actions[index])
	return box
}

func (s *Screen) line(dst *image.RGBA, area image.Rectangle, baseline, size int, ink color.RGBA, label string) {
	if s.fonts.Width(size, label) > area.Dx() {
		characters := []rune(label)
		for len(characters) > 0 && s.fonts.Width(size, string(characters)+"…") > area.Dx() {
			characters = characters[:len(characters)-1]
		}
		label = string(characters) + "…"
	}
	s.fonts.Draw(dst.SubImage(area).(*image.RGBA), image.Pt(area.Min.X, baseline), size, ink, label)
}
