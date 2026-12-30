package codecs

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/jpeg"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/image/bmp"

	"github.com/pixelrazor/lldap-tui/internal/avatar"
)

func TestBMPCodecRegistersWithAvatarLoader(t *testing.T) {
	path := filepath.Join(t.TempDir(), "avatar.bmp")
	f, err := os.Create(path)
	if err != nil {
		t.Fatalf("create bmp: %v", err)
	}
	img := image.NewRGBA(image.Rect(0, 0, 4, 4))
	img.Set(1, 1, color.RGBA{R: 50, G: 120, B: 200, A: 255})
	if err := bmp.Encode(f, img); err != nil {
		_ = f.Close()
		t.Fatalf("encode bmp: %v", err)
	}
	_ = f.Close()

	b64, err := avatar.LoadJPEGBase64(path)
	if err != nil {
		t.Fatalf("LoadJPEGBase64(bmp) failed: %v", err)
	}
	raw, err := base64.StdEncoding.DecodeString(b64)
	if err != nil {
		t.Fatalf("decode base64: %v", err)
	}
	if _, err := jpeg.DecodeConfig(bytes.NewReader(raw)); err != nil {
		t.Fatalf("expected valid JPEG from BMP conversion: %v", err)
	}
}
