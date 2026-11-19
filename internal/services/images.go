package services

import (
	"bytes"
	"fmt"
	"image"

	"github.com/disintegration/imaging"
	_ "golang.org/x/image/webp" // register the WebP decoder for uploaded photos
)

const (
	// webMaxEdge is plenty for the product page, including a 2x screen.
	webMaxEdge = 1600
	// thumbMaxEdge covers shop cards, cart rows and admin thumbnails.
	thumbMaxEdge = 640
	// maxImagePixels refuses decompression bombs before resizing.
	maxImagePixels = 80_000_000
)

// ImageVariants are the browser-facing copies of an uploaded photo. The
// original bytes are left untouched, so re-encoding never loses detail.
type ImageVariants struct {
	Web       []byte
	WebMIME   string
	Thumb     []byte
	ThumbMIME string
}

// MakeImageVariants decodes a photo, applies its EXIF orientation and produces
// a web-sized copy plus a card-sized thumbnail. Photos that cannot be decoded
// return an error and the caller keeps serving the original bytes.
func MakeImageVariants(data []byte, mime string) (ImageVariants, error) {
	if len(data) == 0 {
		return ImageVariants{}, fmt.Errorf("empty image")
	}
	img, err := decodeOriented(data, mime)
	if err != nil {
		return ImageVariants{}, err
	}
	b := img.Bounds()
	if b.Dx() <= 0 || b.Dy() <= 0 || b.Dx()*b.Dy() > maxImagePixels {
		return ImageVariants{}, fmt.Errorf("image dimensions out of range")
	}

	// Keep transparency for logos; everything else becomes a compact JPEG.
	format := imaging.JPEG
	if hasAlpha(img) {
		format = imaging.PNG
	}

	web, webMIME, err := encodeVariant(fitWithin(img, webMaxEdge), format, 82)
	if err != nil {
		return ImageVariants{}, err
	}
	thumb, thumbMIME, err := encodeVariant(fitWithin(img, thumbMaxEdge), format, 78)
	if err != nil {
		return ImageVariants{}, err
	}
	return ImageVariants{Web: web, WebMIME: webMIME, Thumb: thumb, ThumbMIME: thumbMIME}, nil
}

func decodeOriented(data []byte, mime string) (image.Image, error) {
	// imaging handles JPEG EXIF orientation, which phone cameras rely on.
	// WebP is not part of imaging's decoder set, so use the stdlib there.
	if mime == "image/webp" {
		img, _, err := image.Decode(bytes.NewReader(data))
		return img, err
	}
	return imaging.Decode(bytes.NewReader(data), imaging.AutoOrientation(true))
}

// fitWithin only shrinks. Small photos are served as they are instead of being
// blurred up to the target edge.
func fitWithin(img image.Image, maxEdge int) image.Image {
	b := img.Bounds()
	if b.Dx() <= maxEdge && b.Dy() <= maxEdge {
		return img
	}
	return imaging.Fit(img, maxEdge, maxEdge, imaging.Lanczos)
}

func encodeVariant(img image.Image, format imaging.Format, quality int) ([]byte, string, error) {
	var buf bytes.Buffer
	var err error
	if format == imaging.PNG {
		err = imaging.Encode(&buf, img, imaging.PNG)
	} else {
		err = imaging.Encode(&buf, img, imaging.JPEG, imaging.JPEGQuality(quality))
	}
	if err != nil {
		return nil, "", err
	}
	if buf.Len() == 0 {
		return nil, "", fmt.Errorf("image encoder produced no data")
	}
	if format == imaging.PNG {
		return buf.Bytes(), "image/png", nil
	}
	return buf.Bytes(), "image/jpeg", nil
}

func hasAlpha(img image.Image) bool {
	if opaque, ok := img.(interface{ Opaque() bool }); ok {
		return !opaque.Opaque()
	}
	return false
}
