package gamescene

import (
	"image/color"
	"math"
)

const (
	pane    = own     // skyline
	neon    = own + 1 // skyline
	coach   = own + 2 // skyline
	stripe  = own + 3 // skyline
	beacon  = own + 4 // skyline
	railway = 138     // the top of the viaduct
	coaches = 3
	carLong = 30
)

// tower is a block of the skyline, in canvas pixels.
type tower struct{ x, w, top int }

var skyline = []tower{{236, 20, 112}, {258, 26, 94}, {286, 18, 106}, {306, 30, 82}, {338, 20, 100}, {360, 16, 72}, {378, 28, 90}, {408, 22, 64}, {432, 18, 96}, {452, 28, 78}}

// lights calls show for the window places of a tower.
func (b tower) lights(show func(x, y, n int)) {
	for y := b.top + 6; y < railway-10; y += 6 {
		for x := b.x + 4; x+2 < b.x+b.w-2; x += 4 {
			show(x, y, (x*7+y*13+x*y/5)%17)
		}
	}
}

// paintSkyline uses few colours in blocks of two pixels, without soft edges.
func paintSkyline(p *painter, c *palette, variant int) {
	at := [...]float64{322, 272, 346, 396}[variant] // the first one is behind the water tank
	if p.frame == Grid {
		at = [...]float64{350, 272, 342, 396}[variant]
	}
	hang := p.hang(62)
	for y := 0; y < height; y += 2 {
		v := 3.05 * math.Pow(float64(y)/140, 1.35)
		for x := 0; x < width; x += 2 {
			n := int(v)
			if v-math.Floor(v) > (bayer[y/2&3*4+x/2&3]+.5)/16 {
				n++
			}
			p.rect(float64(x), float64(y), 2, 2, c[sky0+min(3, n)], 1)
		}
	}
	p.stars(110, 70)
	for q := 46.0; q > 24; q -= 7 {
		p.block(at, hang, q, c[sun], .06)
	}
	p.block(at, hang, 22, c[sun], .86)
	for _, q := range [...][3]float64{{-10, -8, 6}, {6, 4, 8}, {-8, 10, 4}, {8, -12, 4}} {
		p.rect(at+q[0], hang+q[1], q[2], q[2]-2, c[sky3], .35)
	}
	for x := 0; x < width; x += 12 {
		top := 108 + float64(x*7%5*4+x*3%7*3)
		p.rect(float64(x), top, 12, 170-top, c[far], 1)
	}
	for i, b := range skyline {
		x, w, top := float64(b.x), float64(b.w), float64(b.top)
		p.rect(x, top, w, 170-top, c[near], 1)
		p.rect(x, top, w*.3, 170-top, c[dark], .55)
		p.rect(x-1, top, w+2, 2, c[mid], 1)
		p.rect(x+w-2, top, 2, 170-top, c[mid], 1)
		p.rect(x+w-1, top, 1, 170-top, c[lit], .8)
		b.lights(func(x, y, n int) {
			ink := c[dark]
			if n < 5 {
				ink = c[pane]
			} else if n == 5 {
				ink = c[neon]
			}
			p.rect(float64(x), float64(y), 2, 3, ink, 1)
		})
		switch i % 3 {
		case 0:
			p.rect(x+4, top-4, 6, 4, c[near], 1)
			p.rect(x+w-8, top-6, 2, 6, c[near], 1)
		case 1:
			p.rect(x+w/2, top-14, 1, 14, c[near], 1)
			p.rect(x+w/2-2, top-8, 5, 1, c[near], 1)
		}
	}
	// A water tank on the roof in the middle.
	for _, r := range [...][5]float64{{315, 72, 2, 10, dark}, {325, 72, 2, 10, dark}, {315, 77, 12, 1, dark}, {313, 60, 16, 12, dark}, {324, 60, 4, 12, mid}, {328, 60, 1, 12, lit}, {313, 64, 16, 1, near}, {313, 69, 16, 1, near},
		{315, 58, 12, 2, dark}, {318, 56, 6, 2, dark}} {
		p.rect(r[0], r[1], r[2], r[3], c[int(r[4])], 1)
	}
	// The viaduct with its arches, then the roofs in front.
	p.rect(0, 150, width, height, c[ground], 1)
	for y := 150.0; y < height; y += 2 {
		p.rect(0, y, width, 2, c[depth], (y-150)/70)
	}
	p.rect(0, railway, width, 26, c[dark], 1)
	p.rect(0, railway, width, 1, c[lit], .9)
	p.rect(0, railway+1, width, 2, c[mid], 1)
	for x := 8.0; x < width; x += 28 {
		for i := range 18 {
			w := 9.0
			if i < 9 {
				w = 2 * math.Round(math.Sqrt(float64(81-(9-i)*(9-i)))/2)
			}
			p.rect(x+9-w, railway+7+float64(i), 2*w, 1, c[ground], 1)
			p.rect(x+9+w, railway+7+float64(i), 1, 1, c[mid], 1)
		}
	}
	for i := range 14 {
		x, top := float64(200+i*21), 164+float64(i*11%5*3)
		p.rect(x, top, 21, height-top, c[depth], 1)
		p.rect(x, top, 21, 1, c[mid], 1)
		for k := range 4 {
			if (i*5+k*3)%7 < 2 {
				p.rect(x+3+float64(k)*4, top+5, 2, 3, c[pane], .8)
			}
		}
	}
}

// block is a disc in steps of two pixels.
func (p *painter) block(x, y, r float64, ink color.NRGBA, part float64) {
	for i := -r; i < r; i += 2 {
		w := 2 * math.Round(math.Sqrt(r*r-(i+1)*(i+1))/2)
		p.rect(x-w, y+i, 2*w, 2, ink, part)
	}
}

func moveSkyline(c *palette) (all []mover) {
	all = append(all, mover{kind: train, y: railway - 9, inks: [3]color.NRGBA{c[coach], c[pane], c[stripe]}, trim: [2]color.NRGBA{c[dark], c[mid]}})
	for i, b := range skyline {
		if i%3 == 1 {
			all = append(all, mover{kind: twinkle, x: b.x + b.w/2, y: b.top - 15, i: i, inks: [3]color.NRGBA{c[beacon]}})
		}
		b.lights(func(x, y, n int) {
			if n == 3 || n == 11 {
				all = append(all, mover{kind: window, x: x, y: y, i: len(all), inks: [3]color.NRGBA{c[pane], c[dark]}})
			}
		})
	}
	return twinkles(all, 12, 240, 470, 8, 54, c[sun])
}
