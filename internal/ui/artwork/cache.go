// Package artwork caches decoded and scaled posters and covers.
package artwork

import (
	"bytes"
	"container/list"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"

	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
)

const (
	maxHeaderBytes = 1 << 20
	maxPixels      = 8_000_000
)

type key struct {
	id   string
	size image.Point
}

type entry struct {
	key   key
	image image.Image
	bytes int64
}

// Cache keeps copies at multiple sizes under one pixel memory budget.
// Use it from the drawing loop and give each media revision its own key.
type Cache struct {
	limit   int64
	used    int64
	entries map[key]*list.Element
	lru     list.List
}

func New(maxBytes int64) *Cache {
	return &Cache{limit: maxBytes, entries: make(map[key]*list.Element)}
}

// Get scales the image to size. It calls open only when no decoded copy remains.
func (c *Cache) Get(id string, size image.Point, open func() (io.ReadCloser, error)) (image.Image, error) {
	if !valid(size) {
		return nil, fmt.Errorf("invalid artwork size %v", size)
	}
	scaledKey := key{id: id, size: size}
	if existing := c.get(scaledKey); existing != nil {
		return existing, nil
	}
	sourceKey := key{id: id}
	source := c.get(sourceKey)
	if source == nil {
		file, err := open()
		if err != nil {
			return nil, err
		}
		defer file.Close()
		source, err = decode(file)
		if err != nil {
			return nil, err
		}
		// All supported source pixel formats fit within eight bytes per pixel.
		c.put(sourceKey, source, pixelBytes(source.Bounds().Size(), 8))
	}
	if source.Bounds().Size() == size {
		return source, nil
	}
	scaled := image.NewRGBA(image.Rectangle{Max: size})
	draw.BiLinear.Scale(scaled, scaled.Bounds(), source, source.Bounds(), draw.Src, nil)
	c.put(scaledKey, scaled, pixelBytes(size, 4))
	return scaled, nil
}

func (c *Cache) get(key key) image.Image {
	element := c.entries[key]
	if element == nil {
		return nil
	}
	c.lru.MoveToFront(element)
	return element.Value.(entry).image
}

func (c *Cache) put(key key, img image.Image, bytes int64) {
	if bytes > c.limit {
		return
	}
	for bytes > c.limit-c.used {
		element := c.lru.Back()
		old := element.Value.(entry)
		c.used -= old.bytes
		delete(c.entries, old.key)
		c.lru.Remove(element)
	}
	c.entries[key] = c.lru.PushFront(entry{key: key, image: img, bytes: bytes})
	c.used += bytes
}

func pixelBytes(size image.Point, bytes int64) int64 {
	return int64(size.X) * int64(size.Y) * bytes
}

func valid(size image.Point) bool {
	return size.X > 0 && size.Y > 0 && size.X <= maxPixels/size.Y
}

func decode(reader io.Reader) (image.Image, error) {
	var header bytes.Buffer
	cfg, _, err := image.DecodeConfig(io.TeeReader(io.LimitReader(reader, maxHeaderBytes), &header))
	if err != nil {
		return nil, err
	}
	if !valid(image.Pt(cfg.Width, cfg.Height)) {
		return nil, fmt.Errorf("artwork exceeds the pixel limit")
	}
	source, _, err := image.Decode(io.MultiReader(&header, reader))
	return source, err
}

// Crop scales artwork to fill size while preserving its aspect ratio.
func Crop(reader io.Reader, size image.Point) (image.Image, error) {
	if !valid(size) {
		return nil, fmt.Errorf("invalid artwork size %v", size)
	}
	source, err := decode(reader)
	if err != nil {
		return nil, err
	}
	scaled := image.NewRGBA(image.Rectangle{Max: size})
	scaleToFill(draw.BiLinear, scaled, scaled.Bounds(), source)
	return scaled, nil
}

// Fill scales existing artwork to cover dst and preserves its aspect ratio.
func Fill(dst *image.RGBA, source image.Image) {
	FillClipped(dst, dst.Bounds(), source)
}

// FillClipped fills area, clipping the output to the bounds of dst.
func FillClipped(dst *image.RGBA, area image.Rectangle, source image.Image) {
	scaleToFill(draw.ApproxBiLinear, dst, area, source)
}

func scaleToFill(scaler draw.Scaler, dst *image.RGBA, area image.Rectangle, source image.Image) {
	size := area.Size()
	bounds := source.Bounds()
	width, height := bounds.Dx(), bounds.Dy()
	if int64(width)*int64(size.Y) > int64(height)*int64(size.X) {
		crop := max(1, int(int64(height)*int64(size.X)/int64(size.Y)))
		bounds.Min.X += (width - crop) / 2
		bounds.Max.X = bounds.Min.X + crop
	} else {
		crop := max(1, int(int64(width)*int64(size.Y)/int64(size.X)))
		bounds.Min.Y += (height - crop) / 2
		bounds.Max.Y = bounds.Min.Y + crop
	}
	scaler.Scale(dst, area, source, bounds, draw.Src, nil)
}
