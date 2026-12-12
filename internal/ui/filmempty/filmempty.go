// Package filmempty draws the empty and unavailable cards in Films and series.
package filmempty

import (
	"image"
	"image/color"

	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/paint"
	"github.com/NickBevers/iglo-home/internal/ui/text"
)

type State struct {
	Heading, Title, Body, Status, Action string
	Search                               bool
}

type Screen struct {
	regular, bold *text.Fonts
}

func New(regular, bold *text.Fonts) Screen {
	return Screen{regular: regular, bold: bold}
}

func (s Screen) Draw(dst *image.RGBA, box image.Rectangle, state State, focused bool) {
	paint.Outlined(dst, box, theme.RowRadius, theme.HintCapBorder, theme.DashboardBorder, theme.SelectedSurface)
	center := (box.Min.Y + box.Max.Y) / 2
	inset := min(theme.FilmEmptyInset, box.Dy()/4)
	plate := image.Rect(box.Min.X+inset, center-theme.FilmEmptyIconPlate/2,
		box.Min.X+inset+theme.FilmEmptyIconPlate, center+theme.FilmEmptyIconPlate/2)
	paint.Rounded(dst, plate, theme.RowRadius, theme.FocusSurface)
	s.icon(dst, plate.Min.Add(plate.Size().Div(2)), state.Search)
	if state.Heading != "" {
		heading := image.Rect(box.Min.X, box.Min.Y-theme.FilmEmptyHeadingGap-theme.FilmLabelSize*2, box.Max.X, box.Min.Y)
		printLine(s.bold, dst, heading, box.Min.Y-theme.FilmEmptyHeadingGap, theme.FilmLabelSize, theme.Text, state.Heading)
	}
	content := image.Rect(plate.Max.X+theme.FilmEmptyTextGap, box.Min.Y, box.Max.X-inset, box.Max.Y)
	if state.Action != "" {
		button := image.Rect(content.Max.X-theme.FilmEmptyActionWidth, center-theme.FilmEmptyActionHeight/2,
			content.Max.X, center+theme.FilmEmptyActionHeight/2)
		border, fill, width := theme.DashboardBorder, theme.FocusSurface, theme.HintCapBorder
		if focused {
			border, width = theme.Focus, theme.FocusRing
		}
		paint.Outlined(dst, button, theme.RowRadius, width, border, fill)
		label := button.Inset(theme.FilmTileInset)
		label.Min.X += max(0, (label.Dx()-s.bold.Width(theme.MinText, state.Action))/2)
		printLine(s.bold, dst, label, s.bold.CenteredBaseline(theme.MinText, center, state.Action), theme.MinText, theme.Text, state.Action)
		content.Max.X = button.Min.X - theme.FilmEmptyTextGap
	} else if state.Status != "" {
		width := min(s.regular.Width(theme.MinText, state.Status), theme.FilmEmptyActionWidth)
		status := image.Rect(content.Max.X-width, box.Min.Y, content.Max.X, box.Max.Y)
		printLine(s.regular, dst, status, s.regular.CenteredBaseline(theme.MinText, center, state.Status), theme.MinText, theme.Secondary, state.Status)
		content.Max.X = status.Min.X - theme.FilmEmptyTextGap
	}
	titleY := s.bold.CenteredBaseline(theme.FilmLabelSize, center, state.Title)
	if state.Body != "" {
		titleY -= theme.FilmEmptyTextLine / 2
	}
	printLine(s.bold, dst, content, titleY, theme.FilmLabelSize, theme.Text, state.Title)
	printLine(s.regular, dst, content, titleY+theme.FilmEmptyTextLine, theme.MinText, theme.Secondary, state.Body)
}

func printLine(fonts *text.Fonts, dst *image.RGBA, area image.Rectangle, y, size int, ink color.RGBA, label string) {
	if label == "" || area.Empty() {
		return
	}
	if fonts.Width(size, label) > area.Dx() {
		chars := []rune(label)
		for len(chars) > 0 && fonts.Width(size, string(chars)+"…") > area.Dx() {
			chars = chars[:len(chars)-1]
		}
		label = string(chars) + "…"
	}
	fonts.Draw(dst.SubImage(area).(*image.RGBA), image.Pt(area.Min.X, y), size, ink, label)
}

func (s Screen) icon(dst *image.RGBA, center image.Point, search bool) {
	radius := theme.FilmEmptyIconSize / 2
	stroke := theme.FilmDetailIconStroke
	ink := theme.Focus
	if search {
		lens := image.Rect(center.X-radius, center.Y-radius, center.X+radius/2, center.Y+radius/2)
		paint.Outlined(dst, lens, lens.Dx()/2, stroke, theme.Secondary, theme.FocusSurface)
		paint.Stroke(dst, center, center.Add(image.Pt(radius, radius)), stroke, theme.Secondary)
		return
	}
	box := image.Rect(center.X-radius, center.Y-radius, center.X+radius, center.Y+radius)
	offset := image.Pt(-2*stroke, 2*stroke)
	paint.Outlined(dst, box.Add(offset).Inset(stroke), stroke, stroke, ink, theme.FocusSurface)
	paint.Outlined(dst, box, stroke, stroke, ink, theme.FocusSurface)
	for y := -radius / 2; y <= radius/2; y++ {
		width := radius - 2*max(y, -y)
		paint.Fill(dst, image.Rect(center.X-radius/3, center.Y+y, center.X-radius/3+width+1, center.Y+y+1), ink)
	}
}
