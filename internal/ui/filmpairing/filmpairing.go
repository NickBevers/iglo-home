// Package filmpairing draws the Films and series sign-in screen.
package filmpairing

import (
	"image"
	"image/color"

	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/paint"
	"github.com/NickBevers/iglo-home/internal/ui/text"
)

type State struct {
	Title, Address, CodeLabel, Code, Instructions string
}

type Screen struct {
	regular, bold *text.Fonts
}

func New() (*Screen, error) {
	regular, err := text.New()
	if err != nil {
		return nil, err
	}
	bold, err := text.NewBold()
	if err != nil {
		return nil, err
	}
	return &Screen{regular: regular, bold: bold}, nil
}

func (s *Screen) Draw(dst *image.RGBA, state State, notice string, focus int) image.Rectangle {
	bounds := dst.Bounds()
	paint.Fill(dst, bounds, theme.Background)
	home := "Home" + theme.Separator
	header := image.Pt(theme.Left, theme.HeaderBaseline)
	arrow := image.Pt(header.X, header.Y-theme.HeaderSize/3)
	radius := theme.PairingIconRadius
	stroke := theme.PairingIconStroke
	paint.Stroke(dst, arrow, arrow.Add(image.Pt(2*radius, 0)), stroke, theme.Secondary)
	paint.Stroke(dst, arrow, arrow.Add(image.Pt(radius, -radius)), stroke, theme.Secondary)
	paint.Stroke(dst, arrow, arrow.Add(image.Pt(radius, radius)), stroke, theme.Secondary)
	header.X += 2*radius + theme.PairingHeaderGap
	s.bold.Draw(dst, header, theme.HeaderSize, theme.Secondary, home)
	header.X += s.bold.Width(theme.HeaderSize, home)
	s.bold.Draw(dst, header, theme.HeaderSize, theme.Text, state.Title)
	addressX := max(theme.SectionMetadataRight-theme.ClockWidth, theme.SectionMetadataRight-s.regular.Width(theme.MinText, state.Address))
	address := dst.SubImage(image.Rect(addressX, theme.SafeY, theme.SectionMetadataRight, theme.HeaderBaseline+theme.HeaderSpacing)).(*image.RGBA)
	s.regular.Draw(address, image.Pt(addressX, s.regular.CenteredBaseline(theme.MinText, theme.SectionHeaderCenterY, state.Address)), theme.MinText, theme.Secondary, state.Address)

	center := bounds.Min.Add(bounds.Size().Div(2))
	card := image.Rect(center.X-theme.PairingWidth/2, center.Y-theme.PairingHeight/2,
		center.X+theme.PairingWidth/2, center.Y+theme.PairingHeight/2)
	paint.Outlined(dst, card, theme.FilmPairingCardRadius, theme.HintCapBorder, theme.DashboardBorder, theme.SelectedSurface)

	codePanel := image.Rect(card.Min.X+theme.PairingInset, center.Y-theme.PairingCodeHeight/2,
		card.Min.X+theme.PairingInset+theme.PairingCodeWidth, center.Y+theme.PairingCodeHeight/2)
	paint.Outlined(dst, codePanel, theme.RowRadius, theme.HintCapBorder, theme.DashboardBorder, theme.PairingPlate)
	codeOrigin := codePanel.Min.Add(image.Pt(theme.PairingCodeInset, theme.PairingCodeInset+theme.MinText))
	s.lines(s.bold, dst, codeOrigin, codePanel.Dx()-2*theme.PairingCodeInset, theme.MinText, theme.Secondary, state.CodeLabel)
	code := []rune(state.Code)
	formatted := state.Code
	if len(code) == 6 {
		formatted = string(code[:3]) + " " + string(code[3:])
	}
	codeX := codePanel.Min.X + (codePanel.Dx()-s.bold.Width(theme.PairingCodeSize, formatted))/2
	s.bold.Draw(dst, image.Pt(codeX, center.Y+theme.PairingCodeBaseline), theme.PairingCodeSize, theme.Focus, formatted)
	statusInk := theme.Secondary
	if notice == "" {
		notice = "Waiting for approval"
		statusInk = theme.Ready
	}
	status := image.Pt(codeOrigin.X, center.Y+theme.PairingStatusBaseline)
	statusArea := codePanel.Inset(theme.PairingCodeInset)
	s.lines(s.regular, dst.SubImage(statusArea).(*image.RGBA), status, statusArea.Dx(), theme.MinText, statusInk, notice)

	body := image.Pt(codePanel.Max.X+theme.PairingGap, card.Min.Y+theme.PairingInset+theme.PairingHeadingSize)
	width := card.Max.X - theme.PairingInset - body.X
	body.Y = s.lines(s.bold, dst, body, width, theme.PairingHeadingSize, theme.Text, "Approve on your phone or computer")
	body.Y += theme.PairingTextGap
	s.lines(s.regular, dst, body, width, theme.PairingBodySize, theme.Secondary, state.Instructions)
	s.DrawFocus(dst, bounds, focus)
	return bounds
}

func (s *Screen) DrawFocus(dst *image.RGBA, bounds image.Rectangle, focus int) image.Rectangle {
	center := bounds.Min.Add(bounds.Size().Div(2))
	x := center.X - theme.PairingWidth/2 + theme.PairingInset + theme.PairingCodeWidth + theme.PairingGap
	y := center.Y + theme.PairingButtonsTop
	var damage image.Rectangle
	for i, label := range []string{"Check approval", "Get a new code"} {
		width := theme.PairingCheckWidth
		if i == 1 {
			width = theme.PairingNewCodeWidth
		}
		button := image.Rect(x, y, x+width, y+theme.PairingButtonHeight)
		border, fill, ink := theme.DashboardBorder, theme.PairingPlate, theme.Text
		if i == 0 {
			border, fill, ink = theme.Focus, theme.Focus, theme.Background
		}
		if focus == i {
			paint.Outlined(dst, button, button.Dy()/2, theme.FocusRing, theme.Text, theme.SelectedSurface)
			button = button.Inset(theme.FocusRing * 2)
		} else {
			paint.Rounded(dst, button, button.Dy()/2, theme.SelectedSurface)
		}
		paint.Outlined(dst, button, button.Dy()/2, theme.HintCapBorder, border, fill)
		middle := y + theme.PairingButtonHeight/2
		group := theme.PairingIconRadius + theme.PairingIconGap + s.bold.Width(theme.PairingButtonSize, label)
		icon := image.Pt(x+(width-group)/2+theme.PairingIconRadius, middle)
		s.buttonIcon(dst, icon, i == 0, ink, fill)
		baseline := s.bold.CenteredBaseline(theme.PairingButtonSize, middle, label)
		s.bold.Draw(dst, image.Pt(icon.X+theme.PairingIconGap, baseline), theme.PairingButtonSize, ink, label)
		damage = damage.Union(image.Rect(x, y, x+width, y+theme.PairingButtonHeight))
		y += theme.PairingButtonHeight + theme.PairingButtonGap
	}
	return damage
}

func (s *Screen) buttonIcon(dst *image.RGBA, at image.Point, check bool, ink, fill color.RGBA) {
	radius := theme.PairingIconRadius
	stroke := theme.PairingIconStroke
	if check {
		paint.Stroke(dst, at.Add(image.Pt(-radius, 0)), at.Add(image.Pt(-radius/3, radius/2)), stroke, ink)
		paint.Stroke(dst, at.Add(image.Pt(-radius/3, radius/2)), at.Add(image.Pt(radius, -radius/2)), stroke, ink)
		return
	}
	icon := image.Rect(at.X-radius, at.Y-radius, at.X+radius, at.Y+radius)
	paint.Outlined(dst, icon, radius, stroke, ink, fill)
	paint.Fill(dst, image.Rect(at.X, at.Y-radius, at.X+radius, at.Y), fill)
	corner := at.Add(image.Pt(radius-stroke, 0))
	paint.Stroke(dst, corner, corner.Add(image.Pt(-radius/2, 0)), stroke, ink)
	paint.Stroke(dst, corner, corner.Add(image.Pt(0, -radius)), stroke, ink)
}

func (s *Screen) lines(fonts *text.Fonts, dst *image.RGBA, at image.Point, width, size int, ink color.RGBA, value string) int {
	for _, line := range fonts.Wrap(size, width, value) {
		fonts.Draw(dst, at, size, ink, line)
		at.Y += size + theme.PairingLeading
	}
	return at.Y
}
