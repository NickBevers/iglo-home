// Package consolelogo draws console photography and marks in the TV Games picker.
package consolelogo

import (
	"embed"
	"image"
	"image/png"
	"io"
	"sync"

	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/artwork"
	"github.com/NickBevers/iglo-home/internal/ui/paint"
	"golang.org/x/image/webp"
)

//go:embed logos/*.png photos/*.webp
var assets embed.FS

var logos = sync.OnceValue(func() map[string]image.Image {
	return load("logos/", ".png", png.Decode)
})

var photos = sync.OnceValue(func() map[string]image.Image {
	return load("photos/", ".webp", webp.Decode)
})

func load(dir, extension string, decode func(io.Reader) (image.Image, error)) map[string]image.Image {
	images := make(map[string]image.Image)
	for _, id := range []string{"gb", "gbc", "gba", "n64", "gc", "nds"} {
		file, err := assets.Open(dir + id + extension)
		if err != nil {
			continue
		}
		source, err := decode(file)
		file.Close()
		if err == nil {
			images[id] = source
		}
	}
	return images
}

func DrawLogo(dst *image.RGBA, area image.Rectangle, consoleID string) {
	if logo := logos()[consoleID]; logo != nil {
		size := logo.Bounds().Size()
		inset := theme.GameConsoleLogoInset
		width := (area.Dy()-2*inset)*size.X/size.Y + 2*inset
		area.Max.X = min(area.Max.X, area.Min.X+width)
		paint.Rounded(dst, area, theme.RowRadius, theme.GameConsoleLogoSurface)
		artwork.ContainClipped(dst, area.Inset(inset), logo)
	}
}

func DrawPhoto(dst *image.RGBA, area image.Rectangle, consoleID string) {
	if photo := photos()[consoleID]; photo != nil {
		artwork.ContainClipped(dst, area, photo)
	}
}
