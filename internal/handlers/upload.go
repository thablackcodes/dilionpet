package handlers

import (
	"bytes"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/pipthablack/dilionpet/internal/services"
)

const maxUploadBytes = 10 << 20 // 10 MiB

var allowedImageExt = map[string]bool{
	".jpg": true, ".jpeg": true, ".png": true, ".webp": true, ".gif": true, ".heic": true, ".heif": true,
}

type uploadedImage struct {
	URL       string
	Data      []byte
	MIME      string
	WebData   []byte
	WebMIME   string
	ThumbData []byte
	ThumbMIME string
}

func (h *Handlers) saveProductImage(fileHeader *multipart.FileHeader) (uploadedImage, error) {
	if fileHeader == nil {
		return uploadedImage{}, nil
	}
	if fileHeader.Size > maxUploadBytes {
		return uploadedImage{}, fmt.Errorf("image must be under 10MB")
	}

	src, err := fileHeader.Open()
	if err != nil {
		return uploadedImage{}, err
	}
	defer src.Close()

	data, err := io.ReadAll(io.LimitReader(src, maxUploadBytes+1))
	if err != nil {
		return uploadedImage{}, err
	}
	if len(data) > maxUploadBytes {
		return uploadedImage{}, fmt.Errorf("image must be under 10MB")
	}

	ext := strings.ToLower(filepath.Ext(fileHeader.Filename))
	if ext == ".jpeg" {
		ext = ".jpg"
	}
	mime := sniffImage(data, ext)
	if mime == "" && !allowedImageExt[ext] {
		return uploadedImage{}, fmt.Errorf("use a photo from your files (JPEG, PNG, WebP, or GIF)")
	}
	if mime == "image/heic" || ext == ".heic" || ext == ".heif" {
		jpg, convErr := convertHEICToJPEG(data)
		if convErr != nil {
			return uploadedImage{}, fmt.Errorf("this photo is HEIC, which does not show in the shop. Export it as JPEG and upload that")
		}
		data = jpg
		mime = "image/jpeg"
		ext = ".jpg"
	}
	if mime == "" {
		return uploadedImage{}, fmt.Errorf("use a photo from your files (JPEG, PNG, WebP, or GIF)")
	}
	switch mime {
	case "image/jpeg":
		ext = ".jpg"
	case "image/png":
		ext = ".png"
	case "image/webp":
		ext = ".webp"
	case "image/gif":
		ext = ".gif"
	}

	url := ""
	if h.UploadDir != "" {
		if err := os.MkdirAll(h.UploadDir, 0o755); err != nil {
			return uploadedImage{}, err
		}
		filename := fmt.Sprintf("%s_%d%s", uuid.NewString()[:8], time.Now().Unix(), ext)
		dstPath := filepath.Join(h.UploadDir, filename)
		if err := os.WriteFile(dstPath, data, 0o644); err != nil {
			return uploadedImage{}, err
		}
		url = "/static/img/uploads/" + filename
	}
	out := uploadedImage{URL: url, Data: data, MIME: mime}
	// Camera photos are often several megabytes. Store a web-sized copy and a
	// card thumbnail next to the original so the shop never ships the big file.
	if variants, err := services.MakeImageVariants(data, mime); err != nil {
		h.Logger.Warn("image variants", "mime", mime, "err", err)
	} else {
		out.WebData, out.WebMIME = variants.Web, variants.WebMIME
		out.ThumbData, out.ThumbMIME = variants.Thumb, variants.ThumbMIME
	}
	return out, nil
}

func sniffImage(data []byte, ext string) string {
	if looksLikeHEIC(data) {
		return "image/heic"
	}
	switch http.DetectContentType(data) {
	case "image/jpeg":
		return "image/jpeg"
	case "image/png":
		return "image/png"
	case "image/gif":
		return "image/gif"
	case "image/webp":
		return "image/webp"
	}
	switch ext {
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".png":
		return "image/png"
	case ".gif":
		return "image/gif"
	case ".webp":
		return "image/webp"
	}
	return ""
}

func looksLikeHEIC(b []byte) bool {
	if len(b) < 12 || string(b[4:8]) != "ftyp" {
		return false
	}
	brand := string(b[8:12])
	switch brand {
	case "heic", "heix", "hevc", "hevx", "mif1", "msf1", "heim", "heis":
		return true
	default:
		return false
	}
}

func convertHEICToJPEG(data []byte) ([]byte, error) {
	if _, err := exec.LookPath("sips"); err != nil {
		return nil, err
	}
	in, err := os.CreateTemp("", "dpk-*.heic")
	if err != nil {
		return nil, err
	}
	inName := in.Name()
	defer os.Remove(inName)
	if _, err := in.Write(data); err != nil {
		in.Close()
		return nil, err
	}
	if err := in.Close(); err != nil {
		return nil, err
	}
	outName := inName + ".jpg"
	defer os.Remove(outName)
	cmd := exec.Command("sips", "-s", "format", "jpeg", inName, "--out", outName)
	if err := cmd.Run(); err != nil {
		return nil, err
	}
	jpg, err := os.ReadFile(outName)
	if err != nil || !bytes.HasPrefix(jpg, []byte{0xff, 0xd8}) {
		return nil, fmt.Errorf("could not convert HEIC")
	}
	return jpg, nil
}

func (h *Handlers) ProductPhoto(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if id == "" {
		http.NotFound(w, r)
		return
	}
	variant := r.URL.Query().Get("size")
	if variant != "thumb" {
		variant = ""
	}
	data, remoteURL, mime, err := h.Products.Image(r.Context(), id, variant)
	if err != nil || (len(data) == 0 && remoteURL == "") {
		http.NotFound(w, r)
		return
	}
	if len(data) == 0 {
		w.Header().Set("Cache-Control", "public, max-age=86400")
		http.Redirect(w, r, remoteURL, http.StatusFound)
		return
	}
	if mime == "" {
		mime = http.DetectContentType(data)
	}
	sizeLabel := variant
	if sizeLabel == "" {
		sizeLabel = "web"
	}
	// Photo ids never change content, so browsers and CDNs can keep a copy
	// forever. ServeContent answers If-None-Match and Range requests from it.
	w.Header().Set("Content-Type", mime)
	w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	w.Header().Set("ETag", fmt.Sprintf(`"%s-%s-%d"`, id, sizeLabel, len(data)))
	http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(data))
}
