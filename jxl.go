package imaging

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"io"
	"math"
	"time"

	"github.com/kovidgoyal/imaging/nrgb"
	"github.com/kovidgoyal/imaging/prism/meta/jxlmeta"
	"github.com/kovidgoyal/jxl"
)

var _ = fmt.Print

func jxl_options(h *jxl.Header, cfg *decodeConfig) jxl.Options {
	// Level 5 (the decoder default) is meant for web delivery and rejects
	// things like level 10 high bit depth files written by cjxl. Accept the
	// full spec, allocations are still bounded by FrameSizeLimit. There is no
	// limit on the number of frames, the same as for other animated formats.
	ans := jxl.Options{Level: 10, MaxFrames: -1, PackedRGB: true, KeepOrientation: !cfg.autoOrientation}
	if !h.XYBEncoded {
		return ans
	}
	// XYB encoded images can be rendered in any color space. Render them
	// directly in sRGB when that is the desired output, which avoids
	// converting quantized samples afterwards. Also do so when the decoder
	// would otherwise render in linear sRGB, which is the case when the
	// color space is an ICC profile, as quantizing linear light to 8 bits
	// causes severe banding. HDR images are rendered in their own color space
	// so that they are tone mapped when converting to sRGB.
	c := &h.Color
	hdr := !c.WantICC && !c.HaveGamma && (c.Transfer == jxl.TransferPQ || c.Transfer == jxl.TransferHLG)
	renders_linear := c.WantICC || (c.Space == jxl.ColorSpaceGray && c.WhitePoint != jxl.WhiteD65)
	if !hdr && (cfg.outputColorspace == SRGB_COLORSPACE || renders_linear) {
		srgb := jxl.SRGB()
		ans.PreferredColor = &srgb
	}
	return ans
}

// With PackedRGB the decoder outputs *jxl.RGB for opaque 8-bit color
// images, which has the same layout as nrgb.Image.
func jxl_image(img image.Image) image.Image {
	if r, ok := img.(*jxl.RGB); ok {
		return &nrgb.Image{Pix: r.Pix, Stride: r.Stride, Rect: r.Rect}
	}
	return img
}

// populate_from_jxl decodes still and animated JPEG XL images. Note that the
// JPEG XL spec mandates that EXIF orientation be ignored in favor of the
// orientation in the codestream.
func (self *Image) populate_from_jxl(r io.Reader, cfg *decodeConfig) error {
	// The decoder buffers the entire file for the container format anyway
	data, err := io.ReadAll(r)
	if err != nil {
		return err
	}
	h, err := jxl.DecodeHeader(bytes.NewReader(data))
	if err != nil {
		return err
	}
	opts := jxl_options(&h, cfg)
	if cfg.max_pixels > 0 {
		// check_size() has already checked the size of the image itself, but
		// frames can be larger than it
		opts.FrameSizeLimit = int(min(cfg.max_pixels, int64(jxl.DefaultFrameSizeLimit)))
		opts.MaxFrames = int(max(1, min(cfg.max_pixels/max(1, int64(h.Width)*int64(h.Height)), math.MaxInt32)))
	}
	// the decoder reports too many frames as an unsupported feature
	limit_error := func(err error) error {
		if cfg.max_pixels > 0 && (errors.Is(err, jxl.ErrFrameTooLarge) || errors.Is(err, jxl.ErrUnsupported)) {
			return fmt.Errorf("%w, or the file is unsupported: %w", ErrTooManyPixels, err)
		}
		return err
	}
	var ci jxl.ColorInfo
	if !h.Animated {
		var img image.Image
		if img, ci, err = jxl.DecodeColor(bytes.NewReader(data), opts); err != nil {
			return limit_error(err)
		}
		self.Frames = append(self.Frames, &Frame{Number: 1, Image: jxl_image(img)})
	} else {
		a, err := jxl.DecodeAll(bytes.NewReader(data), opts)
		if err != nil {
			return limit_error(err)
		}
		ci = a.Color
		self.LoopCount = uint(max(0, a.Loops))
		for i, img := range a.Image {
			// The decoder returns fully composited frames
			self.Frames = append(self.Frames, &Frame{
				Number: uint(i + 1), Image: jxl_image(img), Replace: true,
				Delay: time.Duration(a.Delay[i] * float64(time.Second)),
			})
		}
	}
	// The color space of the decoded samples, which for XYB encoded images
	// can differ from that of the original image
	jxlmeta.SetColorMetadata(ci.Encoding, ci.ICCP, self.Metadata)
	return nil
}
