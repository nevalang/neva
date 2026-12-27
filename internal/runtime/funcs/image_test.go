package funcs

import (
	"image/color"
	"testing"

	"github.com/stretchr/testify/require"
)

// TestCreateImageReadsRowsWithFourBytesPerPixel checks that a 2x2 image keeps
// each pixel in place. The bytes follow the layout of image.NewRGBA, so the
// second row starts 4*width bytes into the slice.
func TestCreateImageReadsRowsWithFourBytesPerPixel(t *testing.T) {
	t.Parallel()

	red := []uint8{255, 0, 0, 255}
	green := []uint8{0, 255, 0, 255}
	blue := []uint8{0, 0, 255, 255}
	white := []uint8{255, 255, 255, 255}

	var pixels []uint8
	for _, pixel := range [][]uint8{red, green, blue, white} {
		pixels = append(pixels, pixel...)
	}

	img := imageMsg{pixels: pixels, width: 2, height: 2}.createImage()

	require.Equal(t, color.RGBA{R: 255, A: 255}, img.At(0, 0))
	require.Equal(t, color.RGBA{G: 255, A: 255}, img.At(1, 0))
	require.Equal(t, color.RGBA{B: 255, A: 255}, img.At(0, 1))
	require.Equal(t, color.RGBA{R: 255, G: 255, B: 255, A: 255}, img.At(1, 1))
}
