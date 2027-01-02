package gamescene

import (
	"image/color"
	"math"

	"github.com/NickBevers/iglo-home/internal/theme"
)

const (
	accent  = theme.GameAccent
	sky0    = theme.GameSkyTop
	sky1    = theme.GameSkyHigh
	sky2    = theme.GameSkyLow
	sky3    = theme.GameSkyEdge
	sun     = theme.GameSun
	far     = theme.GameFar
	near    = theme.GameNear
	dark    = theme.GameDark
	mid     = theme.GameMid
	lit     = theme.GameLit
	ground  = theme.GameGround
	depth   = theme.GameDepth
	own     = theme.GameOwn
	fall    = own + 1 // waterfall
	face    = own     // peaks
	snow    = own + 4 // peaks
	windows = own + 6 // harbour
	trunk   = own     // bridge
	petal   = own + 1 // bridge
	lamp    = own + 4 // bridge
	warm    = own + 4 // igloo
	rock    = own + 1 // ridge
)

type (
	palette = theme.GamePalette
	place   struct {
		scene *theme.GameScene
		paint func(p *painter, c *palette, variant int)
		move  func(c *palette) []mover
	}
)

var places = [Places]place{
	Windmill:  {&theme.GameWindmill, paintWindmill, moveWindmill},
	Canyon:    {&theme.GameCanyon, paintCanyon, moveCanyon},
	Waterfall: {&theme.GameWaterfall, paintWaterfall, moveWaterfall},
	Peaks:     {&theme.GamePeaks, paintPeaks, movePeaks},
	Harbour:   {&theme.GameHarbour, paintHarbour, moveHarbour},
	Bridge:    {&theme.GameBridge, paintBridge, moveBridge},
	Terraces:  {&theme.GameTerraces, paintTerraces, moveTerraces},
	Skyline:   {&theme.GameSkyline, paintSkyline, moveSkyline},
	Lanterns:  {&theme.GameLanterns, paintLanterns, moveLanterns},
	Theatre:   {&theme.GameTheatre, paintTheatre, moveTheatre},
	Igloo:     {&theme.GameIgloo, paintIgloo, moveIgloo},
	Ridge:     {&theme.GameRidge, paintRidge, moveRidge},
}

func (p *painter) dusk(c *palette, a, b, e float64) {
	p.sky(stop{0, c[sky0]}, stop{a, c[sky1]}, stop{b, c[sky2]}, stop{e, c[sky3]}, stop{e + .01, c[ground]}, stop{1, c[depth]})
}

var bayer = [16]float64{0, 8, 2, 10, 12, 4, 14, 6, 3, 11, 1, 9, 15, 7, 13, 5}

// paintWindmill has four tones, mixed with a grid of dots.
func paintWindmill(p *painter, c *palette, variant int) {
	moon := 404.0
	if variant > 0 {
		moon = 382 + 22*float64(variant)
	}
	hang := p.hang(58)
	tones := c[sky0 : sky3+1]
	tone := func(x, y, v float64) {
		n := int(math.Floor(v))
		if v-math.Floor(v) > (bayer[int(y)&3*4+int(x)&3]+.5)/16 {
			n++
		}
		p.rect(x, y, 1, 1, tones[min(3, max(0, n))], 1)
	}
	for y := range 160 {
		rise := .05 + 1.75*math.Pow(float64(y)/157, 1.6)
		for x := range width {
			x, y := float64(x), float64(y)
			d, v := math.Hypot(x-moon, y-hang), rise
			if d < 18 {
				v = 3
			} else if d < 62 {
				v = min(2.2, v+.75*(1-d/62))
			}
			tone(x, y, v)
		}
	}
	for i := range 70 {
		x, y := p.rand()*width, p.rand()*90
		if !behindClock(x, y) {
			ink := tones[2]
			if i%5 == 0 {
				ink = tones[3]
			}
			p.rect(x, y, 1, 1, ink, 1)
		}
	}
	for range 11 {
		x, y := 230+p.rand()*230, 66+p.rand()*52
		for i := range 5 {
			p.rect(x+p.rand()*26, y+float64(i%3*2), 14+p.rand()*22, 1, tones[2], 1)
		}
	}
	for i := range width {
		x := float64(i)
		h := 22 + 7*math.Sin(x/23) + 5*math.Cos(x/9)
		p.rect(x, 160-h, 1, h, tones[1], 1)
		p.rect(x, 160-h, 1, 1, tones[2], 1)
		if i%7 == 0 {
			p.rect(x, 164-h, 1, h*.4, tones[2], .35)
		}
	}
	for i := range width {
		x := float64(i)
		h := 13*math.Exp(-(x-334)/58*(x-334)/58) + 3 + 1.6*math.Sin(x/6)
		p.rect(x, 163-h, 1, h+4, tones[0], 1)
		if i%3 > 0 {
			p.rect(x, 163-h, 1, 1, tones[1], 1)
		}
	}
	for i := range 64 {
		w, y := 8+float64(i)*.115, 85+float64(i)
		p.rect(334-w, y, 2*w, 1, tones[0], 1)
		p.rect(334+w*.15, y, w*.85, 1, tones[1], 1)
		if i%9 == 8 {
			p.rect(334+w*.3, y, w*.7, 1, tones[0], 1)
		}
		p.rect(334+w-1, y, 1, 1, tones[3], 1)
	}
	for i := range 9 {
		w, y := math.Sqrt(float64(81-(9-i)*(9-i))), 77+float64(i)
		p.rect(334-w, y, 2*w, 1, tones[0], 1)
		p.rect(334+w-1, y, 1, 1, tones[3], 1)
	}
	for _, r := range [...][5]float64{{331, 112, 5, 7, 3}, {333, 112, 1, 7, 0}, {331, 115, 5, 1, 0}, {329, 138, 9, 12, 0}, {331, 140, 5, 10, 2}, {282, 141, 30, 13, 0}} {
		p.rect(r[0], r[1], r[2], r[3], tones[int(r[4])], 1)
	}
	for i := range 9 {
		p.rect(279+float64(i)*1.4, float64(141-i), 36-float64(i)*2.8, 1, tones[1-i%2], 1)
	}
	p.rect(288, 145, 4, 4, tones[3], 1)
	p.rect(299, 145, 4, 4, tones[3], 1)
	for x := 352.0; x < width; x += 9 {
		p.rect(x, 150, 1, 8, tones[0], 1)
		p.rect(x, 152, 9, 1, tones[0], 1)
		p.rect(x, 155, 9, 1, tones[0], 1)
	}
	for i := 164; i < height; i++ {
		y := float64(i)
		row := 1.25 - (y-164)/70
		if i%4 == 0 {
			row += .25
		}
		for x := range width {
			v := row
			if math.Abs(float64(x)-moon) < 5+(y-160)*.5 {
				v += .95
			}
			tone(float64(x), y, v)
		}
	}
	for range 90 {
		x, y, w := 240+p.rand()*240, 166+p.rand()*50, 3+p.rand()*13
		ink := tones[2]
		if p.rand() < .5 {
			ink = tones[0]
		}
		p.rect(x, y, w, 1, ink, .8)
	}
	for i := range 64 {
		x := 424 + p.rand()*56
		if i < 34 {
			x = 236 + (x-424)*70/56
		}
		h, stalk, ear := 9+p.rand()*22, tones[0], tones[2]
		if i%4 == 0 {
			stalk = tones[1]
		}
		if i%2 == 1 {
			ear = tones[1]
		}
		p.rect(x, 186-h, 1, h+34, stalk, 1)
		if i%3 == 0 {
			p.rect(x-1, 184-h, 2, 6, ear, 1)
		}
	}
}

func moveWindmill(c *palette) []mover {
	all := []mover{{kind: sails, x: 334, y: 85, inks: [3]color.NRGBA{c[sky3], c[sky2], c[sky0]}}}
	for i := range 9 {
		all = append(all, mover{kind: firefly, x: 300 + i*37%150, y: 150 + i*13%24, i: i, inks: [3]color.NRGBA{c[sky3]}})
	}
	return glints(all, 26, 250, 430, 167, 184, -99, c[sky3], c[sky3])
}

func paintCanyon(p *painter, c *palette, variant int) {
	at := 418.0
	if variant > 0 {
		at = 286 + 62*float64(variant)
	}
	glow := c[own]
	p.dusk(c, .32, .54, .71)
	p.stars(130, 84)
	p.orb(at, 112, 17, c[sun], glow)
	p.clouds(20, 66, 60, glow)
	p.hills(158, 9, c[far], 2, .75)
	mesa := func(cx, top, w float64, ink color.NRGBA) {
		jagL, jagR := 0.0, 0.0
		for i := range int(172 - top) {
			y, k := top+float64(i), float64(i)/(172-top)
			step := math.Floor(k*6) * w * .13
			if i%7 == 0 {
				jagL, jagR = p.rand()*3, p.rand()*3
			}
			l, r := cx-w-step-jagL, cx+w+step+jagR
			p.rect(l, y, r-l, 1, ink, 1)
			if i/4%3 == 1 {
				p.rect(l, y, r-l, 1, c[dark], .4)
			}
			s := cx + (r-cx)*.3 + jagR*1.5
			p.rect(s, y, r-s, 1, c[mid], .85)
			if int(y)%5 < 2 {
				p.rect(s, y, r-s, 1, c[lit], .18)
			}
			p.rect(r-2, y, 2, 1, c[lit], .85)
		}
		p.rect(cx-w, top, 2*w, 1, c[lit], 1)
		for i := 0.0; i < w*1.2; i++ {
			x := cx - w + p.rand()*2*w
			p.rect(x, top, 1, (172-top)*(.2+p.rand()*.6), c[dark], .35)
		}
	}
	mesa(262, 121, 20, c[near])
	mesa(452, 104, 26, c[near])
	mesa(312, 96, 17, c[dark])
	mesa(388, 134, 22, c[dark])
	for y := 160.0; y < height; y++ {
		w, x := 8+(y-160)*1.5, 362+16*math.Sin((y-160)/11)
		p.rect(x-w/2, y, w, 1, c[sky2], .75)
		p.rect(x-w/4, y, w/3, 1, c[sky3], .6)
	}
	for range 260 {
		x, y, w, ink := p.rand()*width, 164+p.rand()*56, p.rand()*15, c[dark]
		if p.rand() < .35 {
			ink = c[lit]
		}
		p.rect(x, y, w, 1, ink, .28)
	}
	for _, q := range [...][3]float64{{290, 186, 15}, {438, 182, 19}, {462, 192, 12}} {
		x, y, h := q[0], q[1], q[2]
		p.rect(x, y-h, 3, h, c[dark], 1)
		p.rect(x-4, y-h*.7, 2, h*.32, c[dark], 1)
		p.rect(x-4, y-h*.42, 5, 2, c[dark], 1)
		p.rect(x+5, y-h*.85, 2, h*.35, c[dark], 1)
		p.rect(x+3, y-h*.55, 4, 2, c[dark], 1)
		p.rect(x+2, y-h, 1, h, c[lit], .7)
	}
}

func moveCanyon(c *palette) []mover {
	gold, rose, teal := c[own+1], c[own+2], c[own+3]
	basket := [2]color.NRGBA{c[dark], c[lit]}
	all := []mover{
		{kind: balloon, x: 356, y: 58, w: 17, phase: 0, inks: [3]color.NRGBA{rose, gold, c[sun]}, trim: basket},
		{kind: balloon, x: 436, y: 54, w: 11, phase: 2, inks: [3]color.NRGBA{teal, c[sun], c[sun]}, trim: basket},
		{kind: balloon, x: 300, y: 64, w: 7, phase: 4, inks: [3]color.NRGBA{gold, teal, c[sun]}, trim: basket},
	}
	return twinkles(all, 12, 240, 470, 8, 50, theme.GameTwinkle)
}

func paintWaterfall(p *painter, c *palette, variant int) {
	p.dusk(c, .3, .5, .7)
	p.stars(150, 80)
	at := [...]float64{354, 350, 388, 314}[variant]
	if p.frame == Grid {
		at = [...]float64{264, 440, 270, 452}[variant] // beside the cliff, which is as high as the moon there
	}
	p.orb(at, p.hang(46), 16, c[sun], c[sun])
	p.clouds(24, 54, 50, c[sun])
	for x := range width {
		x := float64(x)
		h := (30+15*math.Sin(x/17)+10*math.Cos(x/7.3))*min(1, max(.3, (x-60)/220)) + p.rand()*3 + 6
		top := math.Floor(156 - h)
		p.rect(x, top, 1, h, c[far], 1)
		p.rect(x, top, 1, 3+p.rand()*7, c[own], .8)
	}
	leaf, needle := c[own+2], c[own+3]
	cliff := func(from, to int, top float64, left bool) {
		jag, edge, ridge := 0.0, color.NRGBA{}, c[lit]
		if left {
			edge, ridge = needle, needle
		}
		for x := from; x <= to; x++ {
			if p.rand() < .22 {
				jag = math.Floor(p.rand() * 6)
			}
			k, x := float64(x-from)/float64(to-from), float64(x)
			if left {
				k = 1 - k
			}
			t := math.Floor(top + jag + k*52*math.Pow(k, 1.2))
			p.rect(x, t, 1, 166-t, c[dark], 1)
			if p.rand() < .5 {
				p.rect(x, t+p.rand()*20, 1, (166-t)*(.25+p.rand()*.6), c[mid], 1)
			}
			if p.rand() < .2 {
				p.rect(x, t+8+p.rand()*50, 1, 5+p.rand()*22, c[lit], .55)
			}
			p.rect(x, t, 1, 2, needle, 1)
			p.rect(x, t, 1, 1, ridge, 1)
			if int(x)%9 == 0 && p.rand() < .85 {
				p.pine(x, t+2, 13+p.rand()*13, leaf, edge)
			}
		}
	}
	cliff(238, 341, 70, true)
	cliff(368, 479, 64, false)
	for _, r := range [...]struct {
		x, w float64
		ink  int
		part float64
	}{{339, 3, dark, 1}, {368, 3, lit, .35}, {342, 26, ground, 1}, {344, 22, fall, .32}, {349, 5, fall, .25}, {359, 3, fall, .3}} {
		p.rect(r.x, 70, r.w, 94, c[r.ink], r.part)
	}
	p.rect(342, 69, 26, 2, c[fall], 1)
	for range 420 {
		x, y, w := p.rand()*width, 160+p.rand()*60, p.rand()*16
		if math.Abs(x-355) < 10+(y-158)*.9 {
			p.rect(x, y, w, 1, c[fall], .42)
		} else {
			p.rect(x, y, w, 1, c[lit], .18)
		}
	}
	for _, q := range [...][3]float64{{326, 167, 13}, {381, 168, 15}, {402, 176, 9}, {309, 178, 8}, {340, 186, 6}} {
		x, y, w := q[0], q[1], q[2]
		for i := 0.0; i < w*.6; i++ {
			k := 1 - i/(w*.6)
			r := w * math.Sqrt(1-k*k)
			p.rect(x-r, y-w*.6+i, 2*r, 1, c[dark], 1)
			p.rect(x, y-w*.6+i, r, 1, c[mid], 1)
		}
		p.rect(x-w, y, 2*w, 1, c[fall], .6)
	}
	for i := range 16 {
		x := float64(236 + i*9)
		if i >= 7 {
			x = float64(424 + (i-7)*7)
		}
		p.pine(math.Floor(x+p.rand()*5), 206+p.rand()*12, 30+p.rand()*24, c[dark], needle)
	}
}

func moveWaterfall(c *palette) []mover {
	water := [3]color.NRGBA{c[sun], c[fall]}
	all := []mover{{kind: cascade, x: 342, i: 0, inks: water}, {kind: cascade, x: 355, i: 1, inks: water}}
	for i := range 14 {
		all = append(all, mover{kind: mist, i: i, inks: [3]color.NRGBA{c[fall]}})
	}
	return glints(all, 30, 250, 470, 170, 186, 355, c[lit], c[fall])
}

func paintPeaks(p *painter, c *palette, variant int) {
	at := 432.0
	if variant > 0 {
		at = 300 + 66*float64(variant-1)
	}
	p.dusk(c, .33, .54, .7)
	p.stars(130, 76)
	hang := p.hang(72)
	octagon := func(r, part float64) {
		for i := -r; i <= r; i++ {
			w := min(r, r-(math.Abs(i)-r*.41))
			p.rect(at-w, hang+i, 2*w, 1, c[sun], part)
		}
	}
	for q := 52.0; q > 18; q -= 7 {
		octagon(q, .05)
	}
	octagon(17, theme.GameSunLight)
	f, shade, bright := c[face:face+4], c[snow], c[snow+1]
	between := func(a, b point, t float64) point { return point{a.x + (b.x-a.x)*t, a.y + (b.y-a.y)*t} }
	peak := func(cx, base, w, h, lean float64) {
		top, l, r := point{cx, base - h}, point{cx - w, base}, point{cx + w, base}
		a, b := point{cx - w*.46, base - h*.5}, point{cx + w*.42, base - h*.55}
		m, k := point{cx + w*.06 + lean, base - h*.34}, point{cx - w*.03 + lean*.4, base - h*.66}
		n, o := point{cx - w*.2, base}, point{cx + w*.36, base}
		for _, t := range [...]struct {
			ink     int
			a, b, c point
		}{{1, top, a, k}, {0, a, l, n}, {1, a, n, m}, {0, a, m, k}, {2, k, m, b}, {3, top, k, b}, {3, b, m, o}, {1, m, n, o}, {2, b, o, r}} {
			p.polygon(f[t.ink], t.a, t.b, t.c)
		}
		left, right := between(top, a, .62), between(top, b, .6)
		low, high := between(top, k, .78), between(top, k, .48)
		p.polygon(shade, top, left, high)
		p.polygon(bright, top, high, right)
		p.polygon(f[2], left, low, high)
		p.polygon(shade, high, low, right)
		for i := range 31 {
			q := between(top, b, float64(i)/30)
			p.rect(q.x, q.y, 1, 1, c[lit], 1)
		}
		for i := range 31 {
			q := between(b, r, float64(i)/30)
			p.rect(q.x, q.y, 1, 1, c[lit], .7)
		}
	}
	highest := 104.0
	if p.frame == Grid {
		highest = theme.GameGridPeak
	}
	for _, q := range [...][5]float64{{270, 158, 44, 44, 0}, {446, 158, 58, 62, 5}, {398, 158, 46, 48, -4}, {338, 159, 66, highest, 6}, {293, 160, 32, 26, 0}, {386, 161, 36, 30, 3}, {470, 161, 30, 24, 0}} {
		peak(q[0], q[1], q[2], q[3], q[4])
	}
	p.polygon(shade, point{206, 164}, point{300, 157}, point{480, 159}, point{480, 170}, point{260, 172})
	p.polygon(bright, point{230, 166}, point{340, 160}, point{420, 166}, point{330, 171})
	for i, q := range [...][4]point{{{240, 176}, {300, 170}, {330, 186}, {262, 192}}, {{330, 172}, {392, 170}, {420, 184}, {346, 188}},
		{{402, 171}, {478, 172}, {480, 190}, {428, 186}}, {{262, 194}, {340, 190}, {372, 212}, {284, 216}}, {{350, 190}, {430, 188}, {456, 208}, {384, 212}}} {
		p.polygon(blend(c[ground], c[depth], .15+.12*float64(i)), q[0], q[1], q[2])
		p.polygon(blend(c[ground], c[depth], .32+.1*float64(i)), q[0], q[2], q[3])
	}
	for range 60 {
		y := 174 + p.rand()*40
		x := at - 6 - (y-160)*.3 + p.rand()*(12+(y-160)*.6)
		p.rect(x, y, 3+p.rand()*8, 1, c[sun], .4)
	}
	for i, x := range [...]float64{246, 257, 266, 276, 410, 421, 462, 470, 477} {
		top := float64(168 - 18 - i*7%12)
		for k := range 3 {
			y, w := top+float64(k*5), float64(4+k*2)
			p.polygon(f[k%2], point{x, y}, point{x - w, y + 9}, point{x + w, y + 9})
		}
		p.polygon(bright, point{x, top}, point{x - 3, top + 5}, point{x + 3, top + 5})
	}
	cabin := c[own+6]
	p.polygon(bright, point{352, 158}, point{366, 149}, point{380, 158})
	p.rect(355, 158, 22, 10, cabin, 1)
	p.rect(359, 161, 4, 4, theme.GameLamp, 1)
	p.rect(369, 160, 4, 8, theme.GameLamp, 1)
	p.rect(371, 149, 3, 5, cabin, 1)
	p.rect(356, 170, 24, 1, theme.GameLamp, .4)
}

func movePeaks(c *palette) (all []mover) {
	ink := [3]color.NRGBA{c[snow+1]}
	for i := range 9 {
		all = append(all, mover{kind: flurry, x: 238 + i*101%212, i: i, inks: ink})
	}
	for i := range 6 {
		all = append(all, mover{kind: smoke, x: 372, y: 148, i: i, inks: ink})
	}
	return all
}

type house struct{ x, y, h, n int }

var town = func() (all []house) {
	for row := 5; row >= 0; row-- {
		for i := 7 - row; i >= 0; i-- {
			n := (i*7 + row*5) % 11
			all = append(all, house{x: int(math.Round(296 + float64(i)*23 + float64(row)*11.5)), y: 161 - row*13, h: 9 + n, n: n})
		}
	}
	return all
}()

func paintHarbour(p *painter, c *palette, variant int) {
	at := 266.0
	if variant > 0 {
		at = 262 + 85*float64(variant-1)
	}
	p.dusk(c, .32, .54, .71)
	p.stars(150, 84)
	p.orb(at, 128, 14, c[sun], c[sun])
	p.clouds(22, 64, 66, c[sun])
	p.hills(158, 8, c[far], 4, .8)
	rock, window := c[dark], c[windows]
	for x := 274.0; x < width; x++ {
		h := 6 + min(1, (x-274)/70)*52 + 4*math.Sin(x/9)
		p.rect(x, 164-h*.95, 1, h, rock, 1)
	}
	for _, q := range town {
		const s = 11
		x, y, h, side := float64(q.x), float64(q.y), float64(q.h), c[own:own+3]
		if q.n%3 == 0 {
			side = c[own+3 : own+6]
		}
		for i := range s {
			d, i := float64(i/2), float64(i)
			p.rect(x-s+i, y-h-.5-d, 1, h, side[2], 1)
			p.rect(x+s-1-i, y-h-.5-d, 1, h, side[1], 1)
			p.rect(x-s+i, y-d-1, 1, 1, rock, .5)
			p.rect(x+s-1-i, y-d-1, 1, 1, rock, .5)
		}
		for i := range s + 1 {
			w := float64(2 * min(i, s-i))
			p.rect(x-w, y-h-s-1+float64(i), 2*w, 1, side[0], 1)
		}
		p.rect(x+s-1, y-h-4.5, 1, h-1, c[lit], .75)
		left, right := rock, window
		if q.n%2 > 0 {
			left = window
		}
		if q.n%4 > 0 {
			right = rock
		}
		p.rect(x-7, y-h-1, 2, 3, left, 1)
		p.rect(x+4, y-h-1, 2, 3, right, 1)
		if q.n%5 == 2 {
			p.rect(x-1, y-h-s-5, 3, 6, side[2], 1)
			p.rect(x+1, y-h-s-5, 1, 6, c[lit], 1)
		}
	}
	p.rect(272, 164, width, 3, rock, 1)
	p.rect(272, 164, width, 1, c[lit], .45)
	for x := 280.0; x < width; x += 17 {
		p.rect(x, 167, 2, 5, rock, 1)
	}
	for range 430 {
		x, y, w := p.rand()*width, 167+p.rand()*53, p.rand()*16
		if math.Abs(x-at) < 8+(y-160)*.5 {
			p.rect(x, y, w, 1, c[sun], .42)
		} else if x > 290 && p.rand() < .3 {
			p.rect(x, y, w, 1, window, .2)
		} else {
			p.rect(x, y, w, 1, c[own], .2)
		}
	}
	p.rect(286, 140, 1, 24, rock, 1)
}

func moveHarbour(c *palette) (all []mover) {
	for _, q := range town {
		if q.n%4 == 0 || q.n%2 > 0 {
			x := q.x + 4
			if q.n%2 > 0 {
				x = q.x - 7
			}
			all = append(all, mover{kind: window, x: x, y: q.y - q.h - 1, i: len(all), inks: [3]color.NRGBA{c[windows], c[dark]}})
		}
	}
	sail := [3]color.NRGBA{c[own+3], c[dark], c[lit]}
	all = append(all, mover{kind: boat, x: 252, y: 178, inks: sail}, mover{kind: boat, x: 330, y: 184, phase: 2, inks: sail})
	all = glints(all, 40, 240, 476, 170, 187, 266, c[own], c[sun])
	return twinkles(all, 10, 240, 470, 8, 60, theme.GameTwinkle)
}

func paintBridge(p *painter, c *palette, variant int) {
	at := 352.0
	if variant > 0 {
		at = 290 + 62*float64(variant-1)
	}
	p.sky(stop{0, c[sky0]}, stop{.3, c[sky1]}, stop{.52, c[sky2]}, stop{.72, c[sky3]}, stop{1, c[sky3]})
	p.stars(110, 66)
	p.orb(at, 84, 18, c[sun], c[sun])
	p.clouds(20, 50, 50, c[sun])
	p.hills(150, 14, c[far], 1, .8)
	p.hills(152, 8, c[near], 3, 1)
	for x := range width {
		top := 150.0
		if x < 300 || x > 404 {
			top = 145
		}
		p.rect(float64(x), top, 1, 158-top, c[dark], 1)
		p.rect(float64(x), top, 1, 1, c[lit], .6)
	}
	for i := 276; i <= 428; i++ {
		x, k := float64(i), float64(i-352)/76
		deck, arch, d := math.Round(112+30*k*k), 150.0, math.Abs(float64(i-352))
		if d < 36 {
			arch = math.Round(150 - math.Sqrt(36*36-d*d)*.92)
		}
		p.rect(x, deck, 1, max(0, arch-deck), c[mid], 1)
		for y := 0; y < int(arch-deck); y++ {
			if y%5 == 0 || (i+y/5*5)%11 == 0 {
				p.rect(x, deck+float64(y), 1, 1, c[dark], .8)
			}
		}
		if d < 36 && arch > deck {
			p.rect(x, arch-3, 1, 3, c[lit], .85)
			if i%6 == 0 {
				p.rect(x, arch-3, 1, 3, c[dark], 1)
			}
		}
		p.rect(x, deck-6, 1, 1, c[lit], 1)
		p.rect(x, deck, 1, 1, c[lit], 1)
		if (i-276)%8 == 0 {
			p.rect(x, deck-6, 1, 6, c[lit], 1)
		}
	}
	tree := func(x, tall, r, bend float64) {
		for h := 0.0; h < tall && h <= r*1.6; h++ {
			w := 3.0
			if h < 6 {
				w = 5
			}
			p.rect(x-2+3*math.Sin(h/13+bend), 152-h, w, 1, c[trunk], 1)
		}
		for _, l := range [...]struct {
			ink, n           int
			dx, dy, size     float64
			w, h, moreW, add float64
		}{{petal + 2, 90, 0, 3, 1, 3, 2, 4, 2}, {petal + 1, 120, 0, 0, .95, 3, 2, 4, 2}, {petal, 130, 2, -3, .85, 3, 2, 4, 2}, {sun, 22, 0, -5, .7, 2, 1, 0, 0}} {
			for range l.n {
				sin, cos := math.Sincos(p.rand() * 2 * math.Pi)
				q := math.Sqrt(p.rand()) * r * l.size
				p.rect(x+cos*q*1.25+l.dx-2, 151-r*1.75+sin*q*.72+l.dy, l.w+p.rand()*l.moreW, l.h+p.rand()*l.add, c[l.ink], 1)
			}
		}
	}
	tree(278, 60, 28, 1)
	tree(448, 70, 38, 2)
	tree(474, 60, 26, 4)
	for _, x := range [...]float64{292, 412} {
		p.rect(x, 118, 1, 20, c[trunk], 1)
		p.rect(x-2, 112, 5, 6, c[lamp], 1)
		p.rect(x-3, 111, 7, 1, c[trunk], 1)
		p.disc(x, 115, 8, c[lamp], .14)
	}
	// The mirror reads only rows above the water line.
	for y := 157; y < height; y++ {
		from := max(0, int(math.Floor(156-float64(y-157)*1.25)))
		shift := 0
		if y%4 == 0 {
			shift++
		}
		if y%7 == 0 {
			shift--
		}
		row := p.canvas.Pix[y*p.canvas.Stride:][:p.canvas.Stride]
		source := p.canvas.Pix[from*p.canvas.Stride:][:p.canvas.Stride]
		copy(row, source)
		if shift > 0 {
			copy(row[4:], source)
		} else if shift < 0 {
			copy(row, source[4:])
		}
		p.rect(0, float64(y), width, 1, c[ground], .42+.4*float64(y-157)/63)
	}
	p.rect(0, 156, width, 1, c[lit], .5)
	for range 170 {
		y := 160 + p.rand()*58
		x, w, ink := p.rand()*width, 3+p.rand()*13, c[ground]
		if p.rand() < .5 {
			ink = c[sky3]
		}
		p.rect(x, y, w, 1, ink, .2)
	}
}

func moveBridge(c *palette) (all []mover) {
	for i, x := range [...]int{268, 300, 438, 462, 284, 420, 450} {
		all = append(all, mover{kind: petals, x: x, y: 92 + i*3%8, i: i, inks: [3]color.NRGBA{c[petal], c[sun]}})
	}
	for i := range 5 {
		all = append(all, mover{kind: ring, i: i, inks: [3]color.NRGBA{c[sun]}})
	}
	return glints(all, 22, 250, 470, 160, 186, -99, c[sky3], c[sky3])
}

func paintIgloo(p *painter, c *palette, _ int) {
	shaded, brick := c[own+2], c[own+3]
	p.sky(stop{0, c[sky0]}, stop{.34, c[sky1]}, stop{.58, c[sky2]}, stop{.71, c[sky3]}, stop{.72, c[mid]}, stop{1, c[depth]})
	p.stars(210, 112)
	for _, q := range [...]struct {
		ink                 int
		base, amp, long, by float64
	}{{own + 1, 78, 12, 40, 31}, {own, 96, 15, 56, 43}} {
		for x := 60.0; x < width; x++ {
			b := q.base + q.amp*math.Sin(x/q.by) + 5*math.Sin(x/9)
			l := q.long * (.6 + .4*math.Sin(x/14+2)) * (.75 + .25*math.Sin(x/2.1))
			for i := 0.0; i < l; i += 2 {
				p.rect(x, b-i, 1, 2, c[q.ink], .34*(1-i/l)*min(1, (x-60)/170))
			}
		}
	}
	for x := range width {
		x := float64(x)
		h := 16 + 9*math.Sin(x/21+1) + 6*math.Cos(x/8)
		p.rect(x, 157-h, 1, h, c[far], 1)
		p.rect(x, 157-h, 1, 2+p.rand()*4, c[lit], .45)
	}
	for i := range 20 {
		x := 238 + float64(i)*9
		if i >= 8 {
			x = 420 + float64(i-8)*5.4
		}
		p.pine(math.Round(x), 162, 12+p.rand()*16, c[dark], c[mid])
	}
	for x := range width {
		x := float64(x)
		top := 160 + 3*math.Sin(x/40) + 2*math.Sin(x/11)
		p.rect(x, top, 1, height-top, shaded, 1)
		p.rect(x, top, 1, 2, c[lit], .7)
		p.rect(x, top+2, 1, 6, c[mid], .5)
	}
	const cx, by, r = 352.0, 172.0, 46.0
	for i := 0.0; i <= r; i++ {
		w := math.Round(math.Sqrt(r*r - i*i))
		p.rect(cx-w, by-i, 2*w, 1, c[mid], 1)
		p.rect(cx+w*.2, by-i, w*.8, 1, c[lit], .55)
		p.rect(cx-w, by-i, w*.5, 1, brick, .7)
		p.rect(cx+w-2, by-i, 2, 1, theme.GameWhite, .7)
	}
	for k := range 5 {
		up := float64(k+1) * 8.4
		w := math.Sqrt(r*r - up*up)
		p.rect(cx-w, by-up, 2*w, 1, brick, 1)
		for j := -6; j <= 6; j++ {
			q := w * math.Sin((float64(j)+float64((k+1)%2)*.5)*.26)
			p.rect(cx+q, by-up, 1, 8, brick, 1)
		}
	}
	for j := -5; j <= 5; j++ {
		p.rect(cx+r*math.Sin((float64(j)+.5)*.28), by-8, 1, 8, brick, 1)
	}
	const dx = 332.0
	arch := func(r, inset float64, ink color.NRGBA) {
		for i := 0.0; i <= r; i++ {
			w := math.Round(math.Sqrt(r*r-i*i) * .82)
			p.rect(dx-w+inset, by+2-i, max(0, 2*(w-inset)), 1, ink, 1)
		}
	}
	arch(22, 0, c[mid])
	for i := 0.0; i <= 22; i++ {
		w := math.Round(math.Sqrt(22*22-i*i) * .82)
		p.rect(dx+w-2, by+2-i, 2, 1, c[lit], 1)
		p.rect(dx-w, by+2-i, 3, 1, brick, 1)
	}
	arch(15, 0, c[warm+1])
	arch(15, 3, c[warm])
	for y := 0.0; y < 34; y++ {
		p.rect(dx-13-y*1.1, by+3+y, 26+y*1.7, 1, c[warm], .34*(1-y/34))
	}
	for range 160 {
		x, y, w, ink := 200+p.rand()*280, 176+p.rand()*44, 2+p.rand()*9, c[dark]
		if p.rand() < .4 {
			ink = c[lit]
		}
		p.rect(x, y, w, 1, ink, .22)
	}
}

func moveIgloo(c *palette) (all []mover) {
	for i := range 12 {
		x := 236 + i*20
		b := math.Round(94 + 15*math.Sin(float64(x)/43) + 5*math.Sin(float64(x)/9))
		all = append(all, mover{kind: shimmer, x: x, y: int(b), i: i, inks: [3]color.NRGBA{c[own]}})
	}
	all = append(all, mover{kind: door, inks: [3]color.NRGBA{theme.GameDoorGlow}})
	for i := range 6 {
		all = append(all, mover{kind: smoke, x: 356, y: 125, i: i, inks: [3]color.NRGBA{c[lit]}})
	}
	return twinkles(all, 16, 240, 476, 8, 60, theme.GameWhite)
}
