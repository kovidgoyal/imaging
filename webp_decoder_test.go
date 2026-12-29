package imaging

import (
	"bytes"
	"encoding/binary"
	"image"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

// lossless WebP files with transparency set the alpha flag in VP8X, without an
// ALPH chunk
func TestLosslessWebPWithAlphaFlag(t *testing.T) {
	data, err := os.ReadFile("prism/test-images/checkerboard-srgb-vp8l.webp")
	require.NoError(t, err)
	require.Equal(t, "VP8L", string(data[12:16]))
	want, err := Decode(bytes.NewReader(data), Backends(GO_IMAGE))
	require.NoError(t, err)
	w, h := want.Bounds().Dx()-1, want.Bounds().Dy()-1
	vp8x := []byte{'V', 'P', '8', 'X', 10, 0, 0, 0, 1 << 4, 0, 0, 0, byte(w), byte(w >> 8), byte(w >> 16), byte(h), byte(h >> 8), byte(h >> 16)}
	extended := join(data[:12], vp8x, data[12:])
	binary.LittleEndian.PutUint32(extended[4:], uint32(len(extended)-8))
	got, err := Decode(bytes.NewReader(extended), Backends(GO_IMAGE))
	require.NoError(t, err)
	require.Equal(t, want, got)
}

// image.Decode and imaging.Decode must give the same result for still images
func TestStillWebPDecoding(t *testing.T) {
	paths, err := filepath.Glob("prism/test-images/*.webp")
	require.NoError(t, err)
	require.NotEmpty(t, paths)
	for _, p := range paths {
		data, err := os.ReadFile(p)
		require.NoError(t, err)
		want, format, err := image.Decode(bytes.NewReader(data))
		require.NoError(t, err)
		require.Equal(t, "webp", format)
		got, err := Decode(bytes.NewReader(data), ColorSpace(NO_CHANGE_OF_COLORSPACE), AutoOrientation(false), Backends(GO_IMAGE))
		require.NoError(t, err)
		require.Equal(t, want, got, p)
	}
}
