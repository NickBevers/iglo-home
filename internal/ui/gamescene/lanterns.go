package gamescene

import (
	"image/color"
	"math"

	"github.com/NickBevers/iglo-home/internal/theme"
)

const (
	shop    = own     // lanterns
	lampion = own + 1 // lanterns
	glow    = own + 2 // lanterns
	cloth   = own + 3 // lanterns
	wood    = own + 4 // lanterns
	tiles   = own + 5 // lanterns
	paving  = own + 6 // lanterns
	gate    = own + 7 // lanterns
)

// The street runs to one point. Heights are parts of the distance to it, so a
// shop keeps its shape from the front to the end.
const (
	streetX   = 356.0
	streetY   = 132.0
	streetLow = .42 // the ground
	streetEnd = 19.0
)

// garlands are the lines of lanterns over the street, from back to front: how
// far they reach from the middle, how many lanterns they have and their size.
var garlands = [...]struct {
	reach  float64
	n, big int
}{{50, 4, 2}, {74, 6, 3}, {108, 6, 5}}

// hangs gives the height of a line at a part of its length from -1 to 1.
func hangs(reach, at float64) float64 {
	return math.Round(streetY - .62*reach + .13*reach*(1-at*at))
}

// chance is a fixed number from 0 to 1 for a shop.
func chance(shop, salt int) float64 { return frac(math.Sin(float64(shop*37+salt*101)) * 4373.13) }

func paintLanterns(p *painter, c *palette, variant int) {
	p.dusk(c, .3, .46, .6)
	p.stars(120, 76)
	moon, hang := [...]float64{374, 322, 350, 396}[variant], 56.0
	if p.frame == Grid {
		moon, hang = [...]float64{400, 322, 350, 386}[variant], 68 // over the lanterns, below the clock
	}
	for r := 19.0; r > 8; r -= 3 {
		p.disc(moon, hang, r, c[sun], .022)
	}
	for y := -7.0; y <= 7; y++ {
		for x := -7.0; x <= 7; x++ {
			// A crescent is a disc without the part of another one.
			if x*x+y*y < 52 && (x+3)*(x+3)+(y+2)*(y+2) > 40 {
				p.rect(moon+x, hang+y, 1, 1, c[sun], theme.GameSunLight)
			}
		}
	}
	p.clouds(12, 70, 30, c[sky3])
	p.hills(134, 13, c[far], 1.4, 1)
	paintGate(p, c)
	for x := range width {
		paintShops(p, c, float64(x))
	}
	paintStreet(p, c)
	// The poles stand in front of the shops, and their wires cross the sky.
	for _, q := range [...][2]float64{{-34, .95}, {46, .95}, {92, .8}} {
		x, s := streetX+q[0], math.Abs(q[0])
		top, w := streetY-q[1]*s, max(1, math.Round(s/40))
		p.rect(x, top, w, streetY+.4*s-top, c[dark], 1)
		p.rect(x-s*.09, top+s*.06, s*.18+w, 1, c[dark], 1)
		p.rect(x-s*.06, top+s*.13, s*.12+w, 1, c[dark], 1)
	}
	for _, l := range garlands {
		for x := -l.reach; x <= l.reach; x++ {
			p.rect(streetX+x, hangs(l.reach, x/l.reach), 1, 1, c[dark], .9)
		}
	}
}

// paintGate closes the street with a wooden gate on a few steps.
func paintGate(p *painter, c *palette) {
	for r := 26.0; r > 6; r -= 4 {
		p.disc(streetX, 126, r, c[glow], .07)
	}
	for i := range 5 {
		i := float64(i)
		p.rect(streetX-9-i*2, 131+i*2, 19+i*4, 1, c[lit], .55)
		p.rect(streetX-9-i*2, 132+i*2, 19+i*4, 1, c[mid], 1)
	}
	p.rect(streetX-11, 109, 23, 2, c[gate], 1)
	p.rect(streetX-12, 108, 2, 2, c[gate], 1)
	p.rect(streetX+11, 108, 2, 2, c[gate], 1)
	p.rect(streetX-9, 114, 19, 1, c[gate], 1)
	p.rect(streetX-7, 111, 2, 20, c[gate], 1)
	p.rect(streetX+6, 111, 2, 20, c[gate], 1)
	p.rect(streetX, 111, 1, 3, c[gate], 1)
}

// paintShops draws one column of the fronts on its side of the street.
func paintShops(p *painter, c *palette, x float64) {
	dx := x - streetX
	s := math.Abs(dx)
	if s < streetEnd {
		return
	}
	depth := 100/s + .18
	if dx > 0 {
		depth += .31
	}
	n := int(depth / .62)
	u := 1 - frac(depth/.62)
	id := 2 * n
	if dx > 0 {
		id++
	}
	haze := min(.5, .016*max(0, 60-s))
	col := func(low, high float64, ink color.NRGBA, part float64) {
		from, to := math.Round(streetY-high*s), math.Round(streetY-low*s)
		p.rect(x, from, 1, max(1, to-from), blend(ink, c[sky2], haze), part)
	}
	two := chance(id, 1) > .35
	high := .52 + .1*chance(id, 2)
	if two {
		high = .78 + .16*chance(id, 2)
	}
	wall := c[wood]
	if chance(id, 3) > .5 {
		wall = c[near]
	}
	col(-streetLow, high, wall, 1)
	if u < .05 || u > .95 {
		col(-streetLow, high-.03, c[dark], .8)
	}
	// The open front, with goods on the shelves and a cloth above them.
	// The nearest one on the left is closed, since the text stands there.
	if closed := dx < 0 && n == 0; closed {
		if int(s/9)%2 == 0 {
			col(-.37, .1, c[dark], .35)
		}
	} else if u > .1 && u < .9 {
		col(-.37, .1, c[shop], 1)
		col(-.37, -.3, c[glow], .7)
		if goods := int(u * 14); goods%3 > 0 {
			col(-.37, -.3+.09*chance(id*7+goods, 4), c[wood], 1)
			col(-.13, -.11+.05*chance(id*5+goods, 5), c[wood], .9)
		}
		col(-.15, -.13, c[wood], 1)
		if flap := u * 6; frac(flap) > .12 {
			ink := c[cloth]
			if (n+id%2)%2 == 0 {
				ink = c[lampion]
			}
			col(-.02, .1, ink, 1)
			if math.Abs(frac(flap)-.55) < .16 {
				col(.02, .06, c[shop], .55)
			}
		}
	}
	col(.1, .17, c[tiles], 1)
	col(.1, .115, c[glow], .9)
	if int(u*22)%2 == 0 {
		col(.12, .17, c[dark], .5)
	}
	if two && u > .18 && u < .82 {
		ink, part := c[shop], .9
		if chance(id, 7) < .4 {
			ink, part = c[dark], 1
		}
		col(.28, .5, ink, part)
		if int(u*20)%3 == 0 {
			col(.28, .5, c[wood], 1)
		}
		col(.385, .4, c[wood], 1)
		col(.24, .28, c[tiles], 1)
	}
	col(high-.03, high+.07, c[tiles], 1)
	if int(u*26)%2 == 0 {
		col(high-.03, high+.05, c[dark], .5)
	}
	if top := math.Round(streetY - (high+.07)*s); !behindClock(x, top) {
		p.rect(x, top, 1, 1, c[lit], .8)
	}
}

// paintStreet has wet stones that hold the light of the shops.
func paintStreet(p *painter, c *palette) {
	for y := streetY + 9; y < height; y++ {
		down := y - streetY
		half := math.Round(down / streetLow)
		p.rect(streetX-half, y, 2*half, 1, c[paving], 1)
		// Light lies along both sides and grows weaker to the middle.
		for i := range 6 {
			w := half * (.5 - .075*float64(i))
			p.rect(streetX-half, y, w, 1, c[glow], .085)
			p.rect(streetX+half-w, y, w, 1, c[glow], .085)
		}
		if row := frac(42 / down * 5); row < .12+.0015*down {
			p.rect(streetX-half, y, 2*half, 1, c[dark], .4)
		}
		for k := -4.0; k <= 4; k++ {
			p.rect(streetX+k*half/4.5, y, 1, 1, c[dark], .35)
		}
	}
	for range 120 {
		down := 12 + p.rand()*70
		half := down / streetLow
		x, w := streetX+(2*p.rand()-1)*half*.95, 2+p.rand()*down*.16
		ink := c[shop]
		if p.rand() < .15 {
			ink = c[lampion]
		}
		p.rect(x, streetY+down, w, 1, ink, .26)
	}
}

func moveLanterns(c *palette) (all []mover) {
	inks := [3]color.NRGBA{c[lampion], c[glow], c[dark]}
	for _, l := range garlands {
		for i := range l.n {
			at := (float64(2*i+1)/float64(l.n) - 1) * .94
			all = append(all, mover{kind: lantern, x: round(streetX + at*l.reach), y: int(hangs(l.reach, at)) + 1, w: l.big, i: len(all), inks: inks})
		}
	}
	for i := range 6 {
		all = append(all, mover{kind: smoke, x: 406, y: 116, i: i, inks: [3]color.NRGBA{c[lit]}})
	}
	return glints(all, 24, 286, 430, 158, 186, -99, c[shop], c[shop])
}
