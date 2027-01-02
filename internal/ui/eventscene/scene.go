package eventscene

import (
	"image"
	"image/color"
	"math"
	"strings"
	"time"
	"unicode"

	"github.com/NickBevers/iglo-home/internal/theme"
)

const (
	canvasWidth  = theme.EventCanvasWidth
	canvasHeight = theme.EventCanvasHeight
	scale        = theme.EventScale
	horizon      = 157
	moonX, moonY = 390, 73
	glints       = 99
	twinkles     = 16
	fireflies    = 27
	fireflyBands = 3
)

// look is the scenery of one event. An event that is not known gets azure.
type look int

const (
	mystic look = iota
	aurora
	seaMap
	azure
	dusk
	forest
	starry
	ribbons
	lake
	sunset
	pink
	cottage
	looks
)

var palettes = [looks]*theme.EventPalette{&theme.EventMystic, &theme.EventAurora, &theme.EventSeaMap, &theme.EventAzure,
	&theme.EventDusk, &theme.EventForest, &theme.EventStarry, &theme.EventRibbons, &theme.EventLake, &theme.EventSunset, &theme.EventPink,
	&theme.EventCottage}

// peaks are the heights of the two highest rocks.
var peaks = [azure + 1][2]int{{62, 103}, {21, 31}, {21, 45}, {34, 24}}

func lookOf(event Event) look {
	switch event.Group {
	case Pokemon:
		return meadowOf(event.ID)
	case Eggs:
		return cottage
	}
	key := letters(event.ID + event.Title)
	for i, name := range [...]string{"mystic", "aurora", "seamap"} {
		if strings.Contains(key, name) {
			return look(i)
		}
	}
	return azure
}

func letters(name string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) {
			return unicode.ToLower(r)
		}
		return -1
	}, name)
}

// veil holds how much of the scene shows through, from 0 to 255.
var veil = func() (light [canvasWidth * canvasHeight]uint8) {
	for y := range canvasHeight {
		down := (float64(y) + 0.5) / canvasHeight
		row := min(1, (1-down)/theme.EventVeilBottom) * (1 - theme.EventVeilTopDark*max(0, 1-down/theme.EventVeilTop))
		for x := range canvasWidth {
			light[y*canvasWidth+x] = uint8(255 * row * (1 - sideVeil((float64(x)+0.5)/canvasWidth)))
		}
	}
	return light
}()

func sideVeil(at float64) float64 {
	stops := theme.EventVeil
	for i := 1; i < len(stops); i++ {
		if from, to := stops[i-1], stops[i]; at < to.At {
			return from.Dark + (to.Dark-from.Dark)*max(0, at-from.At)/(to.At-from.At)
		}
	}
	return 0
}

// painter draws the still layer. Its fixed seed gives the same scene each time.
type painter struct {
	canvas *image.RGBA
	seed   int64
}

func (p *painter) rand() float64 {
	p.seed = p.seed * 16807 % 2147483647
	return float64(p.seed) / 2147483647
}

func (p *painter) rect(x, y, w, h float64, ink color.NRGBA) {
	left, top := int(math.Floor(x)), int(math.Floor(y))
	area := image.Rect(left, top, left+int(math.Ceil(w)), top+int(math.Ceil(h))).Intersect(p.canvas.Bounds())
	for y := area.Min.Y; y < area.Max.Y; y++ {
		for x := area.Min.X; x < area.Max.X; x++ {
			at := p.canvas.PixOffset(x, y)
			mix(p.canvas.Pix[at:at+4], color.RGBA{R: ink.R, G: ink.G, B: ink.B}, int(ink.A))
		}
	}
}

// mix covers an opaque pixel with ink at a strength from 0 to 255.
func mix(pixel []uint8, ink color.RGBA, strength int) {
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

func paintStill(l look) *image.RGBA {
	p := &painter{canvas: image.NewRGBA(image.Rect(0, 0, canvasWidth, canvasHeight)), seed: 331}
	hues := palettes[l]
	stops := [...]struct {
		at  float64
		ink color.NRGBA
	}{{0, hues.Sky[0]}, {.34, hues.Sky[1]}, {.54, hues.Sky[2]}, {.69, hues.Sky[3]}, {.70, hues.Sea[0]}, {1, hues.Sea[1]}}
	for y := range canvasHeight {
		at, i := (float64(y)+0.5)/canvasHeight, 1
		for at > stops[i].at {
			i++
		}
		from, to := stops[i-1], stops[i]
		p.rect(0, float64(y), canvasWidth, 1, blend(from.ink, to.ink, (at-from.at)/(to.at-from.at)))
	}
	for i := range 180 {
		x, y := p.rand()*canvasWidth, p.rand()*109
		p.rect(x, y, 1, 1, theme.EventStar)
		if i%11 == 0 {
			p.rect(x-1, y, 3, 1, theme.EventBrightStar)
			p.rect(x, y-1, 1, 3, theme.EventBrightStar)
		}
	}
	for r := 56; r >= 21; r -= 5 {
		ink := theme.EventMoonHalo
		if r == 21 {
			ink = theme.EventMoon
		}
		for y := -r; y <= r; y++ {
			w := math.Round(math.Sqrt(float64(r*r - y*y)))
			p.rect(moonX-w, float64(moonY+y), 2*w, 1, ink)
		}
	}
	for range 28 {
		x, y := p.rand()*canvasWidth, moonY+p.rand()*74
		for range 13 {
			p.rect(x+p.rand()*56, y+p.rand()*5, p.rand()*34, 1+p.rand()*2, theme.EventCloud)
		}
	}
	switch {
	case l == cottage:
		p.meadow(l)
		p.cottage()
	case l > azure:
		p.meadow(l)
	default:
		p.sea(l)
	}
	for i, light := range veil {
		mix(p.canvas.Pix[4*i:4*i+4], theme.EventInk, 255-int(light))
	}
	return p.canvas
}

func (p *painter) sea(l look) {
	for j, ink := range [...]color.NRGBA{theme.EventFarHills, theme.EventNearHills} {
		for x := range canvasWidth {
			h := 7 + 5*math.Sin(float64(x)/11+float64(j*5)) + 6*math.Cos(float64(x)/31) + p.rand()*3
			p.rect(float64(x), 149-h+float64(j*6), 1, h+3, ink)
		}
	}
	p.peak(l, 318, horizon, 48, peaks[l][0])
	p.peak(l, 343, horizon, 53, peaks[l][1])
	p.peak(l, 370, 159, 36, 33)
	p.peak(l, 322, 160, 50, 27)
	p.peak(l, 283, 160, 24, 16)
	p.peak(l, 409, 159, 16, 12)
	for range 430 {
		y, x := 155+p.rand()*65, p.rand()*canvasWidth
		ink := theme.EventSeaLight
		if math.Abs(x-moonX-1) < (y-146)*.45 {
			ink = theme.EventMoonPath
		}
		p.rect(x, y, p.rand()*17, p.rand()*1.4, ink)
	}
}

// peak draws irregular basalt columns, with evening light on the right.
func (p *painter) peak(l look, cx, base, w, h int) {
	jag := 0.0
	for x := -w; x <= w; x++ {
		if p.rand() < .24 {
			jag = p.rand() * .12
		}
		z := max(2, math.Floor(float64(h)*math.Pow(1-math.Abs(float64(x)/float64(w)), 1.4)+float64(h)*jag))
		at, top := float64(cx+x), float64(base)-z
		p.rect(at, top, 1, z, theme.EventRock)
		if x > 0 || p.rand() < .16 {
			p.rect(at, top, 1, z*(.25+p.rand()*.6), theme.EventRockLight)
		}
		edge := theme.EventRockEdge
		if x > 0 {
			p.rect(at, top, 1, p.rand()*6, theme.EventRockSpray)
			edge = palettes[l].Ridge
		}
		p.rect(at, top, 1, 1, edge)
		if l == seaMap {
			p.rect(at, top-5*p.rand(), 1, 7, theme.EventRockGreen)
		}
	}
}

// restore copies the still scene over area, in blocks of one canvas pixel.
func restore(dst, still *image.RGBA, area image.Rectangle) {
	area = area.Intersect(dst.Bounds())
	for y := area.Min.Y; y < area.Max.Y; y++ {
		row := dst.Pix[dst.PixOffset(area.Min.X, y):][:4*area.Dx()]
		if y > area.Min.Y && (y%scale != 0 || y > canvasHeight*scale) {
			copy(row, dst.Pix[dst.PixOffset(area.Min.X, y-1):])
			continue
		}
		if y >= canvasHeight*scale {
			for i := 0; i < len(row); i += 4 {
				row[i], row[i+1], row[i+2], row[i+3] = theme.EventInk.R, theme.EventInk.G, theme.EventInk.B, 255
			}
			continue
		}
		source := still.Pix[y/scale*still.Stride:][:still.Stride]
		for i := 0; i < len(row); i += 4 {
			copy(row[i:i+4], source[(area.Min.X+i/4)/scale*4:])
		}
	}
}

// light is one moving reflection, firefly or twinkling star, in canvas pixels.
// Its slot covers every place it can take.
type light struct {
	x, y, width int
	drift, rise int
	band        int // drifting lights of one band share a region
	phase       float64
	base, swing float64
	ink         color.RGBA
	slot        image.Rectangle
}

const drift = 4

// lightsOf has the lights of the sea and those of the land.
func lightsOf(l look) []light {
	if l > azure {
		return landLights
	}
	return seaLights
}

var seaLights = func() []light {
	all := make([]light, glints)
	for i := range glints {
		n := i + 1
		l := light{x: n * 127 % canvasWidth, y: 158 + n*19%57, width: 2 + n%10, drift: drift,
			phase: float64(n), base: .35, swing: .33, ink: color.RGBA(theme.EventGlint)}
		if l.x > moonX-16 && l.x < moonX+16 {
			l.ink = color.RGBA(theme.EventMoonGlint)
		}
		l.band = l.y
		all[i] = l
	}
	return withStars(all)
}()

var landLights = func() []light {
	all := make([]light, fireflies)
	for i := range all {
		band := i % fireflyBands
		all[i] = light{x: 246 + i*67%216, y: 126 + band*18 + i*5%9, width: 1, drift: drift, rise: 3, band: band,
			phase: float64(i) * 1.7, base: .5, swing: .5, ink: color.RGBA(theme.EventFirefly)}
	}
	return withStars(all)
}()

func withStars(all []light) []light {
	for i := range twinkles {
		// A cosine is a sine that starts a quarter turn ahead.
		all = append(all, light{x: 220 + i*37%254, y: 30 + i*29%64, width: 1,
			phase: float64(i) + math.Pi/2, base: .5, swing: .5, ink: color.RGBA(theme.EventTwinkle)})
	}
	for i := range all {
		l := &all[i]
		slot := image.Rect(l.x-l.drift, l.y-l.rise, l.x+l.drift+l.width, l.y+l.rise+1).Intersect(image.Rect(0, 0, canvasWidth, canvasHeight))
		l.slot = image.Rectangle{Min: slot.Min.Mul(scale), Max: slot.Max.Mul(scale)}
	}
	return all
}

// draw lays the light over a slot that shows the still scene.
func (l *light) draw(dst *image.RGBA, at time.Duration) {
	ms := float64(at) / float64(time.Millisecond)
	strength := int(255 * (l.base + l.swing*math.Sin(ms*.002+l.phase)))
	left := l.x
	if l.drift > 0 {
		left += int(math.Round(float64(l.drift) * math.Sin(ms*.001+l.phase)))
	}
	line := l.y
	if l.rise > 0 {
		line += int(math.Round(float64(l.rise) * math.Sin(ms*.0007+2*l.phase)))
	}
	from, to := max(left*scale, l.slot.Min.X), min((left+l.width)*scale, l.slot.Max.X)
	if from >= to {
		return
	}
	first := dst.PixOffset(from, line*scale)
	row := dst.Pix[first:][:4*(to-from)]
	for x := from / scale; x < to/scale; x++ {
		block := row[(x*scale-from)*4:][:4*scale]
		// The veil lies over the light too.
		ink, shown := l.ink, int(veil[line*canvasWidth+x])
		mix(block[:4], color.RGBA{R: under(ink.R, theme.EventInk.R, shown), G: under(ink.G, theme.EventInk.G, shown),
			B: under(ink.B, theme.EventInk.B, shown)}, strength)
		for i := 4; i < len(block); i *= 2 {
			copy(block[i:], block[:i])
		}
	}
	for y := 1; y < scale; y++ {
		copy(dst.Pix[first+y*dst.Stride:], row)
	}
}

func under(ink, cover uint8, shown int) uint8 {
	return uint8((int(ink)*shown + int(cover)*(255-shown)) / 255)
}
