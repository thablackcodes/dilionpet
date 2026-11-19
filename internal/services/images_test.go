package services

import (
	"bytes"
	"image"
	"image/color"
	"testing"

	"github.com/disintegration/imaging"
)

// TestMakeImageVariants checks the size reduction and that a small image is
// never upscaled, since the shop relies on both for page weight.
func TestMakeImageVariants(t *testing.T) {
	original := testPhoto(t, 2400, 1800)
	variants, err := MakeImageVariants(original, "image/jpeg")
	if err != nil {
		t.Fatal(err)
	}
	if len(variants.Web) == 0 || len(variants.Thumb) == 0 {
		t.Fatal("expected both variants")
	}
	if len(variants.Web) >= len(original) {
		t.Errorf("web variant %d bytes is not smaller than original %d", len(variants.Web), len(original))
	}
	if len(variants.Thumb) >= len(variants.Web) {
		t.Errorf("thumb %d bytes should be smaller than web %d", len(variants.Thumb), len(variants.Web))
	}
	if w := decodeWidth(t, variants.Web); w != webMaxEdge {
		t.Errorf("web width = %d, want %d", w, webMaxEdge)
	}
	if w := decodeWidth(t, variants.Thumb); w != thumbMaxEdge {
		t.Errorf("thumb width = %d, want %d", w, thumbMaxEdge)
	}
}

func TestMakeImageVariantsKeepsSmallImages(t *testing.T) {
	original := testPhoto(t, 320, 240)
	variants, err := MakeImageVariants(original, "image/jpeg")
	if err != nil {
		t.Fatal(err)
	}
	if w := decodeWidth(t, variants.Web); w != 320 {
		t.Errorf("web width = %d, want 320 (no upscale)", w)
	}
}

func TestMakeImageVariantsRejectsJunk(t *testing.T) {
	if _, err := MakeImageVariants([]byte("not an image"), "image/jpeg"); err == nil {
		t.Fatal("expected an error for undecodable data")
	}
	if _, err := MakeImageVariants(nil, "image/jpeg"); err == nil {
		t.Fatal("expected an error for empty data")
	}
}

// testPhoto builds a noisy JPEG so the encoder cannot compress it to nothing.
func testPhoto(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, color.RGBA{uint8(x * 7), uint8(y * 11), uint8((x + y) * 3), 255})
		}
	}
	var buf bytes.Buffer
	if err := imaging.Encode(&buf, img, imaging.JPEG, imaging.JPEGQuality(90)); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func decodeWidth(t *testing.T, data []byte) int {
	t.Helper()
	img, err := imaging.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	return img.Bounds().Dx()
}
