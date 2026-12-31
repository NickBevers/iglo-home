package gamescene

import (
	"image/color"
	"math"
	"strings"

	"github.com/NickBevers/iglo-home/internal/theme"
)

// wolf stands in front of the moon, one letter for each canvas pixel.
var wolf = [...]string{
	"....##....................",
	"....###...................",
	"....####..................",
	"....####...##.............",
	".....####.###.............",
	".....########.............",
	"......########............",
	"......#########...........",
	".......########...........",
	".......#########..........",
	".......##########.........",
	"......############........",
	"......#############.......",
	"......##############......",
	"......###############.....",
	".......###############....",
	".......################...",
	"........###############...",
	"........################..",
	"........##.#############..",
	"........##..############..",
	"........##..############..",
	".......###..#############.",
	".......##...##########.##.",
	".......##...#######.##..##",
	".......##...######..##..##",
	"......###..#######.###.##.",
	".....####.########.#####..",
}

const (
	wolfLeft = 350
	wolfTop  = 91
	moonLeft = 362
)

// paintRidge is a ridge above a misty forest, with a cabin down in the trees.
func paintRidge(p *painter, c *palette, _ int) {
	const cliff, mistInk, windowInk = 312, own, own + 4
	p.sky(stop{0, c[sky0]}, stop{.3, c[sky1]}, stop{.55, c[sky2]}, stop{.72, c[sky3]}, stop{.73, c[near]}, stop{1, c[ground]})
	p.stars(190, 100)
	p.disc(moonLeft, 87, 26, c[sky1], 1)
	p.orb(moonLeft, 87, 26, c[sun], c[own+3])
	for _, crater := range [...][3]float64{{350, 76, 5}, {375, 84, 5}, {348, 93, 3}, {367, 70, 3}} {
		p.disc(crater[0], crater[1], crater[2], c[own+3], .32)
	}
	p.clouds(20, 84, 46, c[lit])
	for x := range width {
		x := float64(x)
		top := math.Floor(150 - 20 - 11*math.Sin(x/20*.9+1.2) - 10*math.Cos(x/31+1.2) - p.rand()*2)
		p.rect(x, top, 1, 151-top, c[far], 1)
		p.rect(x, top, 1, 1, c[mistInk], 1)
	}
	p.hills(160, 14, c[near], 3.1, 1)
	mist := func(n int, left, top, deep, short, long, part float64) {
		for range n {
			y := top + p.rand()*deep
			p.rect(left+p.rand()*(width-left), y, short+p.rand()*long, 1, c[mistInk], part)
		}
	}
	mist(70, 200, 138, 18, 14, 40, .14)
	for i := range 58 {
		p.pine(math.Round(180+float64(i)*5.3), 174, 13+p.rand()*15, c[mid], color.NRGBA{})
	}
	p.rect(0, 172, width, height-172, c[mid], 1)
	mist(60, 190, 166, 10, 16, 44, .12)
	p.rect(268, 162, 18, 11, c[dark], 1)
	for i := range 7 {
		p.rect(265+float64(i)*1.6, float64(161-i), 24-float64(i)*3.2, 1, c[dark], 1)
	}
	p.rect(273, 165, 4, 4, c[windowInk], 1)
	p.rect(279, 165, 3, 4, c[windowInk], 1)

	jag := 0.0
	for x := float64(cliff); x < width; x++ {
		if p.rand() < .3 {
			jag = p.rand() * 4
		}
		top := math.Round(ridgeTop(x) - jag*.35)
		if x < 346 {
			k := (x - cliff) / 34
			top = math.Round(200 - k*k*82 - jag)
		}
		p.rect(x, top, 1, height-top, c[rock], 1)
		p.rect(x, top, 1, 2, c[lit], .8)
		if p.rand() < .5 {
			p.rect(x, top+3+p.rand()*22, 1, 4+p.rand()*18, c[rock+1], .7)
		}
		if p.rand() < .4 {
			p.rect(x, top+20+p.rand()*46, 1+p.rand()*2, 8+p.rand()*24, c[dark], .6)
		}
	}
	for _, tree := range [...][2]float64{{412, 30}, {427, 40}, {443, 34}, {459, 44}, {474, 36}} {
		p.pine(tree[0], math.Floor(ridgeTop(tree[0]))+4, tree[1], c[dark], color.NRGBA{})
	}
	for y, row := range wolf {
		for x, letter := range row {
			if letter == '#' {
				p.rect(float64(wolfLeft+x), float64(wolfTop+y), 1, 1, c[dark], 1)
			}
		}
		// Moonlight along the back and the chest.
		if y > 3 && y < 24 {
			p.rect(float64(wolfLeft+strings.LastIndexByte(row, '#')), float64(wolfTop+y), 1, 1, c[lit], .75)
		}
		if y < 14 {
			p.rect(float64(wolfLeft+strings.IndexByte(row, '#')), float64(wolfTop+y), 1, 1, c[lit], .55)
		}
	}
	for range 120 {
		x, y, w, ink := 200+p.rand()*200, 178+p.rand()*42, 3+p.rand()*10, c[dark]
		if p.rand() < .3 {
			ink = c[rock+1]
		}
		p.rect(x, y, w, 1, ink, .4)
	}
}

// ridgeTop is flat under the wolf and rises behind it.
func ridgeTop(x float64) float64 {
	return 118 - max(0, x-378)*.02 - min(38, max(0, x-388)*.62)
}

func moveRidge(c *palette) (all []mover) {
	for i := range 5 {
		all = append(all, mover{kind: breath, x: 353, y: 89, i: i, inks: [3]color.NRGBA{c[sun]}})
	}
	// Others look back from the trees now and then.
	for i, pair := range [...][3]int{{232, 166, 0}, {254, 169, 2300}, {300, 167, 4700}} {
		all = append(all, mover{kind: eyes, x: pair[0], y: pair[1], i: i, phase: float64(pair[2]), inks: [3]color.NRGBA{c[own+4]}})
	}
	all = append(all, mover{kind: cabin, inks: [3]color.NRGBA{theme.GameDoorGlow}})
	for i := range 6 {
		all = append(all, mover{kind: drift, y: 150 + i*3, i: i, inks: [3]color.NRGBA{c[own]}})
	}
	return twinkles(twinkles(all, 8, 240, 328, 8, 56, theme.GameWhite), 7, 396, 476, 8, 50, theme.GameWhite)
}
