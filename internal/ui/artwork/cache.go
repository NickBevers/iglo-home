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
	"strings"

	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
)

const (
	maxHeaderBytes = 1 << 20
	maxPixels      = 8_000_000
)

type key struct {
	id      string
	size    image.Point
	contain bool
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
	return c.scaled(id, size, false, open)
}

// GetContained keeps the entire image centered in a viewport of the given size.
// Any padding is transparent so the surface behind it can show through.
func (c *Cache) GetContained(id string, size image.Point, open func() (io.ReadCloser, error)) (image.Image, error) {
	return c.scaled(id, size, true, open)
}

func (c *Cache) scaled(id string, size image.Point, contain bool, open func() (io.ReadCloser, error)) (image.Image, error) {
	if !valid(size) {
		return nil, fmt.Errorf("invalid artwork size %v", size)
	}
	scaledKey := key{id: id, size: size, contain: contain}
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
		source, err = Decode(file)
		if err != nil {
			return nil, err
		}
		c.put(sourceKey, source, sourceBytes(source))
	}
	if source.Bounds().Size() == size {
		return source, nil
	}
	scaled := image.NewRGBA(image.Rectangle{Max: size})
	if contain {
		scaleToContain(draw.BiLinear, scaled, scaled.Bounds(), source)
	} else {
		draw.BiLinear.Scale(scaled, scaled.Bounds(), source, source.Bounds(), draw.Src, nil)
	}
	c.put(scaledKey, scaled, pixelBytes(size, 4))
	return scaled, nil
}

// ClearPrefix discards entries whose keys start with prefix. An empty
// prefix discards all artwork, for example when the viewer signs out.
func (c *Cache) ClearPrefix(prefix string) {
	for key, element := range c.entries {
		if strings.HasPrefix(key.id, prefix) {
			c.remove(element)
		}
	}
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
		c.remove(c.lru.Back())
	}
	c.entries[key] = c.lru.PushFront(entry{key: key, image: img, bytes: bytes})
	c.used += bytes
}

func (c *Cache) remove(element *list.Element) {
	old := element.Value.(entry)
	c.used -= old.bytes
	delete(c.entries, old.key)
	c.lru.Remove(element)
}

func sourceBytes(img image.Image) int64 {
	switch img := img.(type) {
	case *image.YCbCr:
		return int64(cap(img.Y) + cap(img.Cb) + cap(img.Cr))
	case *image.RGBA:
		return int64(cap(img.Pix))
	case *image.NRGBA:
		return int64(cap(img.Pix))
	case *image.Gray:
		return int64(cap(img.Pix))
	default:
		// All supported source pixel formats fit within eight bytes per pixel.
		return pixelBytes(img.Bounds().Size(), 8)
	}
}

func pixelBytes(size image.Point, bytes int64) int64 {
	return int64(size.X) * int64(size.Y) * bytes
}

func valid(size image.Point) bool {
	return size.X > 0 && size.Y > 0 && size.X <= maxPixels/size.Y
}

// Decode reads a picture that is not too large to handle.
func Decode(reader io.Reader) (image.Image, error) {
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
	source, err := Decode(reader)
	if err != nil {
		return nil, err
	}
	scaled := image.NewRGBA(image.Rectangle{Max: size})
	scaleToFill(draw.BiLinear, scaled, scaled.Bounds(), source)
	return scaled, nil
}

// Contain scales artwork to fit inside size with transparent padding.
func Contain(reader io.Reader, size image.Point) (image.Image, error) {
	if !valid(size) {
		return nil, fmt.Errorf("invalid artwork size %v", size)
	}
	source, err := Decode(reader)
	if err != nil {
		return nil, err
	}
	return Contained(source, size), nil
}

// Contained is Contain for a picture that is already decoded.
func Contained(source image.Image, size image.Point) *image.RGBA {
	scaled := image.NewRGBA(image.Rectangle{Max: size})
	scaleToContain(draw.BiLinear, scaled, scaled.Bounds(), source)
	return scaled
}

// ContainClipped centers the entire image in area, clipping to dst.
func ContainClipped(dst *image.RGBA, area image.Rectangle, source image.Image) {
	scaleToContain(draw.ApproxBiLinear, dst, area, source)
}

func scaleToContain(scaler draw.Scaler, dst *image.RGBA, area image.Rectangle, source image.Image) {
	bounds := source.Bounds()
	if area.Empty() || bounds.Empty() {
		return
	}
	size := area.Size()
	width, height := int64(bounds.Dx()), int64(bounds.Dy())
	if width*int64(size.Y) > height*int64(size.X) {
		size.Y = max(1, int(height*int64(size.X)/width))
	} else {
		size.X = max(1, int(width*int64(size.Y)/height))
	}
	at := area.Min.Add(area.Size().Sub(size).Div(2))
	scaler.Scale(dst, image.Rectangle{Min: at, Max: at.Add(size)}, source, bounds, draw.Over, nil)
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
