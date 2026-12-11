// Package brandicon draws the Stitch icon family on the native TV surfaces.
package brandicon

import (
	"embed"
	"fmt"
	"image"
	"image/png"
	"sync"

	"golang.org/x/image/draw"
)

type Icon int

const (
	Home Icon = iota
	Music
	Films
	Games
	Settings
	iconCount
)

// The SVGs are the original tiles. The native renderer uses raster versions
// of their foreground artwork so it can place the marks on themed surfaces.
//
//go:embed art/*.png
var assets embed.FS

type Set [iconCount]image.Image

var Load = sync.OnceValues(func() (*Set, error) {
	names := [iconCount]string{"iglo-home", "iglo-music", "films-and-series", "games", "settings"}
	var set Set
	for i, name := range names {
		file, err := assets.Open("art/" + name + ".png")
		if err != nil {
			return nil, err
		}
		set[i], err = png.Decode(file)
		file.Close()
		if err != nil {
			return nil, fmt.Errorf("decode %s icon: %w", name, err)
		}
	}
	return &set, nil
})

func (s *Set) Draw(dst *image.RGBA, area image.Rectangle, icon Icon) {
	source := s[icon]
	draw.ApproxBiLinear.Scale(dst, area, source, source.Bounds(), draw.Over, nil)
}
