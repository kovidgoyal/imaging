package imaging

import (
	"bytes"
	"image/color"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/kovidgoyal/imaging/magick"
	"github.com/kovidgoyal/imaging/prism/meta/autometa"
	"github.com/stretchr/testify/require"
)

// A little endian 2x3 CMYK TIFF, which Go cannot decode
func cmyk_tiff(bits uint16) []byte {
	le16 := func(b []byte, v uint16) []byte { return append(b, byte(v), byte(v>>8)) }
	le32 := func(b []byte, v uint32) []byte { return le16(le16(b, uint16(v)), uint16(v>>16)) }
	const num_entries = 9
	const bits_offset = 8 + 2 + num_entries*12 + 4
	const data_offset = bits_offset + 8
	data_size := 2 * 3 * 4 * uint32(bits/8)
	b := le32([]byte("II*\x00"), 8)
	b = le16(b, num_entries)
	entry := func(tag, datatype uint16, count, value uint32) {
		b = le32(le32(le16(le16(b, tag), datatype), count), value)
	}
	entry(256, 4, 1, 2) // width
	entry(257, 3, 1, 3) // height
	entry(258, 3, 4, bits_offset)
	entry(259, 3, 1, 1)           // no compression
	entry(262, 3, 1, 5)           // CMYK
	entry(273, 4, 1, data_offset) // strip offset
	entry(277, 3, 1, 4)           // samples per pixel
	entry(278, 3, 1, 3)           // rows per strip
	entry(279, 4, 1, data_size)
	b = le32(b, 0)
	for range 4 {
		b = le16(b, bits)
	}
	return append(b, make([]byte, data_size)...)
}

func TestCMYKTIFFMetadata(t *testing.T) {
	for _, bits := range []uint16{8, 16} {
		data := cmyk_tiff(bits)
		md, stream, err := autometa.Load(io.MultiReader(bytes.NewReader(data)))
		require.NoError(t, err)
		require.Equal(t, TIFF, md.Format)
		require.Equal(t, []uint32{2, 3, uint32(bits)}, []uint32{md.PixelWidth, md.PixelHeight, md.BitsPerComponent})
		all, err := io.ReadAll(stream)
		require.NoError(t, err)
		require.Equal(t, data, all)
	}
	_, err := Decode(bytes.NewReader(cmyk_tiff(8)), Backends(GO_IMAGE))
	require.ErrorContains(t, err, "color model")
	// truncated files must not panic
	data := cmyk_tiff(8)
	for n := range len(data) {
		_, _, _ = autometa.Load(bytes.NewReader(data[:n]))
	}
}

func TestCMYKTIFFWithMagick(t *testing.T) {
	if !magick.HasMagick() {
		t.Skip("ImageMagick not available")
	}
	for name, args := range map[string][]string{
		"no profile":   nil,
		"with profile": {"-profile", "prism/meta/icc/test-profiles/cmyk.icc"},
	} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "a.tif")
			cmd := append([]string{"-size", "30x20", "xc:cmyk(0,255,255,0)"}, args...)
			out, err := exec.Command(magick.MagickExe(), append(cmd, path)...).CombinedOutput()
			require.NoError(t, err, string(out))
			data, err := os.ReadFile(path)
			require.NoError(t, err)
			for _, opts := range [][]DecodeOption{nil, {MaxPixels(600), AllowMagickWithMaxPixels(true)}} {
				img, _, err := DecodeAll(bytes.NewReader(data), opts...)
				require.NoError(t, err)
				require.Equal(t, TIFF, img.Metadata.Format)
				require.Equal(t, uint32(30), img.Metadata.PixelWidth)
				// the CMYK color is a red
				c := color.NRGBAModel.Convert(img.Frames[0].Image.At(1, 1)).(color.NRGBA)
				t.Log(c)
				require.Greater(t, c.R, uint8(180))
				require.Less(t, c.G, uint8(80))
				require.Less(t, c.B, uint8(80))
				require.Equal(t, uint8(255), c.A)
			}
			_, _, err = DecodeAll(bytes.NewReader(data), MaxPixels(599), AllowMagickWithMaxPixels(true))
			require.ErrorIs(t, err, ErrTooManyPixels)
		})
	}
}
