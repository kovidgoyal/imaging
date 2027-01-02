package jxlmeta

import (
	"fmt"

	"github.com/kovidgoyal/imaging/prism/meta"
	"github.com/kovidgoyal/jxl"
)

// EncodingColor returns the color space described by md in the form needed to
// encode samples that are in it: either a color encoding, or if that is nil,
// an ICC profile. Both are nil for sRGB. An error is returned if JPEG XL
// cannot represent the color space.
func EncodingColor(md *meta.Data) (*jxl.ColorEncoding, []byte, error) {
	if md == nil {
		return nil, nil, nil
	}
	// As when converting colors, CICP takes precedence over ICC profiles,
	// unless its values are unsupported.
	if md.CICP.IsSRGB() {
		return nil, nil, nil
	}
	if md.CICP.IsSet && md.CICP.PipelineToSRGB() != nil {
		c, err := encodingFromCICP(md.CICP)
		return c, nil, err
	}
	data, err := md.ICCProfileData()
	if len(data) == 0 {
		if err != nil {
			err = fmt.Errorf("the color space of the image is unknown: %w", err)
		}
		return nil, nil, err
	}
	if p, err := md.ICCProfile(); err == nil && p.IsSRGB() {
		return nil, nil, nil
	}
	return nil, data, nil
}

// The inverse of cicpPrimaries() and cicpTransfer(), additionally supporting
// code points that can be represented as custom values.
func encodingFromCICP(cicp meta.CodingIndependentCodePoints) (*jxl.ColorEncoding, error) {
	c := jxl.SRGB()
	unsupported := func() (*jxl.ColorEncoding, error) {
		return nil, fmt.Errorf("JPEG XL cannot represent the color space: %s", cicp)
	}
	switch cicp.ColorPrimaries {
	case 1:
	case 9:
		c.Primaries = jxl.PrimariesBT2100
	case 11:
		c.Primaries, c.WhitePoint = jxl.PrimariesP3, jxl.WhiteDCI
	case 12:
		c.Primaries = jxl.PrimariesP3
	default:
		p, ok := cicp.Primaries()
		if !ok || p.Red.Y <= 0 || p.Green.Y <= 0 || p.Blue.Y <= 0 || p.White.Y <= 0 {
			return unsupported()
		}
		c.Primaries, c.WhitePoint = jxl.PrimariesCustom, jxl.WhiteCustom
		c.PrimariesXY = [3][2]float64{{p.Red.X, p.Red.Y}, {p.Green.X, p.Green.Y}, {p.Blue.X, p.Blue.Y}}
		c.WhiteXY = [2]float64{p.White.X, p.White.Y}
	}
	switch cicp.TransferCharacteristics {
	case 1, 6, 14, 15: // these all have the same curve
		c.Transfer = jxl.TransferBT709
	case 4:
		c.Transfer, c.HaveGamma, c.Gamma = 0, true, 1/2.2
	case 5:
		c.Transfer, c.HaveGamma, c.Gamma = 0, true, 1/2.8
	case 8:
		c.Transfer = jxl.TransferLinear
	case 13:
		c.Transfer = jxl.TransferSRGB
	case 16:
		c.Transfer = jxl.TransferPQ
	case 18:
		c.Transfer = jxl.TransferHLG
	default:
		// This includes 17, as jxl.TransferDCI is not scaled, unlike it
		return unsupported()
	}
	return &c, nil
}
