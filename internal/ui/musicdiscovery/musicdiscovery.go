// Package musicdiscovery draws the artist and genre identity panels.
package musicdiscovery

import (
	"image"
	"image/color"
	"image/draw"
	"strings"

	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/musiccover"
	"github.com/NickBevers/iglo-home/internal/ui/paint"
	"github.com/NickBevers/iglo-home/internal/ui/text"
)

type Info struct {
	Kind, Title, Summary, ArtKey string
}

func DrawHero(dst *image.RGBA, info Info, cover image.Image, regular, bold *text.Fonts) image.Rectangle {
	box := image.Rect(theme.Left, theme.MusicDiscoveryTop, theme.Right, theme.MusicDiscoveryTop+theme.MusicDiscoveryHeroHeight)
	drawSurface(dst, box, cover, info.Title, false, true)
	left := box.Min.X + theme.MusicDiscoveryInset
	top := box.Min.Y + theme.MusicDiscoveryInset
	right := box.Max.X - theme.MusicDiscoveryArtSize - 2*theme.MusicDiscoveryInset
	line(dst, bold, left, right, top+theme.MinText/2, theme.MinText, info.Kind, true)
	line(dst, bold, left, right, top+theme.MinText+theme.MusicDiscoveryTitle/2+theme.MusicDiscoveryInset/4, theme.MusicDiscoveryTitle, info.Title, false)
	line(dst, regular, left, right, top+3*theme.MinText/2+theme.MusicDiscoveryTitle+theme.MusicDiscoveryInset/4, theme.MinText, info.Summary, true)
	return box
}

func DrawCard(dst *image.RGBA, box image.Rectangle, info Info, cover image.Image, focus bool, regular, bold *text.Fonts) image.Rectangle {
	drawSurface(dst, box, cover, info.Title, focus, false)
	left := box.Min.X + theme.MusicDiscoveryInset
	right := box.Max.X - theme.MusicDiscoveryInset
	bottom := box.Max.Y - theme.MusicDiscoveryInset
	line(dst, bold, left, right, bottom-theme.MinText-theme.MusicDiscoveryTitle/2, theme.MusicDiscoveryTitle, info.Title, false)
	line(dst, regular, left, right, bottom-theme.MinText/2, theme.MinText, info.Summary, true)
	return box.Intersect(dst.Bounds())
}

func drawSurface(dst *image.RGBA, box image.Rectangle, cover image.Image, title string, focus, hero bool) {
	edge, fill, border := theme.DashboardBorder, theme.MusicSurface, theme.HintCapBorder
	if focus {
		edge, fill, border = theme.Focus, theme.MusicRaised, theme.FocusRing
	}
	paint.Fill(dst, box, theme.MusicBackground)
	paint.Outlined(dst, box, theme.RowRadius, border, edge, fill)
	if !box.Overlaps(dst.Bounds()) {
		return
	}
	art := box.Inset(theme.MusicDiscoveryInset / 2)
	size := theme.MusicDiscoveryCardArt
	if hero {
		size = theme.MusicDiscoveryArtSize
	}
	art.Min.X = art.Max.X - min(art.Dy(), size)
	if cover != nil {
		art.Max.Y = art.Min.Y + art.Dx()
		musiccover.Draw(dst, art, cover)
		if !hero {
			fade(dst, art, fill)
		}
		return
	}
	toneIndex := 0
	for _, r := range title {
		toneIndex = (toneIndex + int(r)) % len(theme.MusicDiscoveryTones)
	}
	tone := theme.MusicDiscoveryTones[toneIndex]
	field := dst.SubImage(art).(*image.RGBA)
	for i := 1; i <= theme.MusicDiscoveryLines; i++ {
		step := i * theme.MusicDiscoveryLineGap
		top := image.Pt(art.Max.X-step, art.Min.Y)
		bottom := image.Pt(art.Max.X+step, art.Max.Y)
		paint.Stroke(field, top, bottom, theme.MusicQueueStroke, tone)
	}
}

func fade(dst *image.RGBA, box image.Rectangle, background color.RGBA) {
	overlay := func(area image.Rectangle, alpha int) {
		shade := color.RGBA{
			R: uint8(int(background.R) * alpha / 255),
			G: uint8(int(background.G) * alpha / 255),
			B: uint8(int(background.B) * alpha / 255),
			A: uint8(alpha),
		}
		draw.Draw(dst, area, image.NewUniform(shade), image.Point{}, draw.Over)
	}
	for i := 0; i < theme.MusicDiscoveryFadeSteps; i++ {
		step := theme.MusicDiscoveryFadeSteps
		from, to := i*box.Dx()/step, (i+1)*box.Dx()/step
		overlay(image.Rect(box.Min.X+from, box.Min.Y, box.Min.X+to, box.Max.Y), 255*(step-i)/step)
		from, to = i*box.Dy()/step, (i+1)*box.Dy()/step
		overlay(image.Rect(box.Min.X, box.Min.Y+from, box.Max.X, box.Min.Y+to), 255*i/step)
	}
}

func line(dst *image.RGBA, fonts *text.Fonts, left, right, center, size int, value string, secondary bool) {
	if value == "" || left >= right {
		return
	}
	ink := theme.MusicText
	if secondary {
		ink = theme.MusicMuted
	}
	box := image.Rect(left, center-size, right, center+size)
	runes := []rune(value)
	for fonts.Width(size, value) > box.Dx() && len(runes) > 0 {
		runes = runes[:len(runes)-1]
		value = strings.TrimSpace(string(runes)) + "…"
	}
	fonts.Draw(dst.SubImage(box).(*image.RGBA), image.Pt(left, fonts.CenteredBaseline(size, center, value)), size, ink, value)
}
