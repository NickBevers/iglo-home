package drm

import "image"

// On little endian scanout, XBGR uses the same byte order as image.RGBA.
// XRGB swaps red and blue. Both formats ignore the fourth byte.
const (
	formatXBGR = 'X' | 'B'<<8 | '2'<<16 | '4'<<24
	formatXRGB = 'X' | 'R'<<8 | '2'<<16 | '4'<<24
)

func copyPixels(dst, src *image.RGBA, region image.Rectangle, swap bool) {
	region = region.Intersect(dst.Bounds()).Intersect(src.Bounds())
	size := region.Dx() * 4
	for y := region.Min.Y; y < region.Max.Y; y++ {
		at := dst.PixOffset(region.Min.X, y)
		from := src.PixOffset(region.Min.X, y)
		output := dst.Pix[at : at+size]
		input := src.Pix[from : from+size]
		if !swap {
			copy(output, input)
			continue
		}
		for i := 0; i < size; i += 4 {
			output[i], output[i+1], output[i+2], output[i+3] = input[i+2], input[i+1], input[i], input[i+3]
		}
	}
}
