package icc

import (
	"bytes"
	"encoding/binary"
	"runtime"
	"testing"

	"github.com/stretchr/testify/require"
)

// Run f, checking that it does not allocate memory based on sizes in its input
// rather than on the amount of data actually present
func require_small_allocations(t *testing.T, f func()) {
	t.Helper()
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	f()
	runtime.ReadMemStats(&after)
	require.Less(t, after.TotalAlloc-before.TotalAlloc, uint64(16*1024*1024))
}

func profile_with_tag_table(tag_count uint32, entries ...uint32) []byte {
	b := make([]byte, 132)
	b[8] = 4
	copy(b[12:], "mntr")
	copy(b[16:], "RGB ")
	copy(b[20:], "XYZ ")
	copy(b[36:], "acsp")
	binary.BigEndian.PutUint32(b[128:], tag_count)
	for _, e := range entries {
		b = binary.BigEndian.AppendUint32(b, e)
	}
	return b
}

func TestUntrustedTagTable(t *testing.T) {
	for name, data := range map[string][]byte{
		"huge tag count":      profile_with_tag_table(0xffffffff),
		"tag count overflow":  profile_with_tag_table(0x15555556),
		"huge tag size":       profile_with_tag_table(1, 1, 144, 0xffffff00),
		"huge tag offset":     profile_with_tag_table(1, 1, 0xffffff00, 8),
		"offset plus size":    profile_with_tag_table(1, 1, 0xffffffff, 0xffffffff),
		"offset inside table": profile_with_tag_table(2, 1, 4, 8, 2, 156, 64),
	} {
		t.Run(name, func(t *testing.T) {
			require_small_allocations(t, func() {
				_, err := NewProfileReader(bytes.NewReader(data)).ReadProfile()
				require.Error(t, err)
			})
		})
	}
}

func TestUntrustedCurve(t *testing.T) {
	for _, count := range []uint32{2, 0x7fffffff, 0xffffffff} {
		raw := make([]byte, 14)
		copy(raw, "curv")
		binary.BigEndian.PutUint32(raw[8:], count)
		require_small_allocations(t, func() {
			_, err := curveDecoder(raw)
			require.Error(t, err)
		})
	}
}

func TestUntrustedCLUT(t *testing.T) {
	for _, bytes_per_channel := range []int{0, 3, 255} {
		require_small_allocations(t, func() {
			_, _, err := decode_clut_table(nil, bytes_per_channel, 3, []int{255, 255, 255, 255}, ColorSpaceRGB)
			require.Error(t, err)
		})
	}
	// the number of values overflows 64 bits
	grid := make([]int, 64)
	for i := range grid {
		grid[i] = 255
	}
	_, _, err := decode_clut_table(make([]byte, 1024), 2, 3, grid, ColorSpaceRGB)
	require.Error(t, err)
}

func TestUntrustedMultiLocalizedText(t *testing.T) {
	const num_records, str_len = 4096, 64 * 1024
	strings_start := 16 + 12*num_records
	make_tag := func(offset func(int) int) []byte {
		raw := make([]byte, strings_start+str_len+2*num_records)
		copy(raw, "mluc")
		binary.BigEndian.PutUint32(raw[8:], num_records)
		binary.BigEndian.PutUint32(raw[12:], 12)
		for i := range num_records {
			r := raw[16+12*i:]
			copy(r, "enUS")
			binary.BigEndian.PutUint32(r[4:], str_len)
			binary.BigEndian.PutUint32(r[8:], uint32(offset(i)))
		}
		return raw
	}
	// many records sharing one string is fine and decodes it only once
	require_small_allocations(t, func() {
		ans, err := mlucDecoder(make_tag(func(int) int { return strings_start }))
		require.NoError(t, err)
		require.Len(t, ans.(*MultiLocalizedTag).Strings, num_records)
	})
	require_small_allocations(t, func() {
		_, err := mlucDecoder(make_tag(func(i int) int { return strings_start + 2*i }))
		require.Error(t, err)
	})
}

func TestPanicInLazyTagParsing(t *testing.T) {
	// an sf32 tag too short to hold its header used to panic
	_, err := parse_tag(DescSignature, []byte("sf32"), ColorSpaceRGB, ColorSpaceXYZ)
	require.Error(t, err)
}

func TestWrongMatrixColumnType(t *testing.T) {
	p := newProfile()
	for _, sig := range []Signature{RedMatrixColumnTagSignature, GreenMatrixColumnTagSignature, BlueMatrixColumnTagSignature} {
		p.TagTable.add(sig, 0, []byte("text\x00\x00\x00\x00hello"))
	}
	_, err := p.TagTable.load_rgb_matrix(true)
	require.ErrorContains(t, err, "XYZ type")
}
