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
)

type State struct {
	Title, Breadcrumb, Season, Metadata, Overview, Notice, ReturnHint string
	Episode                                                           bool
	Progress                                                          float64
	Actions                                                           []Action
}

type ActionKind uint8

const (
	Play ActionKind = iota
	Restart
	NextEpisode
)

type Action struct {
	Label string
	Kind  ActionKind
}

type Screen struct {
	fonts, bold *text.Fonts
}

func New() (*Screen, error) {
	fonts, err := text.New()
	if err != nil {
		return nil, err
	}
	bold, err := text.NewBold()
	if err != nil {
		return nil, err
	}
	return &Screen{fonts: fonts, bold: bold}, nil
}

func ArtworkSize(episode bool) image.Point {
	if episode {
		return image.Pt(theme.FilmDetailEpisodeWidth, theme.FilmDetailEpisodeHeight)
	}
	return image.Pt(theme.FilmDetailPosterWidth, theme.FilmDetailPosterHeight)
}

func Move(focus int, actions []Action, kind input.Kind) int {
	next := len(actions) - 1
	hasNext := next >= 0 && actions[next].Kind == NextEpisode
	switch kind {
	case input.Left:
		if focus == 1 && (!hasNext || focus != next) {
			return 0
		}
	case input.Right:
		if focus == 0 && len(actions) > 1 && (!hasNext || next != 1) {
			return 1
		}
	case input.Down:
		if hasNext && focus != next {
			return next
		}
	case input.Up:
		if hasNext && focus == next {
			return 0
		}
	}
	return focus
}

func (s *Screen) Draw(dst *image.RGBA, state State, focus int, poster, backdrop image.Image, now time.Time) image.Rectangle {
	paint.Fill(dst, dst.Bounds(), theme.Background)
	if state.Episode && backdrop == nil {
		backdrop = poster
	}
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
	clock := now.Format(theme.ClockFormat)
	timeAt := image.Pt(theme.SectionHeaderRight-s.bold.Width(theme.StatusSize, clock), s.bold.CenteredBaseline(theme.StatusSize, theme.SectionHeaderCenterY, clock))
	s.bold.Draw(dst, timeAt, theme.StatusSize, theme.Text, clock)
	s.drawBreadcrumb(dst, state)

	if state.Episode && poster == nil {
		poster = backdrop
	}
	art := s.DrawPoster(dst, state, poster)
	if state.ReturnHint != "" {
		caption := image.Rect(art.Min.X, art.Max.Y, art.Max.X, art.Max.Y+theme.FilmEpisodeCaptionGap+theme.MinText)
		line(s.fonts, dst, caption, art.Max.Y+theme.FilmEpisodeCaptionGap, theme.MinText, theme.Secondary, state.ReturnHint)
	}

	body, top := content(state)
	titleY, titleSize, titleLine := top+theme.FilmDetailTitleSize, theme.FilmDetailTitleSize, theme.FilmDetailTitleLine
	if state.Episode {
		titleY, titleSize, titleLine = top+theme.FilmEpisodeTitleOffset, theme.FilmEpisodeTitleSize, theme.FilmEpisodeTitleLine
		line(s.fonts, dst, body, top, theme.MinText, theme.Focus, state.Metadata)
	}
	for i, title := range titleLines(s.bold, titleSize, body.Dx(), state.Title) {
		line(s.bold, dst, body, titleY+i*titleLine, titleSize, theme.Text, title)
	}
	if !state.Episode {
		metadataY := s.actionTop(state) - theme.FilmDetailActionGap
		line(s.fonts, dst, body, metadataY, theme.MinText, theme.Secondary, state.Metadata)
	}
	for i := range state.Actions {
		s.drawAction(dst, state, i, i == focus)
	}
	gap, size, spacing := theme.FilmDetailGap, theme.FilmDetailTextSize, theme.FilmDetailTextLine
	if state.Episode {
		gap, size, spacing = theme.FilmEpisodeBodyGap, theme.FilmEpisodeSummarySize, theme.FilmEpisodeSummaryLine
	}
	overviewY := s.actionBox(state, len(state.Actions)-1).Max.Y + gap
	if state.Notice != "" {
		line(s.fonts, dst, body, overviewY, size, theme.Secondary, state.Notice)
		overviewY += spacing
	}
	lines := s.fonts.Wrap(size, body.Dx(), state.Overview)
	if !state.Episode && len(lines) > 0 {
		line(s.bold, dst, body, overviewY, theme.MinText, theme.Focus, "Synopsis")
		overviewY += spacing
	}
	visible := max(0, (theme.Bottom-overviewY)/spacing+1)
	for i, summary := range lines[:min(visible, len(lines))] {
		if i+1 == visible && visible < len(lines) {
			summary += "…"
		}
		line(s.fonts, dst, body, overviewY+i*spacing, size, theme.Text, summary)
	}
	return dst.Bounds()
}

func (s *Screen) DrawPoster(dst *image.RGBA, state State, poster image.Image) image.Rectangle {
	art := artRect(state.Episode)
	if poster == nil {
		paint.Outlined(dst, art, theme.RowRadius, 1, theme.DashboardTrack, theme.SelectedSurface)
		line(s.fonts, dst, art.Add(image.Pt(theme.FilmDetailActionInset, 0)), art.Min.Y+art.Dy()/2,
			theme.MinText, theme.Secondary, "No artwork")
	} else {
		DrawArtwork(dst, art, poster, theme.Background)
	}
	if state.Progress > 0 {
		bar := image.Rect(art.Min.X, art.Max.Y-theme.FilmProgressHeight, art.Max.X, art.Max.Y)
		paint.Fill(dst, bar, theme.DashboardTrack)
		bar.Max.X = bar.Min.X + int(float64(bar.Dx())*min(state.Progress, 1))
		paint.Fill(dst, bar, theme.Focus)
	}

	return art
}

// DrawArtwork fills a rounded artwork well shared by title and episode views.
func DrawArtwork(dst *image.RGBA, area image.Rectangle, art image.Image, surround color.RGBA) {
	radius := min(theme.RowRadius, area.Dx()/2, area.Dy()/2)
	if art == nil {
		paint.Outlined(dst, area, radius, theme.HintCapBorder, theme.DashboardBorder, theme.SelectedSurface)
		return
	}
	artwork.FillClipped(dst, area, art)
	for y := range radius {
		for x := range radius {
			dx, dy := radius-x-1, radius-y-1
			if dx*dx+dy*dy <= radius*radius {
				continue
			}
			dst.SetRGBA(area.Min.X+x, area.Min.Y+y, surround)
			dst.SetRGBA(area.Max.X-x-1, area.Min.Y+y, surround)
			dst.SetRGBA(area.Min.X+x, area.Max.Y-y-1, surround)
			dst.SetRGBA(area.Max.X-x-1, area.Max.Y-y-1, surround)
		}
	}
}

func (s *Screen) DrawFocus(dst *image.RGBA, state State, before, focus int) []image.Rectangle {
	return []image.Rectangle{s.drawAction(dst, state, before, false), s.drawAction(dst, state, focus, true)}
}

func (s *Screen) drawBreadcrumb(dst *image.RGBA, state State) {
	header := image.Rect(theme.Left, theme.SafeY, theme.SectionGearLeft-theme.SettingsGearGap, theme.HeaderBaseline+theme.HeaderSpacing)
	size := theme.StatusSize
	series := "‹ " + state.Breadcrumb
	if state.Season != "" {
		season := theme.Separator + state.Season
		header.Max.X -= s.bold.Width(size, season)
		series = fit(s.bold, size, header.Dx(), series)
		line(s.bold, dst, header, theme.HeaderBaseline, size, theme.Secondary, series)
		header.Min.X += s.bold.Width(size, series)
		header.Max.X += s.bold.Width(size, season)
		line(s.bold, dst, header, theme.HeaderBaseline, size, theme.Text, season)
		return
	}
	line(s.bold, dst, header, theme.HeaderBaseline, size, theme.Secondary, series)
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

func titleLines(fonts *text.Fonts, size, width int, title string) []string {
	lines := fonts.Wrap(size, width, title)
	if len(lines) > 2 {
		lines[1] += "…"
		lines = lines[:2]
	}
	return lines
}

func (s *Screen) actionTop(state State) int {
	body, top := content(state)
	if state.Episode {
		extra := max(0, len(titleLines(s.bold, theme.FilmEpisodeTitleSize, body.Dx(), state.Title))-1)
		return top + theme.FilmEpisodeActionsOffset + extra*theme.FilmEpisodeTitleLine
	}
	return top + max(1, len(titleLines(s.bold, theme.FilmDetailTitleSize, body.Dx(), state.Title)))*theme.FilmDetailTitleLine +
		theme.FilmDetailTextSize + theme.FilmDetailActionGap
}

func (s *Screen) actionBox(state State, index int) image.Rectangle {
	body, _ := content(state)
	width, height, gap := theme.FilmDetailActionWidth, theme.FilmDetailActionHeight, theme.FilmDetailActionGap
	if state.Episode {
		width, height, gap = theme.FilmEpisodeActionWidth, theme.FilmEpisodeActionHeight, theme.FilmEpisodeActionGap
	}
	x := body.Min.X + max(index, 0)%2*(width+gap)
	y := s.actionTop(state) + max(index, 0)/2*(height+gap)
	if state.Episode && index >= 0 && state.Actions[index].Kind == NextEpisode {
		x, y = body.Min.X, s.actionTop(state)+height+gap
		width, height = theme.FilmEpisodeNextWidth, theme.FilmEpisodeNextHeight
	}
	return image.Rect(x, y, x+width, y+height)
}

func (s *Screen) drawAction(dst *image.RGBA, state State, index int, focused bool) image.Rectangle {
	box := s.actionBox(state, index)
	DrawPlaybackAction(dst, s.bold, box, state.Actions[index], index == 0, focused)
	return box
}

func fit(fonts *text.Fonts, size, width int, label string) string {
	if fonts.Width(size, label) <= width {
		return label
	}
	characters := []rune(label)
	for len(characters) > 0 && fonts.Width(size, string(characters)+"…") > width {
		characters = characters[:len(characters)-1]
	}
	return string(characters) + "…"
}

func line(fonts *text.Fonts, dst *image.RGBA, area image.Rectangle, baseline, size int, ink color.RGBA, label string) {
	fonts.Draw(dst.SubImage(area).(*image.RGBA), image.Pt(area.Min.X, baseline), size, ink, fit(fonts, size, area.Dx(), label))
}
