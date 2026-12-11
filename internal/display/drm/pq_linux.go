//go:build linux && (arm64 || amd64)

package drm

import (
	"image"
	"math"
)

// Encode the SDR loader at 150 nits while HDMI is signaling BT.2020 PQ.
// The matrix converts linear BT.709 RGB to BT.2020 before PQ encoding.
var pqLoader = newPQLoader()

func newPQLoader() (out struct {
	rgb [3][3][256]int
	pq  [4097]byte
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
	}
	return out
}

func copyPQ(dst, src *image.RGBA, swap bool) {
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
				lut := &pqLoader.rgb[channel]
				dst.Pix[to+position] = pqLoader.pq[lut[0][r]+lut[1][g]+lut[2][b]]
			}
			to, from = to+4, from+4
		}
	}
}
