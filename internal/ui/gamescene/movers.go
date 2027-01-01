package gamescene

import (
	"image"
	"image/color"
	"math"

	"github.com/NickBevers/iglo-home/internal/theme"
)

type kind int

const (
	sails kind = iota
	firefly
	glint
	twinkle
	balloon
	cascade
	mist
	flurry
	smoke
	window
	boat
	petals
	ring
	shimmer
	door
	breath
	eyes
	cabin
	drift
	heron
	train
	lantern
	swell
	paperBoat
	cutout
	hung
)

// mover is one small moving part, in canvas pixels. It never changes, so
// scenes in the cache can share it between goroutines.
type mover struct {
	kind    kind
	x, y, w int
	i       int
	phase   float64
	inks    [3]color.NRGBA
	trim    [2]color.NRGBA
}

// pose is what a mover looks like at one moment. A mover is drawn again only
// when its pose changes. Level is a strength in sixteenths.
type pose struct {
	box     image.Rectangle
	x, y, n int
	level   int
}

const full = 16

func box(x, y, w, h int) image.Rectangle { return image.Rect(x, y, x+w, y+h) }

func round(v float64) int { return int(math.Round(v)) }

func level(v float64) int { return min(full, max(0, round(v*full))) }

func glints(all []mover, n, left, right, top, bottom, path int, ink, bright color.NRGBA) []mover {
	for i := range n {
		m := mover{kind: glint, x: left + i*127%(right-left), y: top + i*19%(bottom-top), w: 2 + i%8, i: i, inks: [3]color.NRGBA{ink}}
		if m.x > path-14 && m.x < path+14 {
			m.inks[0] = bright
		}
		all = append(all, m)
	}
	return all
}

func twinkles(all []mover, n, left, right, top, bottom int, ink color.NRGBA) []mover {
	for i := range n {
		x, y := left+i*37%(right-left), top+i*29%(bottom-top)
		if !behindClock(float64(x), float64(y)) {
			all = append(all, mover{kind: twinkle, x: x, y: y, i: i, inks: [3]color.NRGBA{ink}})
		}
	}
	return all
}

// The herons and the train come from behind the text, leave on the right and
// stay away for a moment. Both are in the open when animation is off.
const (
	heronFrom  = 180
	heronTrip  = 360
	heronStart = 194
	trainFrom  = -coaches * (carLong + 1)
	trainTrip  = width - trainFrom + 40
	trainStart = 346
)

// Snow and petals fall in small groups that take one step together. Single
// flakes would need far more regions than a tick may have.
const (
	flakes    = 5
	snowFall  = 196
	petalFall = 84
)

func (m *mover) at(ms float64) pose {
	i := float64(m.i)
	switch m.kind {
	case sails:
		return pose{box: box(m.x-26, m.y-26, 53, 53), n: int(ms/160) % 24}
	case firefly:
		x, y := m.x+round(7*math.Sin(ms*.0007+i*2)), m.y+round(4*math.Sin(ms*.0011+i))
		return pose{box: box(x, y, 2, 1), x: x, y: y, level: level(.5 + .5*math.Sin(ms*.003+i*2))}
	case glint:
		x := m.x + round(4*math.Sin(ms*.001+i))
		return pose{box: box(x, m.y, m.w, 1), x: x, y: m.y, level: level(.35 + .33*math.Sin(ms*.002+i))}
	case twinkle:
		return pose{box: box(m.x, m.y, 1, 1), x: m.x, y: m.y, level: level(.5 + .5*math.Cos(ms*.0016+i*1.7))}
	case balloon:
		x, y := m.x+round(3*math.Sin(ms*.00023+m.phase*2)), m.y+round(4*math.Sin(ms*.0005+m.phase))
		return pose{box: box(x-m.w, y-m.w, 2*m.w, m.w+round(float64(m.w)*1.3)+9), x: x, y: y}
	case cascade:
		// The two halves of the water take turns.
		return pose{box: box(m.x, 71, 13, 92), n: int(ms/160+i/2) * 2}
	case mist:
		k, side := frac(ms*.00016+i/14), 1.0
		if m.i%2 == 0 {
			side = -1
		}
		x, y := round(355+side*(8+k*26+float64(m.i%5*3))), round(165-k*13)
		return pose{box: box(x, y, 3, 2), x: x, y: y, level: level(.5 * (1 - k))}
	case flurry:
		n := int(ms/float64(130+m.i*7%4*20)) + m.i*71
		x, y := m.x+round(3*math.Sin(float64(n)*.045+i)), n%snowFall-20
		return pose{box: box(x-2, y, 34, 19), x: x, y: y, n: n}
	case smoke:
		k := frac(ms*.00011 + i/6)
		x, y := round(float64(m.x)+k*9+2*math.Sin(k*9)), round(float64(m.y)-k*24)
		return pose{box: box(x, y, 2, 2), x: x, y: y, level: level(.55 * (1 - k))}
	case window:
		p := pose{box: box(m.x, m.y, 2, 3)}
		if math.Sin(ms*.00035+i*2.4) > -.1 {
			p.n = 1
		}
		return p
	case boat:
		y := m.y + round(1.2*math.Sin(ms*.001+m.phase))
		return pose{box: box(m.x-8, y-16, 17, 19), y: y}
	case petals:
		n := int(ms/float64(140+m.i%3*25)) + m.i*37
		k := n % petalFall
		return pose{box: box(m.x-k/2-5, m.y+k, 26, 13), x: m.x - k/2, y: m.y + k, n: n}
	case ring:
		const life = 3600
		t := ms + i*720
		n, k := int(t/life), frac(t/life)
		r := 2 + int(k*13)
		x, y := 262+(n*83+m.i*47)%190, 170+(n*17+m.i*11)%16
		h := round(float64(r) * .32)
		return pose{box: box(x-r, y-h, 2*r+1, 2*h+1), x: x, y: y, n: r, level: level(.6 * (1 - k))}
	case shimmer:
		return pose{box: box(m.x, m.y-36, 3, 36), n: round(24 * (.17 + .17*math.Sin(ms*.0011+i*1.9)))}
	case breath:
		k := math.Mod(ms+i*160, 5200) / 1500
		if k >= 1 {
			return pose{box: box(m.x, m.y, 2, 2)}
		}
		x, y := round(float64(m.x)-k*12-i*.6), round(float64(m.y)-k*9)+m.i%2
		return pose{box: box(x, y, 2, 2), x: x, y: y, level: level(.62 * (1 - k))}
	case eyes:
		p := pose{box: box(m.x, m.y, 4, 1)}
		if k := math.Mod(ms+m.phase, 7600); k < 2600 && (k <= 1200 || k >= 1360) {
			p.level = 15
		}
		return p
	case cabin:
		return pose{box: box(273, 165, 9, 4), level: level(.3 + .2*math.Sin(ms*.003) + .1*math.Sin(ms*.0083))}
	case drift:
		x := round(200 + math.Mod(i*53+ms*.0035*(1+float64(m.i%3)*.4), 150))
		return pose{box: box(x, m.y, 26, 1), x: x, y: m.y, level: 5}
	case heron:
		x := heronFrom + (heronStart+int(ms/theme.GameHeronStep))%heronTrip - m.x
		y := m.y + round(2*math.Sin(ms*.0006+i))
		return pose{box: box(x-4, y-2, 9, 4), x: x, y: y, n: int(ms/theme.GameHeronWing+i*1.5) % 4}
	case train:
		x := trainFrom + (trainStart+int(ms/theme.GameTrainStep))%trainTrip
		return pose{box: box(x, m.y, coaches*(carLong+1), 9), x: x, y: m.y}
	case lantern:
		// All of them follow the same wind, one after the other.
		sway := round(1.3 * math.Sin(ms*theme.GameLanternSway+i*.7))
		return pose{box: box(m.x-m.w-1, m.y, 2*m.w+3, 2*m.w+4), x: m.x + sway, y: m.y, level: 11 + round(2*math.Sin(ms*theme.GameLanternGlow+i*2.3))}
	case swell:
		// The layers slide against each other, and the front one goes furthest.
		s := swells[m.i]
		x := round(float64(s.slide) * math.Sin(ms*theme.GameSwellSlide+i*2.2))
		return pose{box: box(stageLeft, m.y-1, stageRight-stageLeft, s.cut+1), x: x}
	case paperBoat:
		x, y := m.x+round(26*math.Sin(ms*theme.GameSwellSlide*.8)), m.y+round(1.4*math.Sin(ms*.0009))
		return pose{box: box(x-17, y-19, 35, 22), x: x, y: y}
	case cutout:
		x := m.x + round(float64(13-3*m.i)*math.Sin(ms*theme.GameSwellSlide*.7+i*2))
		return pose{box: box(x-m.w, m.y-m.w/2, 2*m.w+1, m.w/2+5), x: x, y: m.y}
	case hung:
		return pose{box: box(m.x-4, m.y-4, 9, 9), n: 1 + round(3*math.Abs(math.Cos(ms*.0004+i*1.3)))}
	default: // door
		return pose{box: box(325, 161, 14, 13), level: level(.18 + .14*math.Sin(ms*.004) + .1*math.Sin(ms*.0071))}
	}
}

func frac(v float64) float64 { return v - math.Floor(v) }

func (m *mover) draw(p *pen, at pose) {
	x, y, ink := at.x, at.y, m.inks[0]
	switch m.kind {
	case sails:
		m.drawSails(p, at.n)
	case firefly:
		p.rect(x, y, 2, 1, ink, at.level)
	case glint:
		p.rect(x, y, m.w, 1, ink, at.level)
	case twinkle:
		p.rect(x, y, 1, 1, ink, at.level)
	case balloon:
		m.drawBalloon(p, x, y)
	case cascade:
		for i := range 23 {
			from := 71 + (i*i*29+i*53+m.i*37+at.n*(3+i%3))%92
			p.rect(m.x+i*5%13, from, 1, min(4+i%7, 163-from), ink, 8+i%4*2)
		}
		for i := range 8 {
			p.rect(m.x+(i*5+at.n*3)%12, 155+(i*5+at.n)%8, 1, 1, m.inks[1], 14)
		}
	case mist:
		p.rect(x, y, 3, 2, ink, at.level)
	case flurry:
		for k := range flakes {
			size, strength := 1, 11
			if (k+m.i)%4 == 0 {
				size, strength = 2, 14
			}
			sway := round(1.4 * math.Sin(float64(at.n)*.12+float64(k*2)))
			p.rect(x+k*13%29+sway, y+(k*7+m.i*3)%17, size, size, ink, strength)
		}
	case smoke, breath:
		p.rect(x, y, 2, 2, ink, at.level)
	case eyes:
		p.rect(m.x, m.y, 1, 1, ink, at.level)
		p.rect(m.x+3, m.y, 1, 1, ink, at.level)
	case cabin:
		p.rect(273, 165, 4, 4, ink, at.level)
		p.rect(279, 165, 3, 4, ink, at.level)
	case drift:
		p.rect(x, y, 26, 1, ink, at.level)
	case window:
		p.rect(m.x, m.y, 2, 3, m.inks[1-at.n], full)
	case boat:
		p.rect(m.x-8, y-1, 17, 1, m.inks[2], full)
		for i := 1; i < 4; i++ {
			p.rect(m.x-8+i, y-1+i, 17-2*i, 1, m.inks[1], full)
		}
		p.rect(m.x, y-16, 1, 15, m.inks[1], full)
		for i := range 12 {
			p.rect(m.x+1, y-14+i, 1+i*3/5, 1, ink, full)
		}
	case petals:
		for k := range 4 {
			sway := round(2 * math.Sin(float64(at.n)*.17+float64(k*2+m.i)))
			tint := ink
			if (k+m.i)%4 == 0 {
				tint = m.inks[1]
			}
			p.rect(x-3+k*11%19+2+sway, y+(k*5+m.i)%13, 2, 1, tint, 14)
		}
	case ring:
		var last image.Point
		for turn := 0.0; turn < 2*math.Pi; turn += .12 {
			sin, cos := math.Sincos(turn)
			q := image.Pt(round(float64(x)+float64(at.n)*cos), round(float64(y)+float64(at.n)*.32*sin))
			if q != last {
				p.rect(q.X, q.Y, 1, 1, ink, at.level)
			}
			last = q
		}
	case shimmer:
		for k := 0; k < 34; k += 6 {
			p.blend(m.x, m.y-k-6, 3, 6, ink, at.n*255*(34-k)/(24*34))
		}
	case heron:
		tip := [...]int{-2, 0, 1, 0}[at.n]
		p.rect(x-1, y, 3, 1, ink, full)
		for _, wing := range [...]int{-1, 1} {
			p.rect(x+2*wing, y+tip/2, 1, 1, ink, full)
			p.rect(x+3*wing, y+tip, 1, 1, ink, full)
		}
	case train:
		for k := range coaches {
			left := x + k*(carLong+1)
			p.rect(left, y, carLong, 7, ink, full)
			p.rect(left, y, carLong, 1, m.trim[1], full)
			p.rect(left, y+5, carLong, 1, m.inks[2], full)
			p.rect(left+2, y+7, 6, 2, m.trim[0], full)
			p.rect(left+carLong-8, y+7, 6, 2, m.trim[0], full)
			for i := 2; i+3 < carLong; i += 5 {
				p.rect(left+i, y+2, 3, 2, m.inks[1], full)
			}
		}
	case lantern:
		p.rect(m.x, y, 1, 1, m.inks[2], full)
		p.rect(x-m.w/2, y+1, m.w/2*2+1, 1, m.inks[2], full)
		for i := range 2*m.w + 1 {
			off := float64(i-m.w) / (float64(m.w) + .5)
			half := round(float64(m.w) * math.Sqrt(1-off*off*.8))
			p.rect(x-half, y+2+i, 2*half+1, 1, ink, full)
			if i%2 == 0 || m.w < 3 {
				p.rect(x-half/2, y+2+i, half/2*2+1, 1, m.inks[1], at.level)
			}
		}
		p.rect(x-m.w/2, y+3+2*m.w, m.w/2*2+1, 1, m.inks[2], full)
	case swell:
		s, rim := swells[m.i], m.inks[1]
		crest := func(x int) int {
			return round(float64(s.cut-1) * math.Abs(math.Sin(math.Pi*float64(x+at.x)/float64(s.apart))))
		}
		first := max(stageLeft, p.clip.Min.X/scale)
		for x, last := first, min(stageRight, (p.clip.Max.X+scale-1)/scale); x < last; {
			down, w := crest(x), 1
			for x+w < last && crest(x+w) == down {
				w++
			}
			p.rect(x, m.y+down-1, w, 1, m.inks[2], 6)
			p.rect(x, m.y+down+1, w, s.cut-down-1, ink, full)
			p.rect(x, m.y+down, w, 1, rim, full)
			x += w
		}
	case paperBoat:
		// A folded boat: the sail in the middle and the two sides of the hull.
		for i := range 15 {
			p.rect(x-i*2/3, y-19+i, i*2/3+1, 1, ink, full)
			p.rect(x+1, y-19+i, i*2/3, 1, m.inks[1], full)
		}
		for i := range 7 {
			p.rect(x-17+i, y-4+i, 35-2*i, 1, ink, full)
			p.rect(x+1, y-4+i, max(0, 17-i*2), 1, m.inks[1], full)
		}
		p.rect(x-14, y-5, 28, 1, m.inks[2], 5)
	case cutout:
		// Three round tops on a flat base.
		big, small := m.w/2, m.w/3
		for _, top := range [...][2]int{{x - m.w/8, big}, {x - m.w + small, small}, {x + m.w - small, small}} {
			for i := range top[1] + 1 {
				w := round(math.Sqrt(float64(top[1]*top[1] - i*i)))
				p.rect(top[0]-w, y-i, 2*w, 1, ink, full)
			}
		}
		p.rect(x-m.w+1, y+1, 2*m.w-1, 2, m.inks[1], full)
		p.rect(x-m.w+2, y+3, 2*m.w-3, 1, m.inks[2], 4)
	case hung:
		// It turns on its thread, so it grows narrow and wide again.
		for i := -4; i <= 4; i++ {
			w := 0
			if i == 0 {
				w = at.n
			} else if i == -1 || i == 1 {
				w = at.n / 2
			}
			p.rect(m.x-w, m.y+i, 2*w+1, 1, ink, full)
		}
	case door:
		glow := ink
		p.rect(325, 164, 14, 10, glow, at.level)
		p.rect(328, 161, 8, 3, glow, at.level)
	}
}

// drawSails looks up each pixel around the hub in the frame of its blade.
func (m *mover) drawSails(p *pen, n int) {
	sin, cos := math.Sincos(float64(n) * 2 * math.Pi / 96)
	for dy := -26; dy <= 26; dy++ {
		for dx := -26; dx <= 26; dx++ {
			x, y := float64(dx)*cos+float64(dy)*sin, float64(dy)*cos-float64(dx)*sin
			for range 4 {
				if x >= 2 && x < 25 && y >= -.5 && y < 6.5 && (x >= 7 || y < 1) {
					ink := m.inks[1]
					if y < .8 {
						ink = m.inks[0]
					} else if int(x)%4 == 0 || y > 5.3 {
						ink = m.inks[2]
					}
					p.rect(m.x+dx, m.y+dy, 1, 1, ink, full)
					break
				}
				x, y = y, -x
			}
		}
	}
	p.rect(m.x-1, m.y-1, 3, 3, m.inks[2], full)
}

func (m *mover) drawBalloon(p *pen, x, y int) {
	r := float64(m.w)
	for i := -m.w; i <= int(r*1.3); i++ {
		v := float64(i)
		w := r * math.Cos(v/r*1.02)
		if i < 0 {
			w = math.Sqrt(r*r - v*v)
		}
		half := max(2, round(w))
		for q := -half; q < half; q++ {
			ink := m.inks[1]
			if int((float64(q)/float64(half)+1)*2.999)%2 > 0 {
				ink = m.inks[0]
			}
			if q == half-1 {
				ink = blend(ink, m.inks[2], .8)
			} else if float64(q) < -float64(half)*.35 {
				ink = blend(ink, m.trim[0], .38)
			}
			p.rect(x+q, y+i, 1, 1, ink, full)
		}
	}
	end := y + round(r*1.3)
	p.rect(x-3, end+1, 1, 4, m.trim[0], full)
	p.rect(x+2, end+1, 1, 4, m.trim[0], full)
	p.rect(x-3, end+5, 6, 4, m.trim[0], full)
	p.rect(x+1, end+5, 2, 4, m.trim[1], 13)
	p.rect(x-1, end+2, 2, 2, m.inks[2], 13)
}

// pen draws canvas pixels on the screen, under the veil, inside clip. It
// touches only canvas pixels whose flags match want.
type pen struct {
	dst   *image.RGBA
	clip  image.Rectangle // screen pixels
	flags *[width * height]uint8
	want  uint8
	veil  *[width * height]uint8
	lift  int
}

func (p *pen) rect(x, y, w, h int, ink color.NRGBA, level int) {
	p.blend(x, y, w, h, ink, level*255/full)
}

func (p *pen) blend(x, y, w, h int, ink color.NRGBA, strength int) {
	if strength <= 0 {
		return
	}
	y -= p.lift
	left, right := max(x, p.clip.Min.X/scale), min(x+w, (p.clip.Max.X+scale-1)/scale)
	for y, end := max(y, p.clip.Min.Y/scale), min(y+h, (p.clip.Max.Y+scale-1)/scale, height); y < end; y++ {
		for x := left; x < right; x++ {
			at := y*width + x
			if p.flags[at]&(open|fresh) != p.want {
				continue
			}
			shown := int(p.veil[at])
			dark := theme.EventInk
			seen := color.NRGBA{R: under(ink.R, dark.R, shown), G: under(ink.G, dark.G, shown), B: under(ink.B, dark.B, shown)}
			block := box(x*scale, y*scale, scale, scale).Intersect(p.clip)
			first := p.dst.Pix[p.dst.PixOffset(block.Min.X, block.Min.Y):][:4*block.Dx()]
			for i := 0; i < len(first); i += 4 {
				mix(first[i:i+4], seen, strength)
			}
			for row := block.Min.Y + 1; row < block.Max.Y; row++ {
				copy(p.dst.Pix[p.dst.PixOffset(block.Min.X, row):], first)
			}
		}
	}
}

func under(ink, cover uint8, shown int) uint8 {
	return uint8((int(ink)*shown + int(cover)*(255-shown)) / 255)
}
