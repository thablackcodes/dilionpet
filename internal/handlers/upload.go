package handlers

import (
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"
)

const maxUploadBytes = 10 << 20 // 10 MiB

var allowedImageExt = map[string]bool{
	".jpg": true, ".jpeg": true, ".png": true, ".webp": true, ".gif": true, ".heic": true, ".heif": true,
}

func (h *Handlers) saveProductImage(fileHeader *multipart.FileHeader) (string, error) {
	if fileHeader == nil {
		return "", nil
	}
	if fileHeader.Size > maxUploadBytes {
		return "", fmt.Errorf("image must be under 10MB")
	}

	ext := strings.ToLower(filepath.Ext(fileHeader.Filename))
	if ext == ".jpeg" {
		ext = ".jpg"
	}
	if !allowedImageExt[ext] {
		// sniff content type as fallback
		src, err := fileHeader.Open()
		if err != nil {
			return "", err
		}
		buf := make([]byte, 512)
		n, _ := io.ReadFull(src, buf)
		_ = src.Close()
		ct := http.DetectContentType(buf[:n])
		switch ct {
		case "image/jpeg":
			ext = ".jpg"
		case "image/png":
			ext = ".png"
		case "image/webp":
			ext = ".webp"
		case "image/gif":
			ext = ".gif"
		default:
			return "", fmt.Errorf("use a photo from your phone (JPEG, PNG, WebP, or HEIC)")
		}
	}

	src, err := fileHeader.Open()
	if err != nil {
		return "", err
	}
	defer src.Close()

	if h.UploadDir == "" {
		return "", fmt.Errorf("upload folder not configured")
	}
	if err := os.MkdirAll(h.UploadDir, 0o755); err != nil {
		return "", err
	}

	filename := fmt.Sprintf("%s_%d%s", uuid.NewString()[:8], time.Now().Unix(), ext)
	dstPath := filepath.Join(h.UploadDir, filename)
	dst, err := os.Create(dstPath)
	if err != nil {
		return "", err
	}
	defer dst.Close()

	if _, err := io.Copy(dst, src); err != nil {
		_ = os.Remove(dstPath)
		return "", err
	}
	return "/static/img/uploads/" + filename, nil
}
