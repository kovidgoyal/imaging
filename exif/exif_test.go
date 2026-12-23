package exif

import (
	"encoding/binary"
	"testing"
	"time"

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
		{0x0112, 11, 1, 6},         // unsupported type
		{0x0112, 99, 1, 6},         // unknown type
		{0x0112, 4, 0xffffffff, 8}, // value larger than the data
		{0x0112, 3, 3, 0xffffffff}, // value outside the data
		{0x0100, 3, 1, 6},          // not a known field
		{0x0112, 1, 4097, 8},       // value too large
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
	f.Add(photo(binary.LittleEndian, "+05:30"))
	f.Add(located(binary.BigEndian, "S", "W", [3]uint32{12, 30, 36}, 1))
	f.Fuzz(func(t *testing.T, data []byte) {
		x, err := Decode(data)
		if err != nil {
			return
		}
		_, _ = x.DateTime()
		_, _, _ = x.LatLong()
		_, _ = x.Altitude()
		for _, name := range all_fields {
			if tag, err := x.Get(name); err == nil {
				_, _ = tag.Int(0)
				_, _, _ = tag.Rat2(0)
				_, _ = tag.StringVal()
			}
		}
	})
}

var all_fields = []FieldName{
	Orientation, Make, Model, DateTime, DateTimeOriginal, OffsetTime, OffsetTimeOriginal,
	LensModel, ExposureTime, FNumber, ISOSpeedRatings, FocalLength,
	GPSLatitudeRef, GPSLatitude, GPSLongitudeRef, GPSLongitude, GPSAltitudeRef,
	GPSAltitude, GPSTimeStamp, GPSDateStamp,
}

// A photo with an Exif sub-directory, the offset to it is at the end
func photo(order binary.AppendByteOrder, offset_time string) []byte {
	// IFD0: header (8) + count (2) + 3 entries (36) + next (4) = 50
	const make_at, sub_at = 50, 56
	// sub-directory: count (2) + 5 entries (60) + next (4) = 66
	const date_at, exposure_at, offset_at = sub_at + 66, sub_at + 86, sub_at + 94
	ans := build(order, 8,
		entry{0x010f, 2, 6, make_at},
		entry{0x0112, 3, 1, 6},
		entry{0x8769, 4, 1, sub_at},
	)
	ans = append(ans, "Canon\x00"...)
	sub := build(order, 8,
		entry{0x829a, 5, 1, exposure_at},
		entry{0x8827, 3, 1, 400},
		entry{0x9003, 2, 20, date_at},
		entry{0x9011, 2, uint32(len(offset_time) + 1), offset_at},
		// ignored: the sub-directory cannot change the orientation or
		// point to more directories
		entry{0x0112, 3, 1, 3},
	)
	ans = append(ans, sub[8:]...)
	ans = append(ans, "2024:03:05 14:30:15\x00"...)
	ans = order.AppendUint32(order.AppendUint32(ans, 1), 250)
	return append(ans, offset_time+"\x00"...)
}

func str(t *testing.T, x *Exif, name FieldName) string {
	tag, err := x.Get(name)
	require.NoError(t, err)
	ans, err := tag.StringVal()
	require.NoError(t, err)
	return ans
}

func TestPhotoFields(t *testing.T) {
	for _, order := range []binary.AppendByteOrder{binary.LittleEndian, binary.BigEndian} {
		data := photo(order, "+05:30")
		x, err := Decode(data)
		require.NoError(t, err)
		require.Equal(t, 6, orientation(t, data))
		require.Equal(t, "Canon", str(t, x, Make))
		tag, err := x.Get(ISOSpeedRatings)
		require.NoError(t, err)
		iso, err := tag.Int(0)
		require.NoError(t, err)
		require.Equal(t, 400, iso)
		_, err = tag.StringVal()
		require.Error(t, err)
		tag, err = x.Get(ExposureTime)
		require.NoError(t, err)
		num, den, err := tag.Rat2(0)
		require.NoError(t, err)
		require.Equal(t, []int64{1, 250}, []int64{num, den})
		_, err = tag.Int(0)
		require.Error(t, err)
		when, err := x.DateTime()
		require.NoError(t, err)
		require.Equal(t, "2024-03-05T14:30:15+05:30", when.Format(time.RFC3339))

		x, err = Decode(photo(order, "     "))
		require.NoError(t, err)
		when, err = x.DateTime()
		require.NoError(t, err)
		require.Equal(t, time.Date(2024, 3, 5, 14, 30, 15, 0, time.Local), when)

		// a truncated sub-directory leaves IFD0 usable
		x, err = Decode(data[:70])
		require.NoError(t, err)
		require.Equal(t, "Canon", str(t, x, Make))
		_, err = x.DateTime()
		require.Error(t, err)
	}
}

func TestBadSubDirectory(t *testing.T) {
	le := binary.LittleEndian
	for _, offset := range []uint32{0, 1, 8, 0xffffffff} {
		data := build(le, 0, entry{0x0112, 3, 1, 6}, entry{0x8769, 4, 1, offset})
		require.Equal(t, 6, orientation(t, data), "offset: %d", offset)
	}
}

func TestCameraInSubDirectory(t *testing.T) {
	le := binary.LittleEndian
	inline := func(s string) uint32 { return le.Uint32([]byte(s)) }
	for _, tc := range []struct{ ifd0, sub, expected string }{
		{"A\x00\x00\x00", "B\x00\x00\x00", "A"},
		{"\x00\x00\x00\x00", "B\x00\x00\x00", "B"},
		{"A\x00\x00\x00", "\x00\x00\x00\x00", "A"},
	} {
		// the sub-directory starts after the 2 entries of IFD0, at offset 38
		data := build(le, 0, entry{0x010f, 2, 4, inline(tc.ifd0)}, entry{0x8769, 4, 1, 38})
		data = append(data, build(le, 0, entry{0x010f, 2, 4, inline(tc.sub)})[8:]...)
		x, err := Decode(data)
		require.NoError(t, err)
		require.Equal(t, tc.expected, str(t, x, Make), "%+v", tc)
	}
}

// Data with a GPS sub-directory
func located(order binary.AppendByteOrder, lat_ref, long_ref string, dms [3]uint32, den uint32) []byte {
	// IFD0: header (8) + count (2) + 1 entry (12) + next (4) = 26
	// GPS: count (2) + 6 entries (72) + next (4) = 78
	const gps_at, data_at = 26, 26 + 78
	ref := func(s string) uint32 {
		var b [4]byte
		copy(b[:], s)
		// stored inline, as written by build
		return order.(binary.ByteOrder).Uint32(b[:])
	}
	ans := build(order, 8, entry{0x8825, 4, 1, gps_at})
	gps := build(order, 8,
		entry{0x01, 2, 2, ref(lat_ref)},
		entry{0x02, 5, 3, data_at},
		entry{0x03, 2, 2, ref(long_ref)},
		entry{0x04, 5, 3, data_at},
		entry{0x05, 1, 1, ref("\x01")},
		entry{0x06, 5, 1, data_at},
	)
	ans = append(ans, gps[8:]...)
	for _, v := range dms {
		ans = order.AppendUint32(order.AppendUint32(ans, v), den)
	}
	return ans
}

func TestGPS(t *testing.T) {
	for _, order := range []binary.AppendByteOrder{binary.LittleEndian, binary.BigEndian} {
		x, err := Decode(located(order, "N", "E", [3]uint32{12, 30, 36}, 1))
		require.NoError(t, err)
		lat, long, err := x.LatLong()
		require.NoError(t, err)
		require.InDelta(t, 12.51, lat, 1e-9)
		require.InDelta(t, 12.51, long, 1e-9)
		alt, err := x.Altitude()
		require.NoError(t, err)
		require.Equal(t, -12.0, alt)

		x, err = Decode(located(order, "S", "W", [3]uint32{12, 30, 36}, 1))
		require.NoError(t, err)
		lat, long, err = x.LatLong()
		require.NoError(t, err)
		require.InDelta(t, -12.51, lat, 1e-9)
		require.InDelta(t, -12.51, long, 1e-9)

		for _, data := range [][]byte{
			located(order, "X", "E", [3]uint32{12, 30, 36}, 1), // bad reference
			located(order, "N", "E", [3]uint32{91, 0, 0}, 1),   // out of range
			located(order, "N", "E", [3]uint32{12, 30, 36}, 0), // zero denominator
		} {
			x, err = Decode(data)
			require.NoError(t, err)
			_, _, err = x.LatLong()
			require.Error(t, err)
		}
	}
}

func TestParseDegrees(t *testing.T) {
	for _, s := range []string{"12,30,36", "12;30;36", "-12,30,36", "12,0,30,0,36,0"} {
		v, err := parse_degrees(s)
		require.NoError(t, err, s)
		require.InDelta(t, 12.51, v, 1e-9, s)
	}
	for _, s := range []string{"", "12", "a,b,c", "1,2,3,4"} {
		_, err := parse_degrees(s)
		require.Error(t, err, s)
	}
}
