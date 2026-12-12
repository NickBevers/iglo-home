//go:build linux && (arm64 || amd64)

package drm

import (
	"image"
	"math"

	"github.com/NickBevers/iglo-home/internal/display"
)

// Encode the SDR loader at 150 nits while HDMI is signaling BT.2020 PQ.
// The matrix converts linear BT.709 RGB to BT.2020 before PQ encoding.
var hdrLoader = newHDRLoader()

func newHDRLoader() (out struct {
	rgb     [3][3][256]int
	pq, hlg [4097]byte
}) {
	matrix := [3][3]float64{
		{0.6274, 0.3293, 0.0433},
		{0.0691, 0.9195, 0.0114},
		{0.0164, 0.0880, 0.8956},
	}
	for i := range 256 {
		v := float64(i) / 255
		linear := v / 12.92
		if v > 0.04045 {
			linear = math.Pow((v+0.055)/1.055, 2.4)
		}
		for c, weights := range matrix {
			for k, weight := range weights {
				out.rgb[c][k][i] = int(linear * weight * 4096)
			}
		}
	}
	for i := 1; i < len(out.pq); i++ {
		p := math.Pow(float64(i)/4096*0.015, 2610.0/16384)
		signal := math.Pow((3424.0/4096+2413.0/128*p)/(1+2392.0/128*p), 2523.0/32)
		out.pq[i] = byte(math.Round(signal * 255))
		out.hlg[i] = byte(math.Round(encodeHLG(float64(i)/4096) * 255))
	}
	return out
}

// Apply the BT.2100 reference OETF with SDR white at 75 percent HLG.
func encodeHLG(linear float64) float64 {
	const a = 0.17883277
	const b = 1 - 4*a
	const c = 0.55991073
	white := (math.Exp((0.75-c)/a) + b) / 12
	linear *= white
	if linear <= 1.0/12 {
		return math.Sqrt(3 * linear)
	}
	return a*math.Log(12*linear-b) + c
}

func copyHDR(dst, src *image.RGBA, swap bool, signal display.HDRSignal) {
	curve := &hdrLoader.pq
	if signal == display.HLG {
		curve = &hdrLoader.hlg
	}
	region := dst.Bounds().Intersect(src.Bounds())
	red, blue := 0, 2
	if swap {
		red, blue = 2, 0
	}
	for y := region.Min.Y; y < region.Max.Y; y++ {
		to, from := dst.PixOffset(region.Min.X, y), src.PixOffset(region.Min.X, y)
		for range region.Dx() {
			r, g, b := src.Pix[from], src.Pix[from+1], src.Pix[from+2]
			for channel, position := range [3]int{red, 1, blue} {
				lut := &hdrLoader.rgb[channel]
				dst.Pix[to+position] = curve[lut[0][r]+lut[1][g]+lut[2][b]]
			}
			to, from = to+4, from+4
		}
	}
}
