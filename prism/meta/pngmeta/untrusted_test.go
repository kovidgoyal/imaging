package pngmeta

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"runtime"
	"testing"

	"github.com/stretchr/testify/require"
)

func png_with_chunk(name string, length uint32, data []byte) []byte {
	b := append([]byte{}, pngSignature[:]...)
	b = binary.BigEndian.AppendUint32(b, 13)
	b = append(b, "IHDR\x00\x00\x00\x01\x00\x00\x00\x01\x08\x02\x00\x00\x00\x00\x00\x00\x00"...)
	b = binary.BigEndian.AppendUint32(b, length)
	b = append(b, name...)
	return append(b, data...)
}

func TestHugeChunkLength(t *testing.T) {
	for _, name := range []string{"eXIf", "iCCP", "acTL", "IHDR"} {
		for _, length := range []uint32{0xfffffff0, 0xffffffff} {
			var before, after runtime.MemStats
			runtime.ReadMemStats(&before)
			_, err := ExtractMetadata(bytes.NewReader(png_with_chunk(name, length, nil)))
			runtime.ReadMemStats(&after)
			require.Error(t, err, "%s %d", name, length)
			require.Less(t, after.TotalAlloc-before.TotalAlloc, uint64(16*1024*1024))
		}
	}
}

func TestICCProfileZipBomb(t *testing.T) {
	compressed := bytes.NewBufferString("name\x00\x00")
	w := zlib.NewWriter(compressed)
	block := make([]byte, 1024*1024)
	for range maxICCProfileSize/len(block) + 1 {
		_, err := w.Write(block)
		require.NoError(t, err)
	}
	require.NoError(t, w.Close())
	data := png_with_chunk("iCCP", uint32(compressed.Len()), append(compressed.Bytes(), 0, 0, 0, 0))
	md, err := ExtractMetadata(bytes.NewReader(data))
	require.NoError(t, err)
	profile, err := md.ICCProfileData()
	require.ErrorContains(t, err, "larger than")
	require.Empty(t, profile)
}
