package artwork

import (
	"bytes"
	"image"
	"image/png"
	"io"
	"testing"
)

func TestCacheReusesDecodedAndScaledImages(t *testing.T) {
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, image.NewRGBA(image.Rect(0, 0, 4, 4))); err != nil {
		t.Fatal(err)
	}
	var opens int
	open := func() (io.ReadCloser, error) {
		opens++
		return io.NopCloser(bytes.NewReader(encoded.Bytes())), nil
	}

	// 64 bytes for the decoded source and room for both scaled copies.
	cache := New(88)
	two := image.Pt(2, 2)
	one := image.Pt(1, 1)
	first, err := cache.Get("poster", two, open)
	if err != nil {
		t.Fatal(err)
	}
	repeat, err := cache.Get("poster", two, open)
	if err != nil || repeat != first || repeat.Bounds().Size() != two {
		t.Fatalf("scaled copy was not reused, got %v", err)
	}
	if _, err := cache.Get("poster", one, open); err != nil {
		t.Fatal(err)
	}
	if opens != 1 {
		t.Fatalf("loaded %d times for one poster", opens)
	}

	if _, err := cache.Get("another poster", two, open); err != nil {
		t.Fatal(err)
	}
	if cache.used > cache.limit {
		t.Fatalf("cached %d bytes with a %d byte limit", cache.used, cache.limit)
	}
	if _, err := cache.Get("poster", two, open); err != nil {
		t.Fatal(err)
	}
	if opens != 3 {
		t.Fatalf("expected the original poster to reload after eviction, got %d opens", opens)
	}
}

func TestCacheContainsLandscapeAndPortraitArtwork(t *testing.T) {
	for _, test := range []struct {
		name       string
		sourceSize image.Point
		bounds     image.Rectangle
	}{
		{"landscape", image.Pt(8, 4), image.Rect(0, 1, 4, 3)},
		{"portrait", image.Pt(4, 8), image.Rect(1, 0, 3, 4)},
	} {
		t.Run(test.name, func(t *testing.T) {
			source := image.NewRGBA(image.Rectangle{Max: test.sourceSize})
			for i := range source.Pix {
				source.Pix[i] = 255
			}
			var encoded bytes.Buffer
			if err := png.Encode(&encoded, source); err != nil {
				t.Fatal(err)
			}
			cache := New(4096)
			var opens int
			open := func() (io.ReadCloser, error) {
				opens++
				return io.NopCloser(bytes.NewReader(encoded.Bytes())), nil
			}
			square := image.Pt(4, 4)
			stretched, err := cache.Get(test.name, square, open)
			if err != nil {
				t.Fatal(err)
			}
			contained, err := cache.GetContained(test.name, square, open)
			if err != nil {
				t.Fatal(err)
			}
			repeat, err := cache.GetContained(test.name, square, open)
			if err != nil || repeat != contained || opens != 1 {
				t.Fatalf("contained art was not reused, source opens = %d, error = %v", opens, err)
			}
			if contained.Bounds().Size() != square {
				t.Fatalf("contained viewport = %v, want %v", contained.Bounds().Size(), square)
			}
			for y := 0; y < square.Y; y++ {
				for x := 0; x < square.X; x++ {
					p := image.Pt(x, y)
					_, _, _, alpha := contained.At(x, y).RGBA()
					if (alpha != 0) != p.In(test.bounds) {
						t.Fatalf("unexpected opacity at %v, want image within %v", p, test.bounds)
					}
				}
			}
			_, _, _, alpha := stretched.At(0, 0).RGBA()
			if alpha == 0 {
				t.Fatal("the stretch cache entry was replaced")
			}
		})
	}
}
