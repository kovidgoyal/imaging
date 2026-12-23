// Package exif reads the EXIF metadata that the imaging package needs, at
// present only the orientation of the image.
//
// It is derived from github.com/rwcarlsen/goexif, Copyright (c) 2012, Robert
// Carlsen & Contributors, see the LICENSE file in this directory.
//
// The input is untrusted, so only the first directory (IFD0) is read. Offsets
// to other directories are never followed, which means that directories
// pointing at each other cannot cause a loop.
package exif

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
)

// FieldName is the name of an EXIF field.
type FieldName string

// Orientation is the field that specifies how to transform an image to display
// it correctly.
const Orientation FieldName = "Orientation"

// The fields that are loaded, all others are ignored
var fields = map[uint16]FieldName{0x0112: Orientation}

type dataType uint16

const (
	dtByte   dataType = 1
	dtShort  dataType = 3
	dtLong   dataType = 4
	dtSByte  dataType = 6
	dtSShort dataType = 8
	dtSLong  dataType = 9
)

// Size in bytes of the integer types, the only ones supported
var typeSize = map[dataType]uint64{
	dtByte: 1, dtShort: 2, dtLong: 4, dtSByte: 1, dtSShort: 2, dtSLong: 4,
}

// TagNotPresentError is returned when the requested field is not present.
type TagNotPresentError FieldName

func (t TagNotPresentError) Error() string {
	return fmt.Sprintf("exif: tag %q is not present", string(t))
}

// Tag is an integer valued EXIF tag.
type Tag struct {
	typ   dataType
	order binary.ByteOrder
	val   []byte
}

// Int returns the i'th value of this tag.
func (t *Tag) Int(i int) (int, error) {
	sz := int(typeSize[t.typ])
	if i < 0 || i >= len(t.val)/sz {
		return 0, fmt.Errorf("exif: tag value index %d out of range", i)
	}
	v := t.val[i*sz:]
	switch t.typ {
	case dtByte:
		return int(v[0]), nil
	case dtSByte:
		return int(int8(v[0])), nil
	case dtShort:
		return int(t.order.Uint16(v)), nil
	case dtSShort:
		return int(int16(t.order.Uint16(v))), nil
	case dtLong:
		return int(t.order.Uint32(v)), nil
	default:
		return int(int32(t.order.Uint32(v))), nil
	}
}

// Exif is decoded EXIF data.
type Exif struct {
	tags map[FieldName]*Tag
}

// Get returns the tag for the named field. A TagNotPresentError is returned if
// there is no such tag.
func (x *Exif) Get(name FieldName) (*Tag, error) {
	if t, ok := x.tags[name]; ok {
		return t, nil
	}
	return nil, TagNotPresentError(name)
}

// Decode parses EXIF data, which must be in the TIFF format, optionally
// preceded by the "Exif\0\0" marker used in JPEG files. A complete TIFF file
// can also be used. The returned object does not reference data.
func Decode(data []byte) (*Exif, error) {
	data = bytes.TrimPrefix(data, []byte("Exif\x00\x00"))
	if len(data) < 8 {
		return nil, errors.New("exif: data is too short")
	}
	var order binary.ByteOrder
	switch string(data[:4]) {
	case "II*\x00":
		order = binary.LittleEndian
	case "MM\x00*":
		order = binary.BigEndian
	default:
		return nil, errors.New("exif: not a TIFF header")
	}
	size := uint64(len(data))
	offset := uint64(order.Uint32(data[4:]))
	if offset < 8 || offset+2 > size {
		return nil, fmt.Errorf("exif: invalid offset to first directory: %d", offset)
	}
	num := uint64(order.Uint16(data[offset:]))
	offset += 2
	const entry_size = 12
	if offset+num*entry_size > size {
		return nil, errors.New("exif: first directory is truncated")
	}
	x := &Exif{tags: map[FieldName]*Tag{}}
	for i := range num {
		entry := data[offset+i*entry_size:][:entry_size]
		name, found := fields[order.Uint16(entry)]
		if !found {
			continue
		}
		typ := dataType(order.Uint16(entry[2:]))
		n := typeSize[typ] * uint64(order.Uint32(entry[4:]))
		if n == 0 {
			continue
		}
		// values that fit in four bytes are stored in the entry itself
		val := entry[8:]
		if n > 4 {
			start := uint64(order.Uint32(val))
			if start+n > size {
				continue
			}
			val = data[start:]
		}
		x.tags[name] = &Tag{typ: typ, order: order, val: val[:n]}
	}
	// copy only after all entries are read, so that repeated entries do not
	// cause repeated copies
	for _, t := range x.tags {
		t.val = bytes.Clone(t.val)
	}
	return x, nil
}
