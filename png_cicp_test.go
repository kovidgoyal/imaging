package imaging

import (
	"bytes"
	"encoding/binary"
	"hash/crc32"
	"image"
	"image/color"
	"image/png"
	"testing"

	"github.com/kovidgoyal/imaging/prism/meta"
	"github.com/kovidgoyal/imaging/prism/meta/pngmeta"
	"github.com/stretchr/testify/require"
)

// A single pixel PNG with a cICP chunk
func png_with_cicp(t *testing.T, pixel color.NRGBA, payload ...byte) []byte {
	img := image.NewNRGBA(image.Rect(0, 0, 1, 1))
	img.SetNRGBA(0, 0, pixel)
	var b bytes.Buffer
	require.NoError(t, png.Encode(&b, img))
	const end_of_ihdr = 8 + 25
	// the chunk type is deliberately not taken from the pngmeta package
	chunk := append([]byte("cICP"), payload...)
	ans := append([]byte{}, b.Bytes()[:end_of_ihdr]...)
	ans = binary.BigEndian.AppendUint32(ans, uint32(len(payload)))
	ans = append(ans, chunk...)
	ans = binary.BigEndian.AppendUint32(ans, crc32.ChecksumIEEE(chunk))
	return append(ans, b.Bytes()[end_of_ihdr:]...)
}

func TestPNGcICP(t *testing.T) {
	pixel := color.NRGBA{200, 100, 50, 128}
	decode := func(data []byte) color.NRGBA {
		img, err := Decode(bytes.NewReader(data), Backends(GO_IMAGE))
		require.NoError(t, err)
		return color.NRGBAModel.Convert(img.At(0, 0)).(color.NRGBA)
	}
	metadata := func(data []byte) *meta.Data {
		md, err := pngmeta.ExtractMetadata(bytes.NewReader(data))
		require.NoError(t, err)
		return md
	}

	data := png_with_cicp(t, pixel, 12, 13, 0, 1)
	require.Equal(t, meta.DISPLAY_P3, metadata(data).CICP)
	require.False(t, metadata(data).IsSRGB())
	// Display P3 converted to sRGB
	require.Equal(t, color.NRGBA{215, 93, 31, 128}, decode(data))

	data = png_with_cicp(t, pixel, 1, 13, 0, 1)
	require.True(t, metadata(data).IsSRGB())
	require.Equal(t, pixel, decode(data))

	// unspecified values are ignored
	data = png_with_cicp(t, pixel, 2, 2, 0, 1)
	require.True(t, metadata(data).IsSRGB())
	require.Equal(t, pixel, decode(data))

	// including an unspecified transfer function with known primaries
	data = png_with_cicp(t, pixel, 1, 2, 0, 1)
	require.Equal(t, pixel, decode(data))

	// 8 is linear
	data = png_with_cicp(t, pixel, 1, 8, 0, 1)
	require.Equal(t, color.NRGBA{229, 168, 122, 128}, decode(data))

	// as are chunks of the wrong size
	for _, payload := range [][]byte{nil, {12}, {12, 13, 0}, {12, 13, 0, 1, 0}} {
		data = png_with_cicp(t, pixel, payload...)
		require.False(t, metadata(data).CICP.IsSet)
		require.Equal(t, pixel, decode(data))
	}
}
