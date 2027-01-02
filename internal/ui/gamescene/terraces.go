package gamescene

import (
	"image/color"
	"math"

	"github.com/NickBevers/iglo-home/internal/theme"
)

const (
	pool   = own     // terraces
	leaves = own + 2 // terraces
	hut    = own + 4 // terraces
	bird   = own + 5 // terraces
)

const terraces = 11

// edges holds the upper edge of each flooded field, for every column. The
// fields follow the shape of two hills. The first one is the top of the hills,
// the last one lies in front.
var edges = func() (all [terraces + 1][width]int16) {
	bump := func(x, at, wide float64) float64 { return math.Exp(-(x - at) / wide * (x - at) / wide) }
	for x := range width {
		x := float64(x)
		top := 154 - 62*bump(x, 446, 66) - 24*bump(x, 246, 44)
		for n := range all {
			n, part := float64(n), float64(n)/terraces
			bend := (2.4*math.Sin(x/14+n*1.9) + 1.5*math.Sin(x/6.1+n*.8)) * min(1, .4+part)
			all[int(n)][int(x)] = int16(math.Floor(top + (218-top)*math.Pow(part, 1.12) + bend))
		}
	}
	return all
}()

func terrace(n int, x float64) float64 { return float64(edges[n][int(x)]) }

func paintTerraces(p *painter, c *palette, variant int) {
	at := 338.0
	if variant > 0 {
		at = 272 + 36*float64(variant)
	}
	p.dusk(c, .34, .51, .69)
	p.stars(90, 50)
	p.orb(at, p.hang(92), 17, c[sun], c[sun])
	p.clouds(20, 50, 44, c[sky3])
	for i, ink := range [...]color.NRGBA{c[far], c[near]} {
		i := float64(i)
		for x := range width {
			x := float64(x)
			h := 32 - 12*i + 11*math.Sin(x/(27-7*i)+1+i*2) + 5*math.Sin(x/8.3+i)
			top := math.Floor(150 + 6*i - h)
			p.rect(x, top, 1, 170-top, ink, 1)
			p.rect(x, top, 1, 1, c[sky3], .35)
		}
		// Mist lies in the valleys.
		for y := 0.0; y < 16; y++ {
			p.rect(0, 136+8*i+y, width, 1, c[sky3], .022*y)
		}
	}
	for x := range width {
		x := float64(x)
		// The fields mirror the sky, and more of the sun below it.
		shine := math.Exp(-math.Abs(x-at) / 46)
		for n := range terraces {
			top, next := terrace(n, x), terrace(n+1, x)
			if n == terraces-1 {
				next = height
			}
			step := next - top
			if step < 1 {
				continue
			}
			bank := math.Ceil(step * .38)
			water := blend(c[pool+1], c[pool], min(1, .06+1.1*shine+.06*math.Sin(x/9+float64(n)*2)))
			p.rect(x, top, 1, step, c[dark], 1)
			p.rect(x, top, 1, step-bank, water, 1)
			if step-bank > 3 {
				p.rect(x, top, 1, 1, c[dark], .45) // the shadow of the bank above
				if math.Sin(x/7+float64(n)*2.3) > .35 {
					p.rect(x, top+2+float64(n%2), 1, 1, c[pool], .35+.4*shine)
				}
			}
			p.rect(x, next-bank, 1, bank, c[mid], .75)
			if p.rand() < .4 {
				p.rect(x, next-bank+1, 1, p.rand()*bank, c[dark], .8)
			}
			p.rect(x, next-bank, 1, 1, c[lit], .55+.4*shine)
		}
	}
	// Low dikes cut the fields into plots.
	for n := 1; n < terraces; n++ {
		for x := float64(n*29%47) + 200; x < width; x += 34 + float64(n*13%23) {
			top := terrace(n, x)
			deep := math.Floor((terrace(n+1, x) - top) * .62)
			for i := range int(max(0, deep)) {
				p.rect(x-float64(i/2), top+float64(i), 2, 1, c[mid], 1)
				p.rect(x-float64(i/2), top+float64(i), 1, 1, c[lit], .6)
			}
		}
	}
	// Young rice stands in rows in the wider fields.
	for range 520 {
		n, x := 3+int(p.rand()*(terraces-3)), math.Floor(p.rand()*width/3)*3
		top := terrace(n, x)
		if deep := (terrace(n+1, x) - top) * .62; deep > 3 && math.Abs(x-at) > 9 {
			p.rect(x, top+math.Floor(p.rand()*(deep-2)), 1, 2, c[mid], .85)
		}
	}
	tree := func(x, base, r float64) {
		p.rect(x-1, base-r*1.2, 2, r*1.2+1, c[dark], 1)
		for _, q := range [...]struct{ dx, dy, size float64 }{{0, 0, 1}, {-.8, .35, .7}, {.8, .3, .72}} {
			cx, cy, s := x+q.dx*r, base-r*1.7+q.dy*r, r*q.size
			p.disc(cx, cy, s, c[leaves], 1)
			p.disc(cx+s*.25*side(at-x), cy-s*.3, s*.6, c[leaves+1], .8)
			p.disc(cx+s*.4*side(at-x), cy-s*.5, s*.25, c[lit], .6)
		}
	}
	for _, q := range [...][2]float64{{416, 6}, {430, 8}, {462, 9}, {474, 7}, {244, 6}, {256, 5}} {
		tree(q[0], terrace(0, q[0])+2, q[1])
	}
	// The hut stands on the hill, with its lamp towards the valley.
	base := terrace(3, 398)
	p.rect(389, base-8, 18, 10, c[hut], 1)
	for i := range 8 {
		i := float64(i)
		p.rect(397-3-i*1.35, base-16+i, 8+i*2.7, 1, c[dark], 1)
		p.rect(397-3-i*1.35, base-16+i, 3, 1, c[lit], .8)
	}
	p.rect(393, base-5, 4, 4, theme.GameLamp, 1)
	p.rect(401, base-6, 4, 8, theme.GameLamp, 1)
	tree(382, base+3, 5)
	for range 80 {
		x, h := 232+p.rand()*248, 5+p.rand()*13
		p.rect(x, 206-h, 1, h+14, c[dark], 1)
	}
}

func side(v float64) float64 {
	if v < 0 {
		return -1
	}
	return 1
}

func moveTerraces(c *palette) (all []mover) {
	for i := range 5 {
		all = append(all, mover{kind: heron, x: i * 13, y: 66 + i*i*5%13, i: i, inks: [3]color.NRGBA{c[bird]}})
	}
	for i := range 6 {
		all = append(all, mover{kind: smoke, x: 403, y: int(terrace(3, 398)) - 18, i: i, inks: [3]color.NRGBA{c[sky3]}})
	}
	for i := range 26 {
		x := 244 + i*89%220
		n := 5 + i%5
		all = append(all, mover{kind: glint, x: x, y: int(terrace(n, float64(x)+2)) + 1 + i%2, w: 2 + i%5, i: i, inks: [3]color.NRGBA{c[sun]}})
	}
	return all
}
