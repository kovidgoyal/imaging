package imaging

import (
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/color"
	"io"
	"io/fs"
	"math"
	"os"
	"time"

	"github.com/kovidgoyal/imaging/nrgb"
	"github.com/kovidgoyal/imaging/prism/meta/jxlmeta"
	"github.com/kovidgoyal/jxl"
)

// The longest frame delay the encoder accepts, in seconds
const jxl_max_delay = 1 << 16

func (c *encodeConfig) jxl_options() jxl.EncodeOptions {
	// Zero means use the default for the encoder, so it has to be clamped
	return jxl.EncodeOptions{
		Quality: max(1, min(c.jxlQuality, 100)), Effort: max(1, min(c.jxlEffort, jxl.MaxEffort)), Lossless: c.jxlLossless,
	}
}

// The inverse of jxl_image(), the encoder has a fast path for *jxl.RGB
func to_jxl_image(img image.Image) image.Image {
	if r, ok := img.(*nrgb.Image); ok {
		return &jxl.RGB{Pix: r.Pix, Stride: r.Stride, Rect: r.Rect}
	}
	return img
}

func is_gray_type(img image.Image) bool {
	switch img.(type) {
	case *image.Gray, *image.Gray16:
		return true
	}
	return false
}

// Convert an image whose pixels are all gray, but that is not stored as gray,
// to one (opaque) or two (gray + alpha) channels, with packed rows.
func gray_pixels(img image.Image) (*jxl.Pixels, error) {
	b := img.Bounds()
	ans := &jxl.Pixels{Width: b.Dx(), Height: b.Dy(), Channels: 2, BitsPerSample: 16}
	if IsOpaque(img) {
		ans.Channels = 1
	}
	switch img.(type) {
	case *image.NRGBA, *image.RGBA, *image.Paletted, *image.YCbCr, *nrgb.Image:
		ans.BitsPerSample = 8
	}
	ans.Pix = make([]uint8, 0, ans.Width*ans.Height*ans.Channels*ans.BitsPerSample/8)
	add := func(v uint16) {
		if ans.BitsPerSample == 8 {
			ans.Pix = append(ans.Pix, uint8(v>>8))
		} else {
			ans.Pix = binary.BigEndian.AppendUint16(ans.Pix, v)
		}
	}
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			var c color.NRGBA64
			if n, ok := img.At(x, y).(color.NRGBA); ok {
				// converting via the color model premultiplies, losing precision
				c = color.NRGBA64{R: uint16(n.R) * 0x101, G: uint16(n.G) * 0x101, B: uint16(n.B) * 0x101, A: uint16(n.A) * 0x101}
			} else {
				c = color.NRGBA64Model.Convert(img.At(x, y)).(color.NRGBA64)
			}
			if c.A == 0 {
				c.R, c.G, c.B = 0, 0, 0
			}
			if c.R != c.G || c.R != c.B {
				return nil, errors.New("the image has a grayscale ICC profile but its pixels are not all gray")
			}
			add(c.R)
			if ans.Channels == 2 {
				add(c.A)
			}
		}
	}
	return ans, nil
}

// An opaque image from packed, single channel, pixels
func gray_image(p *jxl.Pixels) image.Image {
	r := image.Rect(0, 0, p.Width, p.Height)
	if p.BitsPerSample == 8 {
		return &image.Gray{Pix: p.Pix, Stride: p.Width, Rect: r}
	}
	return &image.Gray16{Pix: p.Pix, Stride: 2 * p.Width, Rect: r}
}

// Convert a gray image to RGB, so it can be used with an RGB ICC profile
func gray_to_rgb(img image.Image) image.Image {
	b := img.Bounds()
	switch img := img.(type) {
	case *image.Gray:
		ans := nrgb.NewNRGB(image.Rect(0, 0, b.Dx(), b.Dy()))
		for y := range b.Dy() {
			src, dest := img.Pix[y*img.Stride:], ans.Pix[y*ans.Stride:]
			for x := range b.Dx() {
				v := src[x]
				dest[3*x], dest[3*x+1], dest[3*x+2] = v, v, v
			}
		}
		return ans
	case *image.Gray16:
		ans := image.NewNRGBA64(image.Rect(0, 0, b.Dx(), b.Dy()))
		for y := range b.Dy() {
			src, dest := img.Pix[y*img.Stride:], ans.Pix[y*ans.Stride:]
			for x := range b.Dx() {
				hi, lo := src[2*x], src[2*x+1]
				copy(dest[8*x:8*x+8], []uint8{hi, lo, hi, lo, hi, lo, 0xff, 0xff})
			}
		}
		return ans
	}
	return img
}

// The data color space field from the header of an ICC profile
func icc_data_color_space(profile []byte) string {
	if len(profile) < 20 {
		return ""
	}
	return string(profile[16:20])
}

// Frames that can be displayed as is, one after the other, without any
// compositing. Does not modify self.
func (self *Image) composited_frames() []*Frame {
	bounds := self.Frames[0].Bounds()
	needs_compositing := false
	for _, f := range self.Frames {
		if f.Bounds() != bounds || (!f.Replace && !IsOpaque(f.Image)) {
			needs_compositing = true
			break
		}
	}
	if !needs_compositing {
		// Coalesce() converts to 8-bit NRGBA, so avoid it when possible
		return self.Frames
	}
	c := Image{Frames: make([]*Frame, len(self.Frames))}
	for i, f := range self.Frames {
		// Coalesce() replaces the images of frames rather than drawing on them
		nf := *f
		c.Frames[i] = &nf
	}
	c.Coalesce()
	return c.Frames
}

// JPEG XL shows every frame for at least one tick, so remove gapless frames,
// which are never seen. If no frame has a delay, all frames are kept.
func without_gapless_frames(frames []*Frame) (ans []*Frame) {
	for i, f := range frames {
		if f.Delay > 0 || i == len(frames)-1 {
			ans = append(ans, f)
		}
	}
	if len(ans) == 1 && ans[0].Delay <= 0 {
		return frames
	}
	return
}

// EncodeAsJXL encodes this image, including all its animation frames, as JPEG
// XL. The default image of an animation, if any, is not stored, as JPEG XL has
// no equivalent for it.
//
// If the image was opened with ColorSpace(NO_CHANGE_OF_COLORSPACE) the color
// space described by its Metadata is stored as well. An error is returned if
// that is not possible, in particular, when lossy encoding is used with an ICC
// profile that is not made up of only a matrix and curves. Set Metadata to nil
// if you convert such an image to sRGB yourself.
func (self *Image) EncodeAsJXL(w io.Writer, opts ...EncodeOption) error {
	if len(self.Frames) == 0 && self.DefaultImage == nil {
		return errors.New("cannot encode an image that has no frames")
	}
	cfg := defaultEncodeConfig
	for _, option := range opts {
		option(&cfg)
	}
	o := cfg.jxl_options()
	if self.has_original_colors {
		var err error
		if o.Color, o.ICCP, err = jxlmeta.EncodingColor(self.Metadata); err != nil {
			return err
		}
	}
	var frames []*Frame
	if len(self.Frames) < 2 {
		frames = []*Frame{{Image: self.DefaultImage}}
		if self.DefaultImage == nil {
			frames = self.Frames
		}
	} else {
		frames = without_gapless_frames(self.composited_frames())
	}
	// An ICC profile must be for the number of channels in the image
	needs_gray := icc_data_color_space(o.ICCP) == "GRAY"
	images := make([]image.Image, len(frames))
	all_gray := true
	for i, f := range frames {
		img := f.Image
		if needs_gray && !is_gray_type(img) {
			p, err := gray_pixels(img)
			if err != nil {
				return err
			}
			if p.Channels == 2 {
				if len(frames) > 1 {
					return errors.New("cannot encode an animation with transparency and a grayscale ICC profile as JPEG XL")
				}
				return jxl.EncodePixels(w, p, o)
			}
			img = gray_image(p)
		}
		all_gray = all_gray && is_gray_type(img)
		images[i] = to_jxl_image(img)
	}
	if all_gray && len(o.ICCP) > 0 && !needs_gray {
		// The encoder converts the other frames to match
		images[0] = gray_to_rgb(images[0])
	}
	if len(images) == 1 {
		return jxl.Encode(w, images[0], o)
	}
	a := jxl.JXL{Image: images, Delay: make([]float64, len(frames)), Loops: int(min(self.LoopCount, math.MaxInt32))}
	for i, f := range frames {
		a.Delay[i] = max(0, min(f.Delay, jxl_max_delay*time.Second)).Seconds()
	}
	return jxl.EncodeAll(w, &a, o)
}

// SaveAsJXL saves this image as JPEG XL, see EncodeAsJXL for details.
func (self *Image) SaveAsJXL(path string, mode fs.FileMode, opts ...EncodeOption) (err error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, mode)
	if err != nil {
		return fmt.Errorf("failed to create JPEG XL file: %w", err)
	}
	defer func() {
		if cerr := f.Close(); err == nil {
			err = cerr
		}
	}()
	return self.EncodeAsJXL(f, opts...)
}
