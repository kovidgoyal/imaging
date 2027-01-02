package imaging

import (
	"bytes"
	"image"
	"image/color"
	"image/color/palette"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/kovidgoyal/imaging/nrgb"
	"github.com/kovidgoyal/imaging/prism/meta"
	"github.com/kovidgoyal/imaging/prism/meta/jxlmeta"
	"github.com/stretchr/testify/require"
)

func jxl_roundtrip(t *testing.T, img *Image, dopts []DecodeOption, opts ...EncodeOption) *Image {
	t.Helper()
	var b bytes.Buffer
	require.NoError(t, img.EncodeAsJXL(&b, opts...))
	ans, _, err := DecodeAll(&b, append(dopts, Backends(GO_IMAGE))...)
	require.NoError(t, err)
	require.Equal(t, JXL, ans.Metadata.Format)
	return ans
}

func require_same_pixels(t *testing.T, expected, actual image.Image) {
	t.Helper()
	eb, ab := expected.Bounds(), actual.Bounds()
	require.Equal(t, eb.Size(), ab.Size())
	c := func(img image.Image, x, y int) color.NRGBA64 {
		// avoid the precision loss from premultiplying
		if n, ok := img.At(x, y).(color.NRGBA); ok {
			return color.NRGBA64{R: uint16(n.R) * 0x101, G: uint16(n.G) * 0x101, B: uint16(n.B) * 0x101, A: uint16(n.A) * 0x101}
		}
		return color.NRGBA64Model.Convert(img.At(x, y)).(color.NRGBA64)
	}
	for y := range eb.Dy() {
		for x := range eb.Dx() {
			if e, a := c(expected, eb.Min.X+x, eb.Min.Y+y), c(actual, ab.Min.X+x, ab.Min.Y+y); e != a {
				t.Fatalf("pixel at %d, %d: expected %v got %v", x, y, e, a)
			}
		}
	}
}

func jxl_test_images() map[string]image.Image {
	r := image.Rect(0, 0, 37, 23)
	rgb, nrgba, gray, gray16 := nrgb.NewNRGB(r), image.NewNRGBA(r), image.NewGray(r), image.NewGray16(r)
	deep, paletted := image.NewNRGBA64(r), image.NewPaletted(r, palette.Plan9)
	for y := range r.Dy() {
		for x := range r.Dx() {
			c := color.NRGBA{R: uint8(x * 6), G: uint8(y * 11), B: uint8(x * y), A: uint8(255 - x)}
			nrgba.SetNRGBA(x, y, c)
			c.A = 255
			rgb.Set(x, y, c)
			gray.SetGray(x, y, color.Gray{Y: uint8(x*5 + y)})
			gray16.SetGray16(x, y, color.Gray16{Y: uint16(x*1733 + y)})
			deep.SetNRGBA64(x, y, color.NRGBA64{R: uint16(x * 1733), G: uint16(y * 2801), B: uint16(x * y * 71), A: uint16(65535 - x)})
			paletted.SetColorIndex(x, y, uint8(x*y))
		}
	}
	sub := image.Rect(5, 3, 30, 20)
	return map[string]image.Image{
		"rgb": rgb, "nrgba": nrgba, "gray": gray, "gray16": gray16, "nrgba64": deep, "paletted": paletted,
		"sub rgb": rgb.SubImage(sub), "sub nrgba": nrgba.SubImage(sub), "sub gray": gray.SubImage(sub), "sub gray16": gray16.SubImage(sub),
	}
}

func TestJXLEncodeStill(t *testing.T) {
	for name, img := range jxl_test_images() {
		t.Run(name, func(t *testing.T) {
			var b bytes.Buffer
			require.NoError(t, Encode(&b, img, JXL, JXLLossless(true)))
			actual, err := Decode(&b, Backends(GO_IMAGE))
			require.NoError(t, err)
			require_same_pixels(t, img, actual)
			if is_gray_type(img) {
				require.IsType(t, img, actual)
			}
			require_same_pixels(t, img, jxl_roundtrip(t, &Image{Frames: []*Frame{{Image: img}}}, nil, JXLLossless(true)).Frames[0].Image)
		})
	}
	img, err := OpenAll("testdata/flowers_small.png", Backends(GO_IMAGE))
	require.NoError(t, err)
	compare_images(t, img, jxl_roundtrip(t, img, nil), 2)
	size := func(opts ...EncodeOption) int {
		var b bytes.Buffer
		require.NoError(t, Encode(&b, img.Frames[0].Image, JXL, opts...))
		return b.Len()
	}
	require.Equal(t, size(), size(JXLQuality(90), JXLEffort(7)))
	require.Less(t, size(JXLQuality(50)), size())
	// out of range values are clamped rather than meaning the default
	require.Equal(t, size(JXLQuality(1)), size(JXLQuality(0)))
	require.Equal(t, size(JXLQuality(100)), size(JXLQuality(1000)))
	require.Equal(t, size(JXLLossless(true), JXLEffort(1)), size(JXLLossless(true), JXLEffort(0)))

	require.Error(t, (&Image{}).EncodeAsJXL(&bytes.Buffer{}))
	// the default image is used only when there is no animation
	other := New(4, 4, color.NRGBA{R: 255, A: 255})
	require_same_pixels(t, other, jxl_roundtrip(t, &Image{DefaultImage: other, Frames: img.Frames}, nil, JXLLossless(true)).Frames[0].Image)

	path := filepath.Join(t.TempDir(), "a.jxl")
	require.NoError(t, img.SaveAsJXL(path, 0o600, JXLLossless(true)))
	saved, err := OpenAll(path, Backends(GO_IMAGE))
	require.NoError(t, err)
	require_same_pixels(t, img.Frames[0].Image, saved.Frames[0].Image)
}

func TestJXLEncodeAnimation(t *testing.T) {
	for _, name := range []string{
		"animated.gif", "animated.apng", "animated.webp", "animated-webp-lossless.webp", "apple.gif",
		"disposal-background-with-delay.gif", "jxl/animated.jxl",
	} {
		t.Run(name, func(t *testing.T) {
			img, err := OpenAll(filepath.Join("testdata", name), Backends(GO_IMAGE))
			require.NoError(t, err)
			original, pristine := img.Frames[1].Image, img.Clone()
			actual := jxl_roundtrip(t, img, nil, JXLLossless(true), JXLEffort(1))
			require.Same(t, original, img.Frames[1].Image, "encoding must not modify the image")
			for i, f := range pristine.Frames {
				require.Equal(t, f, img.Frames[i])
			}
			pristine.Coalesce()
			var expected []*Frame
			for i, f := range pristine.Frames {
				if f.Delay > 0 || i == len(pristine.Frames)-1 {
					expected = append(expected, f)
				}
			}
			require.Equal(t, len(expected), len(actual.Frames))
			require.Equal(t, img.LoopCount, actual.LoopCount)
			for i, f := range actual.Frames {
				require_same_pixels(t, expected[i].Image, f.Image)
				require.InDelta(t, max(time.Millisecond, expected[i].Delay), f.Delay, float64(time.Microsecond))
			}
		})
	}

	// 16-bit images are preserved when no compositing is needed
	deep := image.NewNRGBA64(image.Rect(0, 0, 8, 8))
	for i := range deep.Pix {
		deep.Pix[i] = uint8(i * 7)
	}
	deep2 := ClonePreservingType(deep).(*image.NRGBA64)
	deep2.Pix[1]++
	frames := func(delays ...time.Duration) *Image {
		ans := &Image{LoopCount: 3}
		for i, d := range delays {
			img := deep
			if i%2 == 1 {
				img = deep2
			}
			ans.Frames = append(ans.Frames, &Frame{Number: uint(i + 1), Image: img, Replace: true, Delay: d})
		}
		return ans
	}
	actual := jxl_roundtrip(t, frames(50*time.Millisecond, 0, 33*time.Millisecond, 20*time.Millisecond), nil, JXLLossless(true))
	require.Len(t, actual.Frames, 3)
	require.EqualValues(t, 3, actual.LoopCount)
	for i, img := range []image.Image{deep, deep, deep2} {
		require_same_pixels(t, img, actual.Frames[i].Image)
	}
	require.Len(t, jxl_roundtrip(t, frames(0, 0), nil).Frames, 2, "frames kept when none has a delay")
	require.Len(t, jxl_roundtrip(t, frames(0, time.Second), nil).Frames, 1)
	require.Len(t, jxl_roundtrip(t, frames(100*time.Hour, -time.Second, time.Second), nil).Frames, 2)
}

func TestJXLEncodeColorSpace(t *testing.T) {
	keep := []DecodeOption{ColorSpace(NO_CHANGE_OF_COLORSPACE), Backends(GO_IMAGE)}
	open := func(name string, opts ...DecodeOption) *Image {
		img, err := OpenAll(filepath.Join("testdata", "jxl", name), append(opts, Backends(GO_IMAGE))...)
		require.NoError(t, err)
		return img
	}
	for _, name := range []string{
		"lossless-displayp3.jxl", "lossless-adobe98.jxl", "lossless-prophoto.jxl", "adobergb-lossless-icc.jxl",
		"lossless-gra-d65-rel-g0-4545454.jxl", "lossless-rgb-d65-srg-rel-709.jxl", "lossless-rgb-d65-202-rel-peq.jxl",
		"lossless-rgb-d65-202-rel-hlg.jxl", "lossless-rgb-dci-dci-rel-dci.jxl", "gray-pq.jxl", "srgb-lossless.jxl",
	} {
		t.Run(name, func(t *testing.T) {
			original, converted := open(name, keep...), open(name)
			// the samples and the color space are kept
			actual := jxl_roundtrip(t, original, keep, JXLLossless(true))
			require_same_pixels(t, original.Frames[0].Image, actual.Frames[0].Image)
			require.Equal(t, original.Metadata.IsSRGB(), actual.Metadata.IsSRGB())
			compare_images(t, converted, jxl_roundtrip(t, original, nil, JXLLossless(true)), 0.01)
			// Also in clones
			compare_images(t, converted, jxl_roundtrip(t, original.Clone(), nil, JXLLossless(true)), 0.01)
			compare_images(t, converted, jxl_roundtrip(t, original, nil, JXLQuality(100)), 1.5)
			// Metadata has the original color space even though the pixels
			// are converted, which must not be stored
			actual = jxl_roundtrip(t, converted, keep, JXLLossless(true))
			require.True(t, actual.Metadata.IsSRGB())
			require_same_pixels(t, converted.Frames[0].Image, actual.Frames[0].Image)
		})
	}

	// Gray profiles with pixels not stored as gray
	gray := open("lossless-gra-d65-rel-g0-4545454.jxl", keep...)
	expected := gray.Frames[0].Image
	gray.Frames[0].Image = AsNRGBA(expected)
	actual := jxl_roundtrip(t, gray, keep, JXLLossless(true))
	require.IsType(t, &image.Gray{}, actual.Frames[0].Image)
	require_same_pixels(t, expected, actual.Frames[0].Image)
	translucent := Clone(expected)
	for i := 3; i < len(translucent.Pix); i += 4 {
		translucent.Pix[i] = uint8(i/4)%200 + 1
	}
	gray.Frames[0].Image = translucent
	require_same_pixels(t, translucent, jxl_roundtrip(t, gray, keep, JXLLossless(true)).Frames[0].Image)
	f := *gray.Frames[0]
	gray.Frames = append(gray.Frames, &f)
	require.Error(t, gray.EncodeAsJXL(&bytes.Buffer{}))
	gray.Frames = gray.Frames[:1]
	translucent.Pix[0] ^= 0xff
	require.Error(t, gray.EncodeAsJXL(&bytes.Buffer{}))

	// RGB profiles with gray pixels
	rgb := open("adobergb-lossless-icc.jxl", keep...)
	for _, name := range []string{"gray", "gray16", "sub gray", "sub gray16"} {
		img := jxl_test_images()[name]
		rgb.Frames[0].Image = img
		actual := jxl_roundtrip(t, rgb, keep, JXLLossless(true))
		require_same_pixels(t, img, actual.Frames[0].Image)
		require.False(t, actual.Metadata.IsSRGB())
	}

	// unknown or unsupported color spaces are an error rather than mislabelled
	rgb.Metadata.SetICCProfileData(bytes.Repeat([]byte{'x'}, 200))
	require.Error(t, rgb.EncodeAsJXL(&bytes.Buffer{}))
	rgb.Metadata.SetICCProfileError(os.ErrInvalid)
	require.ErrorIs(t, rgb.EncodeAsJXL(&bytes.Buffer{}), os.ErrInvalid)
	rgb.Metadata = nil
	require.NoError(t, rgb.EncodeAsJXL(&bytes.Buffer{}))
}

// Every color space that can be converted to sRGB and that JPEG XL can
// represent must convert the same way after being stored in a JPEG XL image
func TestJXLEncodeCICP(t *testing.T) {
	src := jxl_test_images()["rgb"]
	num := 0
	for p := range 30 {
		for tc := range 20 {
			cicp := meta.CodingIndependentCodePoints{ColorPrimaries: uint8(p), TransferCharacteristics: uint8(tc), VideoFullRange: 1, IsSet: true}
			pipeline := cicp.PipelineToSRGB()
			if pipeline == nil || cicp.IsSRGB() {
				continue
			}
			md := &meta.Data{CICP: cicp}
			if c, _, err := jxlmeta.EncodingColor(md); err != nil {
				require.Nil(t, c)
				continue
			}
			num++
			img := &Image{Metadata: md, Frames: []*Frame{{Image: src}}, has_original_colors: true}
			if p != 1 && p != 9 && p != 12 {
				// Our decoder does chromatic adaptation for these and does
				// not support HDR with them, so only check encoding
				require.NoError(t, img.EncodeAsJXL(&bytes.Buffer{}, JXLLossless(true), JXLEffort(1)))
				continue
			}
			actual := jxl_roundtrip(t, img, nil, JXLLossless(true), JXLEffort(1))
			if (tc == 4 || tc == 5) && p != 1 {
				// Gamma is read back as an ICC profile, and unlike with CICP
				// converting those maps out of gamut colors
				continue
			}
			expected, err := convert(pipeline, ClonePreservingType(src))
			require.NoError(t, err)
			for i, e := range AsNRGBA(expected).Pix {
				require.InDelta(t, e, AsNRGBA(actual.Frames[0].Image).Pix[i], 1, cicp.String())
			}
		}
	}
	require.Greater(t, num, 20)
}

// Check the files with an independent decoder
func TestJXLEncodeWithLibjxl(t *testing.T) {
	djxl, err := exec.LookPath("djxl")
	if err != nil {
		t.Skip("djxl not available, skipping test")
	}
	dir := t.TempDir()
	decode := func(t *testing.T, name string, img *Image, opts ...EncodeOption) *Image {
		src, dest := filepath.Join(dir, name+".jxl"), filepath.Join(dir, name+".apng")
		require.NoError(t, img.SaveAsJXL(src, 0o600, opts...))
		out, err := exec.Command(djxl, src, dest).CombinedOutput()
		require.NoError(t, err, string(out))
		ans, err := OpenAll(dest, Backends(GO_IMAGE))
		require.NoError(t, err)
		return ans
	}
	for name, img := range jxl_test_images() {
		t.Run(name, func(t *testing.T) {
			require_same_pixels(t, img, decode(t, name, &Image{Frames: []*Frame{{Image: img}}}, JXLLossless(true)).Frames[0].Image)
		})
	}
	for _, name := range []string{"lossless-displayp3.jxl", "adobergb-lossless-icc.jxl"} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join("testdata", "jxl", name)
			original, err := OpenAll(path, ColorSpace(NO_CHANGE_OF_COLORSPACE), Backends(GO_IMAGE))
			require.NoError(t, err)
			expected, err := OpenAll(path, Backends(GO_IMAGE))
			require.NoError(t, err)
			compare_images(t, expected, decode(t, name, original, JXLLossless(true)), 0.5)
			compare_images(t, expected, decode(t, name, original), 3)
		})
	}
	t.Run("animation", func(t *testing.T) {
		img, err := OpenAll("testdata/animated.gif", Backends(GO_IMAGE))
		require.NoError(t, err)
		actual := decode(t, "animation", img, JXLLossless(true))
		img.Coalesce()
		actual.Coalesce()
		require.Equal(t, len(img.Frames), len(actual.Frames))
		for i, f := range actual.Frames {
			require.InDelta(t, img.Frames[i].Delay, f.Delay, float64(time.Millisecond))
			compare_images(t, &Image{Frames: img.Frames[i : i+1]}, &Image{Frames: actual.Frames[i : i+1]}, 0.01)
		}
	})
}
