package autometa

import (
	"bytes"
	"image"
	"io"
	"testing"

	"github.com/kovidgoyal/imaging/types"
	"github.com/stretchr/testify/require"
	"golang.org/x/image/tiff"
)

func TestNonSeekableStreams(t *testing.T) {
	var b bytes.Buffer
	require.NoError(t, tiff.Encode(&b, image.NewNRGBA(image.Rect(0, 0, 3, 2)), nil))
	for _, data := range [][]byte{
		b.Bytes(), []byte("P6\n1 1\n255\n\x00\x00\x00"), []byte("BM not really a bitmap"), []byte("junk"), nil,
	} {
		// hide the Seek() method
		md, stream, err := Load(io.MultiReader(bytes.NewReader(data)))
		if len(data) > 8 {
			require.NoError(t, err)
		}
		all, err := io.ReadAll(stream)
		require.NoError(t, err)
		require.Equal(t, string(data), string(all))
		if bytes.Equal(data, b.Bytes()) {
			require.Equal(t, types.TIFF, md.Format)
			require.Equal(t, uint32(3), md.PixelWidth)
		}
	}
}
