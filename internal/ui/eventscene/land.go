package eventscene

import (
	"hash/fnv"
	"image/color"
	"math"
	"strings"

	"github.com/NickBevers/iglo-home/internal/theme"
)

// meadows are the evenings that fit a Pokémon. The others get one by their name.
var meadows = map[string]look{
	"celebi": forest, "bulbasaur": forest, "vileplume": forest,
	"jirachi": starry, "umbreon": starry, "gengar": starry,
	"deoxys": ribbons, "pikachu": dusk, "tauros": dusk,
	"lugia": lake, "suicune": lake, "blastoise": lake, "golduck": lake, "staryu": lake,
	"hooh": sunset, "entei": sunset, "moltres": sunset, "charizard": sunset, "blaziken": sunset,
	"typhlosion": sunset, "growlithe": sunset, "vulpix": sunset,
	"mew": pink, "espeon": pink,
}

// meadowOf goes by the last word of the id, so a Pokémon looks the same in each
// of its events.
func meadowOf(id string) look {
	name := strings.ToLower(id[strings.LastIndexByte(id, '-')+1:])
	if l, ok := meadows[name]; ok {
		return l
	}
	sum := fnv.New32a()
	sum.Write([]byte(name))
	return dusk + look(sum.Sum32()%uint32(cottage-dusk))
}

// meadow draws hills, trees and grass under the evening sky.
func (p *painter) meadow(l look) {
	hues := palettes[l]
	switch l {
	case ribbons:
		p.ribbons()
	case starry:
		p.shootingStar()
	}
	dark := blend(hues.Sea[1], color.NRGBA(theme.EventInk), .3)
	// The crest near the text covers the bright sky at the horizon.
	for j, part := range [...]float64{.45, .75} {
		ink := blend(hues.Sky[2], hues.Sea[0], part)
		for x := range canvasWidth {
			at := float64(x)
			top := math.Round(142 + float64(j*9) - 12*math.Sin((at-136)/47-float64(j)*.7) - 4*math.Cos(at/23+float64(j)))
			p.rect(at, top, 1, horizon+6-top, ink)
			p.rect(at, top, 1, 1, blend(ink, hues.Ridge, .45))
		}
	}
	for y := 156; y < canvasHeight; y++ {
		p.rect(0, float64(y), canvasWidth, 1, blend(hues.Sea[0], hues.Sea[1], float64(y-156)/float64(canvasHeight-156)))
	}
	if l == lake {
		p.water()
	}
	switch l {
	case cottage:
		p.crown(270, 161, 15, dark, hues.Ridge)
		p.crown(462, 163, 19, dark, hues.Ridge)
	case forest:
		for i, h := range [...]int{38, 54, 44, 66, 40, 30, 36, 58, 70, 48} {
			p.fir([...]int{252, 268, 283, 301, 318, 334, 430, 444, 460, 474}[i], 160+i%3, h, dark, hues.Ridge)
		}
	default:
		p.crown(276, 160, 17, dark, hues.Ridge)
		p.crown(303, 162, 11, dark, hues.Ridge)
		p.fir(452, 161, 46, dark, hues.Ridge)
		p.fir(468, 163, 60, dark, hues.Ridge)
	}
	blade := blend(hues.Sea[0], hues.Ridge, .35)
	for range 900 {
		x, y := p.rand()*canvasWidth, 160+p.rand()*60
		ink := blade
		if p.rand() < .5 {
			ink = dark
		}
		ink.A = 0x70
		p.rect(x, y, 1, 1+p.rand()*(y-155)/12, ink)
	}
	flower := color.NRGBA(hues.Accent)
	flower.A = 0xb0
	for range 70 {
		p.rect(250+p.rand()*(canvasWidth-250), 164+p.rand()*50, 1, 1, flower)
	}
}

// ribbons hang below the header, on the side without text.
func (p *painter) ribbons() {
	for i := range 3 {
		for x := 236; x < canvasWidth; x++ {
			at := float64(x)
			top := 38 + float64(i*15) + 9*math.Sin(at/31+float64(i)*1.9) + 4*math.Sin(at/11+float64(i))
			ink := theme.EventRibbonGreen
			if i == 1 {
				ink = theme.EventRibbonPink
			}
			ink.A = uint8(float64(ink.A) * min(1, float64(x-236)/40))
			for part := range 4 {
				p.rect(at, top+float64(part*part), 1, 9+float64(part*5), ink)
			}
		}
	}
}

func (p *painter) shootingStar() {
	for i := range 34 {
		ink := theme.EventBrightStar
		ink.A = uint8(230 - i*6)
		p.rect(float64(322-i), float64(56-i/2), 1, 1, ink)
	}
	for range 60 {
		if x, y := 236+p.rand()*(canvasWidth-236), 32+p.rand()*80; math.Hypot(x-moonX, y-moonY) > 26 {
			p.rect(x, y, 1, 1, theme.EventBrightStar)
		}
	}
}

// water lies between the hills and the grass and mirrors the moon.
func (p *painter) water() {
	hues := palettes[lake]
	for y := 152; y < 172; y++ {
		half := 100 * math.Sqrt(1-math.Pow(float64(y-161)/11, 2))
		p.rect(moonX-10-half, float64(y), 2*half, 1, blend(hues.Sky[2], hues.Sea[0], float64(y-152)/24))
	}
	for range 60 {
		y := 154 + math.Floor(p.rand()*16)
		p.rect(moonX-12+p.rand()*18, y, 2+p.rand()*8, 1, theme.EventMoonPath)
	}
}

func (p *painter) fir(cx, base, height int, ink, rim color.NRGBA) {
	for y := range height {
		// Four skirts of branches, each wider than the one above.
		step := max(1, height/4)
		half := 1 + (y%step)*6/step + y/step*2
		at := float64(base - height + y)
		p.rect(float64(cx-half), at, float64(2*half+1), 1, ink)
		if y%step > step/2 {
			p.rect(float64(cx+half), at, 1, 1, blend(ink, rim, .55))
		}
	}
	p.rect(float64(cx-1), float64(base), 3, 3, ink)
}

func (p *painter) crown(cx, base, r int, ink, rim color.NRGBA) {
	p.rect(float64(cx-1), float64(base-r), 3, float64(r+2), ink)
	middle := base - 2*r
	for y := -r; y <= r; y++ {
		half := math.Round(math.Sqrt(float64(r*r-y*y)) * (1.1 + .12*math.Sin(float64(y))))
		p.rect(float64(cx)-half, float64(middle+y), 2*half+1, 1, ink)
		if y < r/2 {
			p.rect(float64(cx)+half-1, float64(middle+y), 2, 1, blend(ink, rim, .5))
		}
	}
}

// cottage stands with its lamps lit. A nest with eggs lies in the grass.
func (p *painter) cottage() {
	const left, right, eaves, base = 322, 384, 134, 163
	p.rect(366, 100, 8, 24, theme.EventRoof)
	for i := range 5 {
		smoke := theme.EventCloud
		p.rect(368+float64(i*i)/2, float64(94-i*6), float64(4+i*2), 4, smoke)
	}
	p.rect(left, eaves, right-left, base-eaves, theme.EventWall)
	p.rect(left, eaves, right-left, 4, theme.EventWallShade)
	for y := range 28 {
		half := float64(y)*1.3 + 3
		p.rect(353-half, float64(108+y), 2*half, 1, theme.EventRoof)
		p.rect(353+half-1, float64(108+y), 1, 1, theme.EventCottage.Ridge)
	}
	for _, x := range [...]float64{330, 364} {
		for r := 12; r > 0; r -= 3 {
			p.rect(x-float64(r), 142-float64(r), 12+float64(2*r), 10+float64(2*r), theme.EventLampGlow)
		}
		p.rect(x, 142, 12, 10, theme.EventLamp)
		p.rect(x+5.5, 142, 1, 10, theme.EventWallShade)
		p.rect(x, 146.5, 12, 1, theme.EventWallShade)
	}
	p.rect(348, 144, 10, base-144, theme.EventRoof)
	p.rect(355, 153, 1, 1, theme.EventLamp)
	for y := range 14 {
		p.rect(346-float64(y)/2, float64(base+y), 14+float64(y), 1, theme.EventLampGlow)
	}

	const nest = 424
	for i, cx := range [...]int{nest - 11, nest + 11, nest} {
		top := 160 - 2*(i/2)
		for y := -9; y <= 7; y++ {
			reach := 9.0
			if y > 0 {
				reach = 7
			}
			half := math.Round(6.5 * math.Sqrt(max(0, 1-math.Pow(float64(y)/reach, 2))))
			p.rect(float64(cx)-half-1, float64(top+y), 2*half+3, 1, theme.EventStrawShade)
			p.rect(float64(cx)-half, float64(top+y), 2*half+1, 1, theme.EventShell)
		}
		for _, spot := range [...][2]int{{-3, -2}, {2, -5}, {3, 1}} {
			p.rect(float64(cx+spot[0]), float64(top+spot[1]), 2, 2, theme.EventShellSpot)
		}
	}
	for y := range 14 {
		half := 26 - float64(y*y)/9
		p.rect(nest-half, float64(163+y), 2*half, 1, theme.EventStrawShade)
	}
	for range 150 {
		y := p.rand() * 13
		half := 25 - y*y/9
		p.rect(nest-half+p.rand()*(2*half-6), 163+y, 3+p.rand()*5, 1, theme.EventStraw)
	}
}
