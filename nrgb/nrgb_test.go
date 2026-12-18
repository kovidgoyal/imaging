package nrgb

import (
	"fmt"
	"image"
	"testing"

	"github.com/stretchr/testify/require"
)

var _ = fmt.Print

func TestNRGB(t *testing.T) {
	testCases := []struct {
		pix  []uint8
		want []uint8
	}{
		{
			pix:  []uint8{},
			want: []uint8{},
		},
		{
			pix:  []uint8{1, 2, 3},
			want: []uint8{1, 2, 3},
		},
		{
			pix:  []uint8{1, 2, 3, 5, 6, 7},
			want: []uint8{5, 6, 7, 1, 2, 3},
		},
		{
			pix:  []uint8{1, 2, 3, 5, 6, 7, 9, 10, 11},
			want: []uint8{9, 10, 11, 5, 6, 7, 1, 2, 3},
		},
	}
	for _, tc := range testCases {
		t.Run("", func(t *testing.T) {
			reverse3(tc.pix)
			require.Equal(t, tc.want, tc.pix)
		})
	}
}

func TestNewNRGBFromOpaqueNRGBA(t *testing.T) {
	for _, sz := range [][2]int{{1, 1}, {2, 1}, {3, 3}, {7, 5}, {16, 9}} {
		for _, extra_stride := range []int{0, 4, 12} {
			w, h := sz[0], sz[1]
			src := image.NewNRGBA(image.Rect(0, 0, w, h))
			src.Stride += extra_stride
			src.Pix = make([]uint8, src.Stride*h)
			for i := range src.Pix {
				src.Pix[i] = uint8(i*7 + 1)
			}
			src.Rect = image.Rect(3, 4, 3+w, 4+h)
			expected := NewNRGB(src.Rect)
			for y := range h {
				for x := range w {
					c := src.NRGBAAt(src.Rect.Min.X+x, src.Rect.Min.Y+y)
					expected.Pix[y*expected.Stride+3*x] = c.R
					expected.Pix[y*expected.Stride+3*x+1] = c.G
					expected.Pix[y*expected.Stride+3*x+2] = c.B
				}
			}
			actual := NewNRGBFromOpaqueNRGBA(src)
			require.Equal(t, expected.Rect, actual.Rect, "size: %v extra_stride: %d", sz, extra_stride)
			require.Equal(t, expected.Stride, actual.Stride)
			require.Equal(t, expected.Pix, actual.Pix, "size: %v extra_stride: %d", sz, extra_stride)
		}
	}
}

func BenchmarkNewNRGBFromOpaqueNRGBA(b *testing.B) {
	src := image.NewNRGBA(image.Rect(0, 0, 4000, 3000))
	buf := make([]uint8, len(src.Pix))
	b.SetBytes(int64(len(buf)))
	for b.Loop() {
		copy(buf, src.Pix)
		NewNRGBFromOpaqueNRGBA(&image.NRGBA{Pix: buf, Stride: src.Stride, Rect: src.Rect})
	}
}

func BenchmarkCopyBaseline(b *testing.B) {
	src := image.NewNRGBA(image.Rect(0, 0, 4000, 3000))
	buf := make([]uint8, len(src.Pix))
	b.SetBytes(int64(len(buf)))
	for b.Loop() {
		copy(buf, src.Pix)
	}
}
