// Package codecs registers optional BMP, TIFF, and WebP decoders with Go's
// standard [image] registry so [github.com/pixelrazor/lldap-tui/internal/avatar.LoadJPEGBase64]
// can auto-convert those formats into JPEG.
package codecs

import (
	_ "golang.org/x/image/bmp"  // register BMP decoder for image.Decode avatar auto-conversion
	_ "golang.org/x/image/tiff" // register TIFF decoder for image.Decode avatar auto-conversion
	_ "golang.org/x/image/webp" // register WebP decoder for image.Decode avatar auto-conversion
)
