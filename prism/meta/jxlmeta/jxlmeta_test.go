package jxlmeta

import (
	"bytes"
	"encoding/binary"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/kovidgoyal/imaging/prism/meta"
	"github.com/kovidgoyal/imaging/types"
	"github.com/rwcarlsen/goexif/exif"
	"github.com/stretchr/testify/require"
)

func load(t *testing.T, name string) (*Header, *meta.Data) {
	data, err := os.ReadFile(filepath.Join("..", "..", "..", "testdata", "jxl", name))
	require.NoError(t, err)
	h, md, err := ExtractHeaderAndMetadata(bytes.NewReader(data))
	require.NoError(t, err)
	require.NotNil(t, md)
	require.Equal(t, types.JXL, md.Format)
	return h, md
}

func TestJXLHeaders(t *testing.T) {
	h, md := load(t, "srgb-lossy.jxl")
	require.Equal(t, uint32(240), md.PixelWidth)
	require.Equal(t, uint32(160), md.PixelHeight)
	require.Equal(t, uint32(8), md.BitsPerComponent)
	require.True(t, h.XYBEncoded)
	require.False(t, h.HasAlpha())
	require.False(t, md.HasFrames)
	require.Equal(t, meta.SRGB, md.CICP)
	require.True(t, md.IsSRGB())

	h, md = load(t, "srgb-lossless.jxl")
	require.False(t, h.XYBEncoded)
	require.Equal(t, uint32(120), md.PixelWidth)
	require.True(t, md.IsSRGB())

	_, md = load(t, "16bit-lossless.jxl")
	require.Equal(t, uint32(16), md.BitsPerComponent)

	h, _ = load(t, "alpha-lossless.jxl")
	require.True(t, h.HasAlpha())
	require.False(t, h.AlphaChannel().AlphaAssociated)
	h, _ = load(t, "alpha-lossy.jxl")
	require.True(t, h.HasAlpha())

	h, md = load(t, "p3-lossy.jxl")
	require.Equal(t, meta.DISPLAY_P3, md.CICP)
	require.Equal(t, IntentPerceptual, h.Color.RenderingIntent)

	h, md = load(t, "prophoto-lossy.jxl")
	require.False(t, md.CICP.IsSet)
	require.True(t, h.Color.HaveGamma)
	require.InDelta(t, 0.555315, h.Color.Gamma, 1e-6)
	require.Equal(t, PrimariesCustom, h.Color.Primaries)
	require.Equal(t, WhitePointCustom, h.Color.WhitePoint)
	require.InDelta(t, 0.345705, h.Color.WhiteXY.X, 1e-6)
	require.InDelta(t, 0.000106, h.Color.PrimariesXY[2].Y, 1e-6)
	p, err := md.ICCProfile()
	require.NoError(t, err)
	require.NotNil(t, p)
	require.False(t, p.IsSRGB())

	h, md = load(t, "adobergb-lossless-icc.jxl")
	require.True(t, h.Color.WantICC)
	_, err = md.ICCProfile()
	require.ErrorIs(t, err, ErrICCNotExtracted)

	h, md = load(t, "gray-lossless.jxl")
	require.True(t, h.IsGray())
	require.True(t, md.IsSRGB())
	h, md = load(t, "gray-gamma18-lossy.jxl")
	require.True(t, h.IsGray())
	p, err = md.ICCProfile()
	require.NoError(t, err)
	require.NotNil(t, p)

	h, md = load(t, "animated.jxl")
	require.True(t, md.HasFrames)
	require.Equal(t, uint32(0), h.Animation.NumLoops)

	h, md = load(t, "orientation6-exif.jxl")
	require.Equal(t, Orientation(6), h.Orientation)
	require.Equal(t, uint32(70), h.CodedWidth)
	require.Equal(t, uint32(50), md.PixelWidth)
	require.Equal(t, uint32(70), md.PixelHeight)
	e, err := md.Exif()
	require.NoError(t, err)
	require.NotNil(t, e)

	// Brotli compressed Exif box
	_, md2 := load(t, "orientation6-brob-exif.jxl")
	e2, err := md2.Exif()
	require.NoError(t, err)
	require.NotNil(t, e2)
	o, err := e2.Get(exif.Orientation)
	require.NoError(t, err)
	ov, err := o.Int(0)
	require.NoError(t, err)
	require.Equal(t, 6, ov)

	// Corrupt brotli data is ignored
	data, err := os.ReadFile(filepath.Join("..", "..", "..", "testdata", "jxl", "orientation6-brob-exif.jxl"))
	require.NoError(t, err)
	idx := bytes.Index(data, []byte("brobExif")) + 8
	for i := idx; i < idx+16; i++ {
		data[i] = 0xff
	}
	md, err = ExtractMetadata(bytes.NewReader(data))
	require.NoError(t, err)
	require.Equal(t, uint32(50), md.PixelWidth)
	e, err = md.Exif()
	require.NoError(t, err)
	require.Nil(t, e)

	// not JXL
	md, err = ExtractMetadata(bytes.NewReader([]byte("\x89PNG\r\n\x1a\nxxxxxxxxxxxxxxx")))
	require.NoError(t, err)
	require.Nil(t, md)
	md, err = ExtractMetadata(bytes.NewReader([]byte{0xff}))
	require.NoError(t, err)
	require.Nil(t, md)
	// truncated
	_, err = ExtractMetadata(bytes.NewReader([]byte{0xff, 0x0a, 0xfa}))
	require.Error(t, err)
}

func TestJXLBitReader(t *testing.T) {
	r := bitReader{data: []byte{0b10110100, 0xff}}
	require.Equal(t, uint64(0), r.bits(2))
	require.Equal(t, uint64(0b1101), r.bits(4))
	require.Equal(t, uint64(0b1110), r.bits(4))
	require.NoError(t, r.err)
	r.bits(7)
	require.Error(t, r.err)
	for u, s := range map[uint32]int32{0: 0, 1: -1, 2: 1, 3: -2, 4: 2} {
		require.Equal(t, s, unpackSigned(u))
	}
}

func box(typ string, body []byte) []byte {
	ans := binary.BigEndian.AppendUint32(nil, uint32(8+len(body)))
	ans = append(ans, typ...)
	return append(ans, body...)
}

type nonSeekable struct{ io.Reader }

func TestJXLContainerChunks(t *testing.T) {
	cs, err := os.ReadFile(filepath.Join("..", "..", "..", "testdata", "jxl", "srgb-lossless.jxl"))
	require.NoError(t, err)
	require.Equal(t, codestreamSignature, cs[:2])
	exif_src, err := os.ReadFile(filepath.Join("..", "..", "..", "testdata", "jxl", "orientation6-exif.jxl"))
	require.NoError(t, err)
	exif_box := exif_src[bytes.Index(exif_src, []byte("Exif"))-4:]
	exif_box = exif_box[:binary.BigEndian.Uint32(exif_box)]

	data := append([]byte{}, containerSignature...)
	data = append(data, box("ftyp", []byte("jxl \x00\x00\x00\x00jxl "))...)
	// split the codestream into tiny chunks so the header spans many boxes
	const chunk = 3
	for i := 0; i*chunk < len(cs); i++ {
		end := min((i+1)*chunk, len(cs))
		idx := uint32(i)
		if end == len(cs) {
			idx |= 0x80000000
		}
		data = append(data, box("jxlp", append(binary.BigEndian.AppendUint32(nil, idx), cs[i*chunk:end]...))...)
	}
	data = append(data, exif_box...)

	h, md, err := ExtractHeaderAndMetadata(bytes.NewReader(data))
	require.NoError(t, err)
	require.Equal(t, uint32(120), h.CodedWidth)
	require.NotNil(t, md.ExifData(), "trailing Exif box should be found in seekable streams")

	h, md, err = ExtractHeaderAndMetadata(nonSeekable{bytes.NewReader(data)})
	require.NoError(t, err)
	require.Equal(t, uint32(120), h.CodedWidth)
	require.Nil(t, md.ExifData(), "non-seekable streams should stop reading after the codestream")
}
