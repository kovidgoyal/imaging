package imaging

import (
	"bytes"
	"image"
	"image/png"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/kovidgoyal/imaging/magick"
	"github.com/stretchr/testify/require"
)

func TestMagickWithMaxPixels(t *testing.T) {
	if !magick.HasMagick() {
		t.Skip("ImageMagick not available")
	}
	tdir := t.TempDir()
	create := func(name string, args ...string) string {
		path := filepath.Join(tdir, name)
		out, err := exec.Command(magick.MagickExe(), append(args, path)...).CombinedOutput()
		require.NoError(t, err, string(out))
		return path
	}
	allow := AllowMagickWithMaxPixels(true)
	check := func(path string, num_pixels int64, opts ...DecodeOption) {
		t.Helper()
		data, err := os.ReadFile(path)
		require.NoError(t, err)
		with := func(n int64) []DecodeOption { return append([]DecodeOption{MaxPixels(n), allow}, opts...) }
		// from a file, a seekable stream and a non-seekable stream
		for _, decode := range []func(int64) error{
			func(n int64) error { _, err := OpenAll(path, with(n)...); return err },
			func(n int64) error { _, _, err := DecodeAll(bytes.NewReader(data), with(n)...); return err },
			func(n int64) error {
				_, _, err := DecodeAll(io.MultiReader(bytes.NewReader(data)), with(n)...)
				return err
			},
		} {
			require.NoError(t, decode(num_pixels))
			require.ErrorIs(t, decode(num_pixels-1), ErrTooManyPixels)
		}
	}
	still := create("a.png", "-size", "30x20", "xc:red")
	check(still, 600, Backends(MAGICK_IMAGE))
	check(create("a.gif", "-size", "30x20", "xc:red", "xc:blue", "xc:green"), 1800, Backends(MAGICK_IMAGE))
	// a format only ImageMagick can read
	psd := create("a.psd", "-size", "30x20", "xc:red")
	check(psd, 1200) // PSD files have a composite image and a layer

	// off by default
	_, err := OpenAll(still, MaxPixels(600), Backends(MAGICK_IMAGE))
	require.ErrorContains(t, err, "AllowMagickWithMaxPixels")
	_, err = OpenAll(psd, MaxPixels(100000))
	require.Error(t, err)

	// the pixels must not be decoded to find out that the image is too large
	var b bytes.Buffer
	require.NoError(t, png.Encode(&b, image.NewGray(image.Rect(0, 0, 8000, 8000))))
	_, _, err = DecodeAll(&b, MaxPixels(1000), allow, Backends(MAGICK_IMAGE))
	require.ErrorIs(t, err, ErrTooManyPixels)
}
