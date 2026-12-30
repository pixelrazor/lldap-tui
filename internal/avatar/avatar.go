// Package avatar handles image validation, JPEG conversion, home-path
// expansion, and compact display summaries for LLDAP JPEG_PHOTO attributes.
//
// Standard JPEG, PNG, and GIF decoders are registered by this package.
// Import github.com/pixelrazor/lldap-tui/internal/avatar/codecs in the main
// binary to enable optional BMP, TIFF, and WebP decoding.
package avatar

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	_ "image/gif" // register GIF decoder for image.Decode avatar auto-conversion
	"image/jpeg"
	_ "image/png" // register PNG decoder for image.Decode avatar auto-conversion
	"os"
	"path/filepath"
	"strings"
)

const (
	// MaxInputBytes caps the raw input file size before JPEG encoding (8 MiB).
	MaxInputBytes = 8 << 20
	// MaxJPEGBytes caps the final JPEG byte size before base64 encoding (2 MiB).
	MaxJPEGBytes = 2 << 20
	// MaxPixels caps decoded image dimensions to guard against decompression bombs.
	MaxPixels   = 4096 * 4096
	jpegQuality = 90
)

// ExpandHomePath trims whitespace and expands a leading "~/" to the current
// user's home directory when available.
func ExpandHomePath(p string) string {
	p = strings.TrimSpace(p)
	if strings.HasPrefix(p, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			return filepath.Join(home, p[2:])
		}
	}
	return p
}

// LoadJPEGBase64 reads a regular image file at path, keeps valid JPEGs intact
// to avoid lossy re-encoding, converts other decoded formats onto an opaque
// white background at quality 90, enforces size/pixel limits, and returns the
// base64-encoded JPEG payload.
func LoadJPEGBase64(path string) (string, error) {
	resolved := ExpandHomePath(path)
	if resolved == "" {
		return "", fmt.Errorf("file path is required")
	}
	info, err := os.Stat(resolved)
	if err != nil {
		return "", fmt.Errorf("read avatar %q: %w", path, err)
	}
	if !info.Mode().IsRegular() {
		return "", fmt.Errorf("avatar path %q must be a regular file", path)
	}
	if info.Size() > MaxInputBytes {
		return "", fmt.Errorf("avatar file exceeds 8 MiB input limit (%d bytes)", info.Size())
	}
	// #nosec G304 -- path is explicitly supplied by the user for avatar upload.
	data, err := os.ReadFile(resolved)
	if err != nil {
		return "", fmt.Errorf("read avatar %q: %w", path, err)
	}

	// Fast path: keep valid JPEGs untouched to avoid lossy re-encoding.
	if _, err := jpeg.DecodeConfig(bytes.NewReader(data)); err == nil {
		if len(data) > MaxJPEGBytes {
			return "", fmt.Errorf("avatar JPEG exceeds 2 MiB limit (%d bytes)", len(data))
		}
		return base64.StdEncoding.EncodeToString(data), nil
	}

	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return "", fmt.Errorf("avatar file must be a valid image (JPEG, PNG, GIF, WebP, BMP, TIFF): %w", err)
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || int64(cfg.Width)*int64(cfg.Height) > MaxPixels {
		return "", fmt.Errorf("avatar image dimensions %dx%d exceed maximum allowed size", cfg.Width, cfg.Height)
	}

	src, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return "", fmt.Errorf("decode avatar image %q: %w", path, err)
	}

	// Composite onto opaque white so transparent PNG/GIF/WebP regions do not turn black.
	bounds := src.Bounds()
	dst := image.NewRGBA(image.Rect(0, 0, bounds.Dx(), bounds.Dy()))
	draw.Draw(dst, dst.Bounds(), image.NewUniform(color.White), image.Point{}, draw.Src)
	draw.Draw(dst, dst.Bounds(), src, bounds.Min, draw.Over)

	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, dst, &jpeg.Options{Quality: jpegQuality}); err != nil {
		return "", fmt.Errorf("encode avatar as JPEG: %w", err)
	}
	if buf.Len() > MaxJPEGBytes {
		return "", fmt.Errorf("converted avatar JPEG exceeds 2 MiB limit (%d bytes)", buf.Len())
	}
	return base64.StdEncoding.EncodeToString(buf.Bytes()), nil
}

// FormatPhotoSummary renders a compact human-readable summary of one or more
// base64-encoded JPEG_PHOTO values rather than printing raw image data.
func FormatPhotoSummary(values []string) string {
	count := 0
	approxBytes := 0
	for _, v := range values {
		if v == "" {
			continue
		}
		count++
		approxBytes += (len(v) * 3) / 4
	}
	if count == 0 {
		return "—"
	}
	if count == 1 {
		if approxBytes >= 1024 {
			return fmt.Sprintf("Set (%d KB)", approxBytes/1024)
		}
		return fmt.Sprintf("Set (%d B)", approxBytes)
	}
	if approxBytes >= 1024 {
		return fmt.Sprintf("%d images (%d KB total)", count, approxBytes/1024)
	}
	return fmt.Sprintf("%d images (%d B total)", count, approxBytes)
}
