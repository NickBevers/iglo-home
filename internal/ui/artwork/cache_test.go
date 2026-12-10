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

	// 128 bytes for the decoded source and room for both scaled copies.
	cache := New(152)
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
