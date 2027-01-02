package imaging

import (
	"image"
	"image/color"
	"path/filepath"
	"testing"

	"github.com/kovidgoyal/imaging/prism/meta"
	"github.com/stretchr/testify/require"
)

// Transforming an animation and then compositing its frames must be the same
// as first compositing the frames and then transforming them.
func TestAnimationTransforms(t *testing.T) {
	// frames of different sizes in every corner, and the middle, of a canvas
	// that is not square
	synthetic := func() *Image {
		img := &Image{Metadata: &meta.Data{PixelWidth: 11, PixelHeight: 7}}
		for i, r := range []image.Rectangle{
			image.Rect(0, 0, 11, 7), image.Rect(0, 0, 3, 2), image.Rect(7, 0, 11, 3), image.Rect(0, 5, 2, 7),
			image.Rect(6, 3, 11, 7), image.Rect(2, 1, 7, 3), image.Rect(0, 2, 11, 3), image.Rect(4, 4, 5, 5),
		} {
			frame := image.NewNRGBA(image.Rect(0, 0, r.Dx(), r.Dy()))
			for y := range r.Dy() {
				for x := range r.Dx() {
					frame.SetNRGBA(x, y, color.NRGBA{R: uint8(30 * i), G: uint8(20 * x), B: uint8(30 * y), A: 255})
				}
			}
			img.Frames = append(img.Frames, &Frame{Number: uint(i + 1), ComposeOnto: uint(i), TopLeft: r.Min, Image: frame})
		}
		return img
	}
	images := map[string]*Image{"synthetic": synthetic()}
	for _, name := range []string{"animated.gif", "animated.apng", "animated.webp", "apple.gif", "disposal-background-with-delay.gif"} {
		img, err := OpenAll(filepath.Join("testdata", name), Backends(GO_IMAGE))
		require.NoError(t, err)
		images[name] = img
	}
	partial := 0
	for name, img := range images {
		for _, f := range img.Frames {
			if f.Bounds() != img.Bounds() {
				partial++
			}
		}
		composited := img.Clone()
		composited.Coalesce()
		for tname, tr := range map[string]struct {
			animation func(*Image)
			single    func(image.Image) image.Image
		}{
			"fliph":      {(*Image).FlipH, FlipH},
			"flipv":      {(*Image).FlipV, FlipV},
			"transpose":  {(*Image).Transpose, Transpose},
			"transverse": {(*Image).Transverse, Transverse},
			"rotate90":   {(*Image).Rotate90, Rotate90},
			"rotate180":  {(*Image).Rotate180, Rotate180},
			"rotate270":  {(*Image).Rotate270, Rotate270},
		} {
			t.Run(name+"/"+tname, func(t *testing.T) {
				t.Parallel()
				actual := img.Clone()
				tr.animation(actual)
				require.EqualValues(t, actual.Bounds().Dx(), actual.Metadata.PixelWidth)
				require.EqualValues(t, actual.Bounds().Dy(), actual.Metadata.PixelHeight)
				for i, f := range actual.Frames {
					require.True(t, f.Bounds().In(actual.Bounds()), "frame %d at %v is outside %v", i+1, f.Bounds(), actual.Bounds())
				}
				actual.Coalesce()
				for i, f := range actual.Frames {
					expected := tr.single(composited.Frames[i].Image)
					require.Equal(t, expected.Bounds(), f.Image.Bounds())
					// not require.Equal() as its diffs are huge
					require.True(t, compareNRGBA(expected, f.Image.(*image.NRGBA), 0), "frame %d differs", i+1)
				}
			})
		}
	}
	require.Greater(t, partial, len(images["synthetic"].Frames)-1, "no real images with partial frames")
}
