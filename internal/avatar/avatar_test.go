package avatar

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadJPEGBase64FormatsAndValidation(t *testing.T) {
	if _, err := LoadJPEGBase64("   "); err == nil {
		t.Fatal("expected error for empty path")
	}

	badFile := filepath.Join(t.TempDir(), "not-image.txt")
	if err := os.WriteFile(badFile, []byte("hello world"), 0o600); err != nil {
		t.Fatalf("write bad file: %v", err)
	}
	if _, err := LoadJPEGBase64(badFile); err == nil {
		t.Fatal("expected error for non-image file")
	}

	// PNG with transparency composites onto opaque white.
	pngPath := filepath.Join(t.TempDir(), "avatar.png")
	pf, err := os.Create(pngPath)
	if err != nil {
		t.Fatalf("create png: %v", err)
	}
	pimg := image.NewNRGBA(image.Rect(0, 0, 8, 8))
	pimg.Set(0, 0, color.NRGBA{A: 0})
	pimg.Set(4, 4, color.NRGBA{R: 220, G: 40, B: 40, A: 255})
	if err := png.Encode(pf, pimg); err != nil {
		_ = pf.Close()
		t.Fatalf("encode png: %v", err)
	}
	_ = pf.Close()

	b64, err := LoadJPEGBase64(pngPath)
	if err != nil {
		t.Fatalf("PNG conversion failed: %v", err)
	}
	raw, err := base64.StdEncoding.DecodeString(b64)
	if err != nil {
		t.Fatalf("decode base64: %v", err)
	}
	decoded, err := jpeg.Decode(bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("decode converted jpeg: %v", err)
	}
	r, g, b, _ := decoded.At(0, 0).RGBA()
	if r>>8 < 240 || g>>8 < 240 || b>>8 < 240 {
		t.Fatalf("expected white background, got RGB(%d,%d,%d)", r>>8, g>>8, b>>8)
	}

	// GIF converts to valid JPEG.
	gifPath := filepath.Join(t.TempDir(), "avatar.gif")
	gf, err := os.Create(gifPath)
	if err != nil {
		t.Fatalf("create gif: %v", err)
	}
	gimg := image.NewPaletted(image.Rect(0, 0, 8, 8), color.Palette{color.White, color.RGBA{R: 30, G: 150, B: 90, A: 255}})
	gimg.SetColorIndex(2, 2, 1)
	if err := gif.Encode(gf, gimg, nil); err != nil {
		_ = gf.Close()
		t.Fatalf("encode gif: %v", err)
	}
	_ = gf.Close()

	if _, err := LoadJPEGBase64(gifPath); err != nil {
		t.Fatalf("GIF conversion failed: %v", err)
	}

	// JPEG passes through byte-for-byte.
	jpgPath := filepath.Join(t.TempDir(), "avatar.jpg")
	jf, err := os.Create(jpgPath)
	if err != nil {
		t.Fatalf("create jpg: %v", err)
	}
	jimg := image.NewRGBA(image.Rect(0, 0, 8, 8))
	jimg.Set(0, 0, color.RGBA{R: 120, G: 180, B: 240, A: 255})
	if err := jpeg.Encode(jf, jimg, nil); err != nil {
		_ = jf.Close()
		t.Fatalf("encode jpg: %v", err)
	}
	_ = jf.Close()

	orig, err := os.ReadFile(jpgPath)
	if err != nil {
		t.Fatalf("read jpg: %v", err)
	}
	b64, err = LoadJPEGBase64(jpgPath)
	if err != nil {
		t.Fatalf("JPEG passthrough failed: %v", err)
	}
	got, err := base64.StdEncoding.DecodeString(b64)
	if err != nil {
		t.Fatalf("decode jpg b64: %v", err)
	}
	if !bytes.Equal(orig, got) {
		t.Fatal("expected JPEG to pass through byte-for-byte unchanged")
	}
}

func TestFormatPhotoSummary(t *testing.T) {
	if got := FormatPhotoSummary(nil); got != "—" {
		t.Fatalf("expected em dash for empty, got %q", got)
	}
	if got := FormatPhotoSummary([]string{""}); got != "—" {
		t.Fatalf("expected em dash for blank entry, got %q", got)
	}
	if got := FormatPhotoSummary([]string{strings.Repeat("A", 400)}); got != "Set (300 B)" {
		t.Fatalf("unexpected single bytes summary: %q", got)
	}
	if got := FormatPhotoSummary([]string{strings.Repeat("A", 4000)}); got != "Set (2 KB)" {
		t.Fatalf("unexpected single KB summary: %q", got)
	}
	if got := FormatPhotoSummary([]string{strings.Repeat("A", 400), strings.Repeat("A", 400)}); got != "2 images (600 B total)" {
		t.Fatalf("unexpected multi bytes summary: %q", got)
	}
	if got := FormatPhotoSummary([]string{strings.Repeat("A", 4000), strings.Repeat("A", 4000)}); got != "2 images (5 KB total)" {
		t.Fatalf("unexpected multi KB summary: %q", got)
	}
}

func TestExpandHomePath(t *testing.T) {
	home, err := os.UserHomeDir()
	if err != nil {
		t.Skip("no home directory available")
	}
	want := filepath.Join(home, "pics", "avatar.png")
	if got := ExpandHomePath("  ~/pics/avatar.png  "); got != want {
		t.Fatalf("expected %q, got %q", want, got)
	}
	if got := ExpandHomePath("/abs/path.png"); got != "/abs/path.png" {
		t.Fatalf("expected absolute path untouched, got %q", got)
	}
}
