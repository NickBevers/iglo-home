package gamescene

import (
	"image"
	"image/color"
	"math"
	"sync/atomic"

	"github.com/NickBevers/iglo-home/internal/theme"
)

const (
	width  = theme.EventCanvasWidth
	height = theme.EventCanvasHeight
	scale  = theme.EventScale
)

// painter draws the still layer. A fixed seed gives the same scene each time.
type painter struct {
	canvas *image.RGBA
	seed   int64
	stop   *atomic.Bool
	frame  Frame
}

// hang gives the height of a sun or moon. On a grid page it hangs below the
// date and the clock.
func (p *painter) hang(y float64) float64 {
	if p.frame == Grid {
		return theme.GameGridSun
	}
	return y
}

func (p *painter) rand() float64 {
	p.seed = p.seed * 16807 % 2147483647
	return float64(p.seed) / 2147483647
}

func (p *painter) rect(x, y, w, h float64, ink color.NRGBA, part float64) {
	if p.stop != nil && p.stop.Load() {
		return
	}
	left, top := int(math.Floor(x)), int(math.Floor(y))
	area := image.Rect(left, top, left+int(math.Ceil(w)), top+int(math.Ceil(h))).Intersect(p.canvas.Rect)
	strength := int(255*min(1, max(0, part)) + .5)
	for y := area.Min.Y; y < area.Max.Y; y++ {
		row := p.canvas.Pix[p.canvas.PixOffset(area.Min.X, y):][:4*area.Dx()]
		for i := 0; i < len(row); i += 4 {
			mix(row[i:i+4], ink, strength)
		}
	}
}

// mix covers an opaque pixel with ink at a strength from 0 to 255.
func mix(pixel []uint8, ink color.NRGBA, strength int) {
	keep := 255 - strength
	pixel[0] = uint8((int(pixel[0])*keep + int(ink.R)*strength + 127) / 255)
	pixel[1] = uint8((int(pixel[1])*keep + int(ink.G)*strength + 127) / 255)
	pixel[2] = uint8((int(pixel[2])*keep + int(ink.B)*strength + 127) / 255)
	pixel[3] = 255
}

func blend(a, b color.NRGBA, part float64) color.NRGBA {
	channel := func(a, b uint8) uint8 { return uint8(math.Round(float64(a) + (float64(b)-float64(a))*part)) }
	return color.NRGBA{R: channel(a.R, b.R), G: channel(a.G, b.G), B: channel(a.B, b.B), A: 255}
}

type stop struct {
	at  float64
	ink color.NRGBA
}

func (p *painter) sky(stops ...stop) {
	for y := range height {
		at, i := (float64(y)+.5)/height, 1
		for i < len(stops)-1 && at > stops[i].at {
			i++
		}
		from, to := stops[i-1], stops[i]
		p.rect(0, float64(y), width, 1, blend(from.ink, to.ink, min(1, max(0, (at-from.at)/(to.at-from.at)))), 1)
	}
}

// behindClock keeps stars away from the date and the clock.
func behindClock(x, y float64) bool {
	return x > 296 && x < 460 && (y > 12 && y < 34 || y > 42 && y < 64)
}

func (p *painter) stars(n int, below float64) {
	for i := range n {
		x, y := p.rand()*width, p.rand()*below
		if behindClock(x, y) {
			continue
		}
		p.rect(x, y, 1, 1, theme.GameStar, .5)
		if i%11 == 0 {
			p.rect(x-1, y, 3, 1, theme.GameWhite, 1)
			p.rect(x, y-1, 1, 3, theme.GameWhite, 1)
		}
	}
}

func (p *painter) disc(x, y, r float64, ink color.NRGBA, part float64) {
	for i := -r; i <= r; i++ {
		w := math.Round(math.Sqrt(r*r - i*i))
		p.rect(x-w, y+i, 2*w, 1, ink, part)
	}
}

func (p *painter) orb(x, y, r float64, ink, halo color.NRGBA) {
	for q := r + 35; q > r; q -= 5 {
		p.disc(x, y, q, halo, .045)
	}
	p.disc(x, y, r, ink, theme.GameSunLight)
}

func (p *painter) clouds(n int, top, depth float64, ink color.NRGBA) {
	if p.frame == Grid {
		top = max(top, theme.GameGridCloud)
	}
	for range n {
		x, y := p.rand()*width, top+p.rand()*depth
		for range 13 {
			p.rect(x+p.rand()*56, y+p.rand()*5, p.rand()*34, 1+p.rand()*2, ink, .12)
		}
	}
}

func (p *painter) hills(base, h float64, ink color.NRGBA, phase, part float64) {
	for x := range width {
		x := float64(x)
		top := math.Floor(base - h - h*.55*math.Sin(x/h*.9+phase) - h*.5*math.Cos(x/31+phase) - p.rand()*2)
		p.rect(x, top, 1, base-top+1, ink, part)
	}
}

// polygon fills an outline of at most eight corners.
func (p *painter) polygon(ink color.NRGBA, corners ...point) {
	low, high := corners[0].y, corners[0].y
	for _, c := range corners {
		low, high = min(low, c.y), max(high, c.y)
	}
	for y := math.Ceil(low); y <= high; y++ {
		var cuts [8]float64
		n := 0
		for i, a := range corners {
			b := corners[(i+1)%len(corners)]
			if (a.y <= y) == (b.y <= y) {
				continue
			}
			x := a.x + (y-a.y)/(b.y-a.y)*(b.x-a.x)
			at := n
			for ; at > 0 && cuts[at-1] > x; at-- {
				cuts[at] = cuts[at-1]
			}
			cuts[at] = x
			n++
		}
		for i := 0; i+1 < n; i += 2 {
			left := math.Round(cuts[i])
			p.rect(left, y, max(1, math.Round(cuts[i+1])-left), 1, ink, 1)
		}
	}
}

// pine takes an edge without colour when no light falls on it.
func (p *painter) pine(x, base, h float64, ink, edge color.NRGBA) {
	p.rect(x, base-2, 1, 3, ink, 1)
	for i := range int(math.Ceil(h)) {
		w, y := math.Floor(float64(i%5)*.7+float64(i)*.24), base-h+float64(i)
		p.rect(x-w, y, 2*w+1, 1, ink, 1)
		if edge.A > 0 && w > 0 {
			p.rect(x+w, y, 1, 1, edge, .8)
		}
	}
}

// veils hold how much of the scene shows through, from 0 to 255.
var veils = func() (all [frames][width * height]uint8) {
	for y := range height {
		down := (float64(y) + .5) / height
		top := 1 - theme.EventVeilTopDark*max(0, 1-down/theme.EventVeilTop)
		rows := [frames]float64{
			Page: min(1, (1-down)/theme.EventVeilBottom) * top,
			Grid: min(1, max(0, float64(theme.GameGridEnd-y)/theme.GameGridFade)) * top,
		}
		for x := range width {
			light := 1 - sideVeil((float64(x)+.5)/width)
			for f, row := range rows {
				all[f][y*width+x] = uint8(255 * row * light)
			}
		}
	}
	return all
}()

func sideVeil(at float64) float64 {
	stops := theme.GameVeil
	for i := 1; i < len(stops); i++ {
		if from, to := stops[i-1], stops[i]; at < to.At {
			return from.Dark + (to.Dark-from.Dark)*max(0, at-from.At)/(to.At-from.At)
		}
	}
	return 0
}

// finish lifts the scene for its frame and lays the veil over it.
func (p *painter) finish(f Frame) {
	pix, stride := p.canvas.Pix, p.canvas.Stride
	if lift := f.lift(); lift > 0 {
		copy(pix, pix[lift*stride:])
	}
	ink := color.NRGBA(theme.EventInk)
	for i, light := range &veils[f] {
		mix(pix[4*i:4*i+4], ink, 255-int(light))
	}
}
