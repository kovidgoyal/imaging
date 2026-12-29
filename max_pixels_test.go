package imaging

import (
	"bytes"
	"encoding/binary"
	"hash/crc32"
	"image"
	"image/color/palette"
	"image/gif"
	"image/jpeg"
	"image/png"
	"io"
	"os"
	"runtime"
	"testing"

	"github.com/kovidgoyal/imaging/apng"
	"github.com/kovidgoyal/imaging/webp"
	"github.com/kovidgoyal/jxl"
	"github.com/stretchr/testify/require"
	"golang.org/x/image/bmp"
	"golang.org/x/image/tiff"
)

func png_chunk(name string, data []byte) []byte {
	c := append([]byte(name), data...)
	ans := binary.BigEndian.AppendUint32(nil, uint32(len(data)))
	ans = append(ans, c...)
	return binary.BigEndian.AppendUint32(ans, crc32.ChecksumIEEE(c))
}

func fctl(width, height, x, y uint32) []byte {
	var b []byte
	for _, v := range []uint32{0, width, height, x, y} {
		b = binary.BigEndian.AppendUint32(b, v)
	}
	return png_chunk("fcTL", append(b, 0, 1, 0, 1, 0, 0))
}

// Split a PNG of the specified size into its IHDR and IDAT chunks
func png_parts(t *testing.T, width, height int) (header, idat []byte) {
	var b bytes.Buffer
	require.NoError(t, png.Encode(&b, image.NewNRGBA(image.Rect(0, 0, width, height))))
	d := b.Bytes()
	const end_of_ihdr, iend_size = 8 + 25, 12
	return d[:end_of_ihdr], d[end_of_ihdr : len(d)-iend_size]
}

func join(parts ...[]byte) []byte { return bytes.Join(parts, nil) }

func require_small_allocations(t *testing.T, f func()) {
	t.Helper()
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	f()
	runtime.ReadMemStats(&after)
	require.Less(t, after.TotalAlloc-before.TotalAlloc, uint64(16*1024*1024))
}

func TestAPNGFrameSizes(t *testing.T) {
	header, idat := png_parts(t, 4, 4)
	actl := png_chunk("acTL", []byte{0, 0, 0, 1, 0, 0, 0, 0})
	iend := png_chunk("IEND", nil)
	// fdAT is IDAT with a sequence number
	fdat := png_chunk("fdAT", append([]byte{0, 0, 0, 1}, idat[8:len(idat)-4]...))
	for name, data := range map[string][]byte{
		"huge first frame":       join(header, fctl(100000, 100000, 0, 0), idat, iend),
		"huge animated frame":    join(header, actl, fctl(100000, 100000, 0, 0), idat, iend),
		"small first frame":      join(header, actl, fctl(2, 2, 0, 0), idat, iend),
		"offset first frame":     join(header, actl, fctl(4, 4, 1, 0), idat, iend),
		"huge later frame":       join(header, actl, fctl(4, 4, 0, 0), idat, fctl(100000, 100000, 0, 0), fdat, iend),
		"frame outside image":    join(header, actl, fctl(4, 4, 0, 0), idat, fctl(4, 4, 1, 0), fdat, iend),
		"overflowing offset":     join(header, actl, fctl(4, 4, 0, 0), idat, fctl(4, 4, 0xffffffff, 0), fdat, iend),
		"empty frame":            join(header, actl, fctl(4, 4, 0, 0), idat, fctl(0, 4, 0, 0), fdat, iend),
		"frame before the image": join(header[:8], fctl(4, 4, 0, 0), header[8:], idat, iend),
	} {
		t.Run(name, func(t *testing.T) {
			require_small_allocations(t, func() {
				_, err := apng.DecodeAll(bytes.NewReader(data))
				require.Error(t, err)
				_, _, err = DecodeAll(bytes.NewReader(data), Backends(GO_IMAGE))
				require.Error(t, err)
			})
		})
	}
	_, err := apng.DecodeAll(bytes.NewReader(join(header, actl, fctl(4, 4, 0, 0), idat, fctl(4, 4, 0, 0), fdat, iend)))
	require.NoError(t, err)
}

// Check that decoding works with a limit of exactly num_pixels, but not less
func check_limit(t *testing.T, data []byte, num_pixels int64) {
	t.Helper()
	for _, r := range []func() io.Reader{
		func() io.Reader { return bytes.NewReader(data) },
		// not seekable
		func() io.Reader { return io.MultiReader(bytes.NewReader(data)) },
	} {
		img, _, err := DecodeAll(r(), MaxPixels(num_pixels))
		require.NoError(t, err)
		require.NotNil(t, img)
		_, _, err = DecodeAll(r(), MaxPixels(num_pixels-1))
		require.ErrorIs(t, err, ErrTooManyPixels)
	}
}

func TestMaxPixels(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 30, 20))
	encode := func(f func(w io.Writer) error) []byte {
		var b bytes.Buffer
		require.NoError(t, f(&b))
		return b.Bytes()
	}
	paletted := image.NewPaletted(img.Rect, palette.Plan9)
	animated_gif := encode(func(w io.Writer) error {
		return gif.EncodeAll(w, &gif.GIF{Image: []*image.Paletted{paletted, paletted, paletted}, Delay: []int{1, 1, 1}})
	})
	animation := &Image{Frames: []*Frame{{Number: 1, Image: img}, {Number: 2, Image: img}, {Number: 3, Image: img}}}
	for name, c := range map[string]struct {
		data   []byte
		pixels int64
	}{
		"png":  {encode(func(w io.Writer) error { return png.Encode(w, img) }), 600},
		"jpeg": {encode(func(w io.Writer) error { return jpeg.Encode(w, img, nil) }), 600},
		"gif":  {encode(func(w io.Writer) error { return gif.Encode(w, paletted, nil) }), 600},
		"bmp":  {encode(func(w io.Writer) error { return bmp.Encode(w, img) }), 600},
		"tiff": {encode(func(w io.Writer) error { return tiff.Encode(w, img, nil) }), 600},
		"ppm":  {append([]byte("P6\n30 20\n255\n"), make([]byte, 1800)...), 600},
		"jxl":  {encode(func(w io.Writer) error { return jxl.Encode(w, img) }), 600},

		"animated gif": {animated_gif, 1800},
		"apng":         {encode(animation.EncodeAsPNG), 1800},
	} {
		t.Run(name, func(t *testing.T) { check_limit(t, c.data, c.pixels) })
	}
	for _, name := range []string{"animated-webp-lossless.webp", "animated-webp-lossy.webp", "animated.webp"} {
		t.Run(name, func(t *testing.T) {
			data, err := os.ReadFile("testdata/" + name)
			require.NoError(t, err)
			a, err := webp.DecodeAnimated(bytes.NewReader(data))
			require.NoError(t, err)
			total := int64(0)
			for _, f := range a.Frames {
				total += int64(f.Header.FrameWidth) * int64(f.Header.FrameHeight)
			}
			// the canvas is checked too
			check_limit(t, data, max(total, int64(a.Config.Width)*int64(a.Config.Height)))
		})
	}

	_, _, err := DecodeAll(bytes.NewReader([]byte("not an image")), MaxPixels(100))
	require.Error(t, err)
	_, _, err = DecodeAll(bytes.NewReader(animated_gif), MaxPixels(10000), Backends(MAGICK_IMAGE))
	require.ErrorContains(t, err, "ImageMagick")
}

func TestMaxPixelsIsCheckedBeforeAllocating(t *testing.T) {
	// a GIF with a small screen size and many large frames
	frame := image.NewPaletted(image.Rect(0, 0, 1000, 1000), palette.Plan9)
	g := &gif.GIF{}
	for range 100 {
		g.Image = append(g.Image, frame)
		g.Delay = append(g.Delay, 1)
	}
	var b bytes.Buffer
	require.NoError(t, gif.EncodeAll(&b, g))
	require_small_allocations(t, func() {
		_, _, err := DecodeAll(bytes.NewReader(b.Bytes()), MaxPixels(2_000_000))
		require.ErrorIs(t, err, ErrTooManyPixels)
	})
}
