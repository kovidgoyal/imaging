package imaging

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"testing"

	"github.com/kovidgoyal/imaging/prism/meta/icc"
	"github.com/stretchr/testify/require"
)

// An animated PNG with a default image that is not part of the animation. The
// default image and the single animation frame have the same pixels.
func apng_with_default_image(t *testing.T, img image.Image, color_chunk []byte) []byte {
	var b bytes.Buffer
	require.NoError(t, png.Encode(&b, img))
	d := b.Bytes()
	const end_of_ihdr = 8 + 25
	idat := d[end_of_ihdr : len(d)-12]
	// these images are small enough to have only a single IDAT chunk
	require.EqualValues(t, len(idat)-12, binary.BigEndian.Uint32(idat))
	fdat := png_chunk("fdAT", append([]byte{0, 0, 0, 1}, idat[8:len(idat)-4]...))
	return join(d[:end_of_ihdr], color_chunk, png_chunk("acTL", []byte{0, 0, 0, 1, 0, 0, 0, 0}), idat,
		fctl(uint32(img.Bounds().Dx()), uint32(img.Bounds().Dy()), 0, 0), fdat, png_chunk("IEND", nil))
}

func iccp_chunk(t *testing.T, profile []byte) []byte {
	b := bytes.NewBufferString("profile\x00\x00")
	w := zlib.NewWriter(b)
	_, err := w.Write(profile)
	require.NoError(t, err)
	require.NoError(t, w.Close())
	return png_chunk("iCCP", b.Bytes())
}

func TestDefaultImage(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 4, 3))
	for i := range src.Pix {
		src.Pix[i] = uint8(20 * (i % 12))
		if i%4 == 3 {
			src.Pix[i] = 128
		}
	}
	src.SetNRGBA(0, 0, color.NRGBA{200, 100, 50, 128})
	open := func(t *testing.T, color_chunk []byte, opts ...DecodeOption) *Image {
		img, _, err := DecodeAll(bytes.NewReader(apng_with_default_image(t, src, color_chunk)), append(opts, Backends(GO_IMAGE))...)
		require.NoError(t, err)
		require.NotNil(t, img.DefaultImage)
		require.Len(t, img.Frames, 1)
		return img
	}
	// whatever is done to the frame must be done to the default image
	check := func(t *testing.T, img *Image) {
		t.Helper()
		require.Equal(t, img.Frames[0].Image.Bounds(), img.DefaultImage.Bounds())
		require.Equal(t, AsNRGBA(img.Frames[0].Image).Pix, AsNRGBA(img.DefaultImage).Pix)
		require.EqualValues(t, img.Bounds().Dx(), img.Metadata.PixelWidth)
		require.EqualValues(t, img.Bounds().Dy(), img.Metadata.PixelHeight)
	}
	display_p3 := png_chunk("cICP", []byte{12, 13, 0, 1})

	t.Run("cicp", func(t *testing.T) {
		img := open(t, display_p3)
		check(t, img)
		require.Equal(t, color.NRGBA{215, 93, 31, 128}, AsNRGBA(img.SingleFrame()).NRGBAAt(0, 0))
		img = open(t, display_p3, ColorSpace(NO_CHANGE_OF_COLORSPACE))
		check(t, img)
		require.Equal(t, src.Pix, AsNRGBA(img.DefaultImage).Pix)
	})
	t.Run("icc", func(t *testing.T) {
		adobe, err := OpenAll("testdata/jxl/adobergb-lossless-icc.jxl", ColorSpace(NO_CHANGE_OF_COLORSPACE), Backends(GO_IMAGE))
		require.NoError(t, err)
		profile, err := adobe.Metadata.ICCProfileData()
		require.NoError(t, err)
		img := open(t, iccp_chunk(t, profile))
		check(t, img)
		require.NotEqual(t, src.Pix, AsNRGBA(img.DefaultImage).Pix)
		img = open(t, iccp_chunk(t, icc.Srgb_xyz_profile_data))
		check(t, img)
		require.Equal(t, src.Pix, AsNRGBA(img.DefaultImage).Pix)
	})
	for name, transform := range map[string]func(*Image){
		"fliph": (*Image).FlipH, "flipv": (*Image).FlipV, "transpose": (*Image).Transpose, "transverse": (*Image).Transverse,
		"rotate90": (*Image).Rotate90, "rotate180": (*Image).Rotate180, "rotate270": (*Image).Rotate270,
		"resize":     func(img *Image) { img.Resize(8, 9, Lanczos) },
		"background": func(img *Image) { img.PasteOntoBackground(color.White) },
	} {
		t.Run(name, func(t *testing.T) {
			img := open(t, nil)
			transform(img)
			check(t, img)
		})
	}
}
