package webp

import (
	"bytes"
	"encoding/binary"
	"runtime"
	"testing"

	"github.com/kovidgoyal/imaging/prism/meta/webpmeta"
	"github.com/stretchr/testify/require"
)

func test_chunk(id string, length uint32, data ...byte) []byte {
	b := binary.LittleEndian.AppendUint32([]byte(id), length)
	return append(b, data...)
}

func test_webp(flags byte, chunks ...[]byte) []byte {
	// a canvas of 2^24 x 2^24
	vp8x := test_chunk("VP8X", 10, flags, 0, 0, 0, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff)
	body := append([]byte("WEBP"), vp8x...)
	for _, c := range chunks {
		body = append(body, c...)
	}
	return append(binary.LittleEndian.AppendUint32([]byte("RIFF"), 0xfffffff0), body...)
}

func TestHugeLengths(t *testing.T) {
	const huge = 0xffffff00
	const animated, exif, alpha, icc = 1 << 1, 1 << 3, 1 << 4, 1 << 5
	anim := test_chunk("ANIM", 6, 0, 0, 0, 0, 0, 0)
	anmf := func(length uint32, data ...byte) []byte {
		return test_webp(animated, anim, test_chunk("ANMF", length, data...))
	}
	sub := func(c []byte) []byte { return anmf(uint32(16+len(c)), append(make([]byte, 16), c...)...) }
	decode := func(data []byte) error { _, err := Decode(bytes.NewReader(data)); return err }
	decode_animated := func(data []byte) error { _, err := DecodeAnimated(bytes.NewReader(data)); return err }
	metadata := func(data []byte) error {
		md, err := webpmeta.ExtractMetadata(bytes.NewReader(data))
		if err == nil {
			_, err = md.ICCProfileData()
		}
		return err
	}
	for name, c := range map[string]struct {
		decode func([]byte) error
		data   []byte
	}{
		"uncompressed alpha": {decode, test_webp(alpha, test_chunk("ALPH", 2, 0, 0))},
		"ICC metadata":       {metadata, test_webp(icc, test_chunk("ICCP", huge))},
		"EXIF metadata":      {metadata, test_webp(exif, test_chunk("EXIF", huge))},
		"frame":              {decode_animated, anmf(huge, make([]byte, 17)...)},
		"short frame":        {decode_animated, anmf(2, 0, 0)},
		"sub-chunk":          {decode_animated, sub(test_chunk("VP8 ", huge))},
		"empty alpha":        {decode_animated, sub(test_chunk("ALPH", 0))},
	} {
		t.Run(name, func(t *testing.T) {
			var before, after runtime.MemStats
			runtime.ReadMemStats(&before)
			err := c.decode(c.data)
			runtime.ReadMemStats(&after)
			require.Error(t, err)
			require.Less(t, after.TotalAlloc-before.TotalAlloc, uint64(16*1024*1024))
		})
	}
}
