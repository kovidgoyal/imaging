package exif

import (
	"encoding/binary"
	"testing"

	"github.com/stretchr/testify/require"
)

type entry struct {
	id, typ      uint16
	count, value uint32
}

func build(order binary.AppendByteOrder, next uint32, entries ...entry) []byte {
	ans := []byte("II")
	if order == binary.BigEndian {
		ans = []byte("MM")
	}
	ans = order.AppendUint16(ans, 42)
	ans = order.AppendUint32(ans, 8)
	ans = order.AppendUint16(ans, uint16(len(entries)))
	for _, e := range entries {
		ans = order.AppendUint16(ans, e.id)
		ans = order.AppendUint16(ans, e.typ)
		ans = order.AppendUint32(ans, e.count)
		if e.typ == 3 && e.count == 1 {
			ans = order.AppendUint16(order.AppendUint16(ans, uint16(e.value)), 0)
		} else {
			ans = order.AppendUint32(ans, e.value)
		}
	}
	return order.AppendUint32(ans, next)
}

func orientation(t *testing.T, data []byte) int {
	x, err := Decode(data)
	require.NoError(t, err)
	tag, err := x.Get(Orientation)
	require.NoError(t, err)
	ans, err := tag.Int(0)
	require.NoError(t, err)
	return ans
}

func TestDecode(t *testing.T) {
	for _, order := range []binary.AppendByteOrder{binary.LittleEndian, binary.BigEndian} {
		data := build(order, 0, entry{0x0112, 3, 1, 6})
		require.Equal(t, 6, orientation(t, data))
		require.Equal(t, 6, orientation(t, append([]byte("Exif\x00\x00"), data...)))
		require.Equal(t, 8, orientation(t, build(order, 0, entry{0x0112, 4, 1, 8})))
		// the next directory is not read
		require.Equal(t, 3, orientation(t, build(order, 8, entry{0x0112, 3, 1, 3})))
		require.Equal(t, 3, orientation(t, build(order, 0xffffffff, entry{0x0112, 3, 1, 3})))
	}
}

func TestDecodeBadData(t *testing.T) {
	le := binary.LittleEndian
	good := build(le, 0, entry{0x0112, 3, 1, 6})
	for _, data := range [][]byte{
		nil, []byte("Exif\x00\x00"), []byte("not exif data"), good[:9], good[:20],
		le.AppendUint32([]byte("II*\x00"), 0),
		le.AppendUint32([]byte("II*\x00"), 0xffffffff),
	} {
		_, err := Decode(data)
		require.Error(t, err, "%q", data)
	}
	// unusable tags are ignored
	for _, e := range []entry{
		{0x0112, 3, 0, 6},          // no values
		{0x0112, 2, 1, 6},          // not an integer
		{0x0112, 99, 1, 6},         // unknown type
		{0x0112, 4, 0xffffffff, 8}, // value larger than the data
		{0x0112, 3, 3, 0xffffffff}, // value outside the data
		{0x0100, 3, 1, 6},          // not a known field
	} {
		x, err := Decode(build(le, 0, e))
		require.NoError(t, err)
		_, err = x.Get(Orientation)
		require.ErrorIs(t, err, TagNotPresentError(Orientation), "%+v", e)
	}
	x, err := Decode(good)
	require.NoError(t, err)
	tag, err := x.Get(Orientation)
	require.NoError(t, err)
	for _, i := range []int{-1, 1} {
		_, err = tag.Int(i)
		require.Error(t, err)
	}
}

func FuzzDecode(f *testing.F) {
	f.Add(build(binary.LittleEndian, 8, entry{0x0112, 3, 1, 6}))
	f.Add(build(binary.BigEndian, 0, entry{0x0112, 4, 2, 8}))
	f.Fuzz(func(t *testing.T, data []byte) {
		x, err := Decode(data)
		if err != nil {
			return
		}
		if tag, err := x.Get(Orientation); err == nil {
			_, err = tag.Int(0)
			require.NoError(t, err)
		}
	})
}
