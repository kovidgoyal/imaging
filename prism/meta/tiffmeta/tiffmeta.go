package tiffmeta

import (
	"bytes"
	"encoding/binary"
	"errors"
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

// read_first_directory returns the size and bit depth of the first image in a
// TIFF file
func read_first_directory(data []byte) (width, height, bits uint32, ok bool) {
	if len(data) < 8 {
		return
	}
	var order binary.ByteOrder = binary.LittleEndian
	if data[0] == 'M' {
		order = binary.BigEndian
	}
	size := uint64(len(data))
	offset := uint64(order.Uint32(data[4:]))
	if offset+2 > size {
		return
	}
	num_entries := uint64(order.Uint16(data[offset:]))
	offset += 2
	const entry_size, type_short, type_long = 12, 3, 4
	bits = 1 // the default for BitsPerSample
	for ; num_entries > 0 && offset+entry_size <= size; num_entries, offset = num_entries-1, offset+entry_size {
		entry := data[offset : offset+entry_size]
		tag, datatype, count := order.Uint16(entry), order.Uint16(entry[2:]), uint64(order.Uint32(entry[4:]))
		value := entry[8:]
		var v uint32
		switch datatype {
		case type_short:
			// values that dont fit in the entry are stored elsewhere
			if count > 2 {
				start := uint64(order.Uint32(value))
				if start+2 > size {
					continue
				}
				value = data[start:]
			}
			v = uint32(order.Uint16(value))
		case type_long:
			if count != 1 {
				continue
			}
			v = order.Uint32(value)
		default:
			continue
		}
		switch tag {
		case 256:
			width = v
		case 257:
			height = v
		case 258:
			bits = v
		}
	}
	return width, height, bits, width > 0 && height > 0
}

func ExtractMetadata(r io.Reader) (md *meta.Data, err error) {
	// The data is read twice, so record what is consumed the first time, as r
	// need not be seekable
	consumed := &bytes.Buffer{}
	c, config_err := tiff.DecodeConfig(io.TeeReader(r, consumed))
	if config_err != nil {
		// Go cannot decode all kinds of TIFF, for example CMYK, but other
		// backends can, so that is not an error here
		var unsupported tiff.UnsupportedError
		if !errors.As(config_err, &unsupported) {
			if strings.Contains(config_err.Error(), "malformed header") {
				config_err = nil
			}
			return nil, config_err
		}
	}
	data, err := io.ReadAll(io.MultiReader(consumed, r))
	if err != nil {
		return nil, err
	}
	md = &meta.Data{Format: types.TIFF}
	if config_err == nil {
		md.PixelWidth, md.PixelHeight = uint32(c.Width), uint32(c.Height)
		md.BitsPerComponent = BitsPerComponent(c.ColorModel)
	} else {
		var ok bool
		if md.PixelWidth, md.PixelHeight, md.BitsPerComponent, ok = read_first_directory(data); !ok {
			return nil, config_err
		}
	}
	if e, err := exif.Decode(data); err == nil {
		md.SetExif(e)
	} else {
		md.SetExifError(err)
	}
	return md, nil
}
