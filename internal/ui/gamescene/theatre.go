package gamescene

import (
	"image/color"
	"math"

	"github.com/NickBevers/iglo-home/internal/theme"
)

const (
	waves  = own     // theatre, four layers
	card   = own + 4 // theatre
	folded = own + 5 // theatre
	trim   = own + 6 // theatre
)

// The stage lies between two curtains. Below the cords they hang straight, so
// the waves end at the cloth.
const (
	stageLeft  = 246
	stageRight = 450
	cordY      = 108.0
	stageFloor = 172.0
	horizon    = 122.0 // the front of the first layer of the sea covers it
)

// swells are the layers of the sea, from back to front: the top of the crests,
// how deep they are cut, how far apart they stand and how far they slide.
var swells = [...]struct{ top, cut, apart, slide int }{{116, 5, 14, 8}, {127, 6, 19, 12}, {139, 7, 25, 17}, {153, 8, 33, 24}}

// paintTheatre is a paper theatre. Its sky is a stack of rings, its sea a row of
// layers, and each one drops a shadow on the one behind it.
func paintTheatre(p *painter, c *palette, variant int) {
	at := [...]float64{352, 318, 338, 384}[variant]
	p.rect(0, 0, width, height, c[sky0], 1)
	rings := [...]struct {
		r   float64
		ink color.NRGBA
	}{{148, blend(c[sky0], c[sky1], .5)}, {112, c[sky1]}, {82, blend(c[sky1], c[sky2], .5)}, {57, c[sky2]}, {36, c[sky3]}}
	for _, ring := range rings {
		// The sea covers the lower half, and of the shadow only the rim shows.
		for y := max(0, 102-ring.r); y < horizon; y++ {
			w := math.Round(math.Sqrt(ring.r*ring.r - (y-102)*(y-102)))
			p.rect(at-w-2, y, 2, 1, c[sky0], .22)
			p.rect(at+w, y, 2, 1, c[sky0], .22)
			p.rect(at-w, y, 2*w, 1, ring.ink, 1)
		}
	}
	p.disc(at, 104, 18, c[sky2], .6)
	p.disc(at, 102, 17, c[sun], theme.GameSunLight)
	for i, ink := range [...]color.NRGBA{c[far], c[near]} {
		i := float64(i)
		for x := range width {
			x := float64(x)
			top := math.Round(106 + 4*i - 7*math.Sin(x/(21-5*i)+1.4+i*2.6) - 4*math.Cos(x/11+i))
			p.rect(x, top-2, 1, 2, c[sky0], .2)
			p.rect(x, top, 1, horizon-top, ink, 1)
			p.rect(x, top, 1, 1, c[card], .3)
		}
	}
	paintLighthouse(p, c)
	for i, s := range swells {
		low, end := float64(s.top+s.cut), float64(stageFloor)
		if i+1 < len(swells) {
			end = float64(swells[i+1].top + swells[i+1].cut)
		}
		p.rect(0, low, width, end-low, c[waves+i], 1)
	}
	paintStars(p, c)
	paintCurtains(p, c)
}

func paintLighthouse(p *painter, c *palette) {
	const x, base = 420.0, 118.0
	for i := range 11 {
		half := 15 - math.Round(float64(i*i)*.12)
		p.rect(x-half, base+3-float64(i), 2*half+1, 1, c[near], 1)
		p.rect(x-half, base+3-float64(i), 1, 1, c[card], .3)
	}
	for i := range 28 {
		i := float64(i)
		half := 2 + math.Round(i/12)
		ink := c[card]
		if int(i/6)%2 == 1 {
			ink = c[mid]
		}
		p.rect(x-half, base-30+i, 2*half+1, 1, ink, 1)
		p.rect(x+half-1, base-30+i, 2, 1, c[sky0], .3)
	}
	p.rect(x-4, base-31, 9, 1, c[dark], 1)
	p.rect(x-2, base-35, 5, 4, theme.GameLamp, 1)
	for i := range 4 {
		i := float64(i)
		p.rect(x-i, base-39+i, 2*i+1, 1, c[mid], 1)
	}
}

// hungStars hang from the top on a thread, above the clouds and below the cloth
// of a grid page.
var hungStars = [...][2]int{{284, 78}, {307, 81}, {385, 82}, {405, 78}}

func paintStars(p *painter, c *palette) {
	for _, s := range hungStars {
		p.rect(float64(s[0]), 0, 1, float64(s[1]-4), c[card], .35)
	}
}

// curtain gives the edge of the cloth on both sides at a height.
func curtain(y float64) (left, right float64) {
	wide := math.Pow(max(0, 1-y/cordY), 1.6)
	return math.Round(stageLeft + 62*wide), math.Round(stageRight - 44*wide)
}

func paintCurtains(p *painter, c *palette) {
	// One fold of the cloth, from the shade to the light and back.
	var cloth [64]color.NRGBA
	for i := range cloth {
		if fold := .5 + .5*math.Sin(2*math.Pi*float64(i)/float64(len(cloth))); fold < .5 {
			cloth[i] = blend(c[dark], c[mid], fold*1.5)
		} else {
			cloth[i] = blend(c[mid], c[lit], (fold-.5)*.9)
		}
	}
	for y := range height {
		y := float64(y)
		left, right := curtain(y)
		// The cord pulls the folds to the side.
		pull := 4 * math.Exp(-math.Abs(y-cordY)/34)
		for x := range width {
			x := float64(x)
			from := left - x
			if x >= right {
				from = x - right + 1
			} else if x >= left {
				continue
			}
			p.rect(x, y, 1, 1, cloth[int((from*.38+pull)/(2*math.Pi)*float64(len(cloth)))%len(cloth)], 1)
			if from <= 1 {
				p.rect(x, y, 1, 1, c[lit], .8)
			}
		}
		if y < float64(swells[0].top-2) {
			p.rect(left, y, 3, 1, c[sky0], .3)
			p.rect(right-3, y, 3, 1, c[sky0], .3)
		}
	}
	for i := range 30 {
		i := float64(i)
		y := math.Round(cordY + 4 - i*.25 + .01*i*i)
		p.rect(stageLeft-1-i, y, 1, 3, c[trim], 1)
		p.rect(stageRight+i, y, 1, 3, c[trim], 1)
		p.rect(stageLeft-1-i, y+2, 1, 1, c[dark], .5)
		p.rect(stageRight+i, y+2, 1, 1, c[dark], .5)
	}
	// The boards with their lights.
	p.rect(0, stageFloor, width, height-stageFloor, c[depth], 1)
	p.rect(0, stageFloor, width, 2, c[trim], .7)
	p.rect(0, stageFloor+2, width, 9, c[ground], 1)
	for x := stageLeft + 12.0; x < stageRight; x += 20 {
		p.disc(x, stageFloor+5, 2, theme.GameLamp, .8)
	}
	// The date and the clock stand on the cloth along the top, which hangs lower
	// on a grid page because that lifts the scene.
	low := 36.0
	if p.frame == Grid {
		low += theme.GameGridLift - 2
	}
	for x := range width {
		x := float64(x)
		end := low + math.Round(7*math.Abs(math.Sin(math.Pi*(x+10)/34)))
		p.rect(x, end, 1, 3, c[sky0], .3)
		p.rect(x, 0, 1, end, blend(c[dark], c[mid], .14+.14*math.Sin(math.Pi*(x+10)/8.5)), 1)
		p.rect(x, end-2, 1, 2, c[trim], .85)
	}
}

func moveTheatre(c *palette) (all []mover) {
	for i, s := range hungStars {
		all = append(all, mover{kind: hung, x: s[0], y: s[1], i: i, inks: [3]color.NRGBA{c[card], c[trim]}})
	}
	for i, s := range [...][3]int{{300, 97, 15}, {388, 95, 11}} {
		all = append(all, mover{kind: cutout, x: s[0], y: s[1], w: s[2], i: i, inks: [3]color.NRGBA{c[card], c[folded], c[sky0]}})
	}
	for i := range swells {
		if i == 2 {
			all = append(all, mover{kind: paperBoat, x: 344, y: 142, inks: [3]color.NRGBA{c[card], c[folded], c[sky0]}})
		}
		all = append(all, mover{kind: swell, y: swells[i].top, i: i, inks: [3]color.NRGBA{c[waves+i], blend(c[waves+i], c[card], .44), c[sky0]}})
	}
	return all
}
