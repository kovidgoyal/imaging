package imaging

import (
	"errors"
	"fmt"
	"image"
	"io"
	"time"

	"github.com/gen2brain/jxl"
	"github.com/kovidgoyal/imaging/nrgb"
	"github.com/kovidgoyal/imaging/prism/meta"
	"github.com/kovidgoyal/imaging/prism/meta/jxlmeta"
)

var _ = fmt.Print

// Level 5 (the decoder default) is meant for web delivery and rejects things
// like level 10 high bit depth files written by cjxl. Accept the full spec,
// allocations are still bounded by FrameSizeLimit.
var jxl_options = jxl.Options{Level: 10}

// The jxl decoder always outputs NRGBA for 8-bit color images, convert
// opaque ones to the more compact NRGB in place.
func jxl_compact(img image.Image) image.Image {
	if n, ok := img.(*image.NRGBA); ok && IsOpaque(n) {
		return nrgb.NewNRGBFromOpaqueNRGBA(n)
	}
	return img
}

// When the color space of a JPEG XL image is an ICC profile embedded in the
// codestream, it is only available after decoding.
func jxl_set_icc(md *meta.Data, ci jxl.ColorInfo) {
	if _, err := md.ICCProfileData(); errors.Is(err, jxlmeta.ErrICCNotExtracted) {
		if len(ci.ICCP) > 0 {
			md.SetICCProfileData(ci.ICCP)
		} else {
			md.SetICCProfileError(fmt.Errorf("JPEG XL decoder did not return the ICC profile embedded in the image"))
		}
	}
}

// Note that the JPEG XL decoder always applies the orientation from the
// codestream header, as required by the spec, regardless of the
// AutoOrientation setting.
func decode_jxl(r io.Reader, md *meta.Data) (image.Image, error) {
	img, ci, err := jxl.DecodeColor(r, jxl_options)
	if err != nil {
		return nil, err
	}
	jxl_set_icc(md, ci)
	return jxl_compact(img), nil
}

func (self *Image) populate_from_jxl(r io.Reader) error {
	a, err := jxl.DecodeAll(r, jxl_options)
	if err != nil {
		return err
	}
	jxl_set_icc(self.Metadata, a.Color)
	self.LoopCount = uint(max(0, a.Loops))
	for i, img := range a.Image {
		// The decoder returns fully composited frames
		self.Frames = append(self.Frames, &Frame{
			Number: uint(i + 1), Image: jxl_compact(img), Replace: true,
			Delay: time.Duration(a.Delay[i] * float64(time.Second)),
		})
	}
	return nil
}
