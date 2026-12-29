package tiffmeta

import (
	"bytes"
	"fmt"
	"image/color"
	"io"
	"strings"

	"github.com/kovidgoyal/imaging/exif"
	"github.com/kovidgoyal/imaging/prism/meta"
	"github.com/kovidgoyal/imaging/types"
	"golang.org/x/image/tiff"
)

var _ = fmt.Print

func BitsPerComponent(c color.Model) uint32 {
	switch c {
	case color.RGBAModel, color.NRGBAModel, color.YCbCrModel, color.CMYKModel:
		return 8
	case color.GrayModel:
		return 8
	case color.Gray16Model:
		return 16
	case color.AlphaModel:
		return 8
	case color.Alpha16Model:
		return 16
	default:
		// This handles paletted images and other custom color models.
		// For a palette, each color in the palette has its own depth.
		// We can check the bit depth by converting a color from the model to RGBA.
		// The `Convert` method is part of the color.Model interface.
		// A fully opaque red color is used for this check.
		r, g, b, a := c.Convert(color.RGBA{R: 255, A: 255}).RGBA()

		// The values returned by RGBA() are 16-bit alpha-premultiplied values (0-65535).
		// If the highest value is <= 255, it's an 8-bit model.
		if r|g|b|a <= 0xff {
			return 8
		} else {
			return 16
		}
	}
}

func ExtractMetadata(r io.Reader) (md *meta.Data, err error) {
	// The data is read twice, so record what is consumed the first time, as r
	// need not be seekable
	consumed := &bytes.Buffer{}
	c, err := tiff.DecodeConfig(io.TeeReader(r, consumed))
	if err != nil {
		if strings.Contains(err.Error(), "malformed header") {
			err = nil
		}
		return nil, err
	}
	md = &meta.Data{
		Format: types.TIFF, PixelWidth: uint32(c.Width), PixelHeight: uint32(c.Height),
		BitsPerComponent: BitsPerComponent(c.ColorModel),
	}
	data, err := io.ReadAll(io.MultiReader(consumed, r))
	if err != nil {
		return nil, err
	}
	if e, err := exif.Decode(data); err == nil {
		md.SetExif(e)
	} else {
		md.SetExifError(err)
	}
	return md, nil
}
