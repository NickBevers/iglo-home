// Package artcolors finds the two leading hues of box art and moves a scene to
// them. Lightness stays, so text over the scene stays readable.
package artcolors

import (
	"image"
	"image/color"
	"math"

	"github.com/NickBevers/iglo-home/internal/theme"
)

// Hues are angles in OKLCH, in radians.
type Hues struct{ Main, Second float64 }

const (
	grid = 40 // samples in each direction
	bins = 24
	// Outside these parts of the box are the name of the console and the seals
	// of the maker, which look the same on every game.
	left, right = .21, .97
	top, bottom = .12, .94
)

// Of samples box art. Missing, grey, black and white art gives false.
func Of(art image.Image) (Hues, bool) {
	if art == nil || art.Bounds().Empty() {
		return Hues{}, false
	}
	var weight, x, y [bins]float64
	area, total := art.Bounds(), 0.0
	at := func(i int, from, to float64, size int) int {
		return int((from + (to-from)*(float64(i)+.5)/grid) * float64(size))
	}
	fast, _ := art.(image.RGBA64Image) // reads a pixel without new memory
	for j := range grid {
		for i := range grid {
			spot := image.Pt(area.Min.X+at(i, left, right, area.Dx()), area.Min.Y+at(j, top, bottom, area.Dy()))
			var ink color.RGBA64
			if fast != nil {
				ink = fast.RGBA64At(spot.X, spot.Y)
			} else {
				ink = color.RGBA64Model.Convert(art.At(spot.X, spot.Y)).(color.RGBA64)
			}
			if ink.A < 0xc000 {
				continue
			}
			l, c, h := toLCH(linear[ink.R>>8], linear[ink.G>>8], linear[ink.B>>8])
			if l < .18 || l > .96 {
				continue
			}
			// The cap lets a gold box win from the red letters on it.
			w := c * min(c, .1)
			if l < .35 {
				w *= .6
			}
			bin := int((h+2*math.Pi)/(2*math.Pi)*bins) % bins
			sin, cos := math.Sincos(h)
			weight[bin] += w
			x[bin] += w * cos
			y[bin] += w * sin
			total += w
		}
	}
	if total/(grid*grid) < .0012 {
		return Hues{}, false
	}
	near := func(i int) (a, b int) { return (i + bins - 1) % bins, (i + 1) % bins }
	sum := func(i int) float64 { a, b := near(i); return weight[i] + .6*(weight[a]+weight[b]) }
	hue := func(i int) float64 { a, b := near(i); return math.Atan2(y[a]+y[i]+y[b], x[a]+x[i]+x[b]) }
	main, second := 0, -1
	for i := range bins {
		if sum(i) > sum(main) {
			main = i
		}
	}
	for i := range bins {
		gap := max(i-main, main-i)
		if min(gap, bins-gap) >= 4 && sum(i) > .12*sum(main) && (second < 0 || sum(i) > sum(second)) {
			second = i
		}
	}
	found := Hues{Main: hue(main), Second: hue(main) + .5}
	if second >= 0 {
		found.Second = hue(second)
	}
	return found, true
}

// Recolor turns the hues of a scene and tones down what is too strong. Hues
// that lie apart in the console colours come closer together, because a turned
// sunset would otherwise run through half the rainbow.
func Recolor(scene theme.GameScene, hues Hues) theme.GamePalette {
	hueOf := func(slot int) float64 { _, _, h := lchOf(scene.Inks[slot]); return h }
	main, second := hueOf(scene.Main), hueOf(scene.Second)
	for slot, ink := range scene.Inks {
		if ink.A == 0 {
			continue
		}
		l, c, h := lchOf(ink)
		from, to, limit := main, hues.Main, theme.GameArtChroma
		if scene.Light&(1<<slot) != 0 {
			from, to, limit = second, hues.Second, theme.GameArtLight
		}
		h, c = to+theme.GameArtSpread*math.Remainder(h-from, 2*math.Pi), min(c, limit)
		if slot == theme.GameAccent {
			l, c = theme.GameArtAccent, min(theme.GameAccentHigh, max(theme.GameAccentLow, c))
		} else {
			h, c = clean(l, c, h, to)
		}
		scene.Inks[slot] = colorOf(l, c, h)
	}
	return scene.Inks
}

// clean keeps dark yellow from turning to mud. The darker it is, the more it
// becomes amber or green. The leading hue decides which, for the whole scene.
// Dark red and dark green calm down.
func clean(l, c, h, lead float64) (float64, float64) {
	const red, yellow, green, reach = .45, 1.8, 2.5, .75
	dark := min(1, max(0, (.75-l)/.3))
	loud := min(math.Abs(math.Remainder(h-red, 2*math.Pi)), math.Abs(math.Remainder(h-green, 2*math.Pi)))
	c *= 1 - theme.GameArtCalm*dark*max(0, 1-loud/reach)
	off := math.Remainder(h-yellow, 2*math.Pi)
	if math.Abs(off) >= reach {
		return h, c
	}
	side := math.Copysign(reach, math.Remainder(lead-yellow, 2*math.Pi))
	return h + (side-off)*dark, c * (1 - theme.GameArtMud*dark*(1-math.Abs(off)/reach))
}

var linear = func() (all [256]float64) {
	for i := range all {
		v := float64(i) / 255
		if v <= .04045 {
			all[i] = v / 12.92
		} else {
			all[i] = math.Pow((v+.055)/1.055, 2.4)
		}
	}
	return all
}()

func lchOf(c color.NRGBA) (l, chroma, h float64) { return toLCH(linear[c.R], linear[c.G], linear[c.B]) }

// The matrices are those of OKLab by Björn Ottosson.
func toLCH(r, g, b float64) (l, c, h float64) {
	x := math.Cbrt(.4122214708*r + .5363325363*g + .0514459929*b)
	y := math.Cbrt(.2119034982*r + .6806995451*g + .1073969566*b)
	z := math.Cbrt(.0883024619*r + .2817188376*g + .6299787005*b)
	u, v := 1.9779984951*x-2.428592205*y+.4505937099*z, .0259040371*x+.7827717662*y-.808675766*z
	return .2104542553*x + .793617785*y - .0040720468*z, math.Hypot(u, v), math.Atan2(v, u)
}

// colorOf lowers the chroma until the screen can show the colour.
func colorOf(l, c, h float64) color.NRGBA {
	sin, cos := math.Sincos(h)
	for ; ; c *= .93 {
		u, v := c*cos, c*sin
		x, y, z := l+.3963377774*u+.2158037573*v, l-.1055613458*u-.0638541728*v, l-.0894841775*u-1.291485548*v
		x, y, z = x*x*x, y*y*y, z*z*z
		r := 4.0767416621*x - 3.3077115913*y + .2309699292*z
		g := -1.2684380046*x + 2.6097574011*y - .3413193965*z
		b := -.0041960863*x - .7034186147*y + 1.707614701*z
		if c < .004 || min(r, g, b) > -.002 && max(r, g, b) < 1.002 {
			return color.NRGBA{R: gamma(r), G: gamma(g), B: gamma(b), A: 255}
		}
	}
}

func gamma(v float64) uint8 {
	if v = min(1, max(0, v)); v <= .0031308 {
		v *= 12.92
	} else {
		v = 1.055*math.Pow(v, 1/2.4) - .055
	}
	return uint8(math.Round(255 * v))
}
