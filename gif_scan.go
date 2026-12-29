package imaging

import (
	"bufio"
	"io"

	"github.com/kovidgoyal/imaging/types"
)

// check_gif_frames adds the size of every frame in a GIF file to the budget,
// without decoding them, as the image/gif package has no way to limit this.
//
// It must see every frame that gif.DecodeAll() would, so it parses blocks
// exactly as that function does. It returns nil on truncated or invalid data,
// as decoding stops with an error at the same point, having allocated only the
// frames already counted.
func check_gif_frames(r io.Reader, budget *types.PixelBudget) error {
	br := bufio.NewReader(r)
	var buf [256]byte
	read := func(n int) bool {
		_, err := io.ReadFull(br, buf[:n])
		return err == nil
	}
	skip := func(n int) bool {
		_, err := br.Discard(n)
		return err == nil
	}
	skip_sub_blocks := func() bool {
		for {
			n, err := br.ReadByte()
			if err != nil {
				return false
			}
			if n == 0 {
				return true
			}
			if !skip(int(n)) {
				return false
			}
		}
	}
	skip_color_table := func(fields byte) bool {
		return fields&0x80 == 0 || skip(3<<(1+fields&7))
	}
	// header and logical screen descriptor
	if !read(13) || !skip_color_table(buf[10]) {
		return nil
	}
	for {
		block_type, err := br.ReadByte()
		if err != nil {
			return nil
		}
		switch block_type {
		case 0x21: // extension
			label, err := br.ReadByte()
			if err != nil {
				return nil
			}
			switch label {
			case 0xf9: // graphic control, has a fixed size
				if !read(6) {
					return nil
				}
				continue
			case 0x01: // plain text
				if !skip(13) {
					return nil
				}
			case 0xfe: // comment
			case 0xff: // application
				size, err := br.ReadByte()
				if err != nil || !skip(int(size)) {
					return nil
				}
			default:
				return nil
			}
			if !skip_sub_blocks() {
				return nil
			}
		case 0x2c: // image descriptor
			if !read(9) {
				return nil
			}
			width, height := int(buf[4])|int(buf[5])<<8, int(buf[6])|int(buf[7])<<8
			if err := budget.Add(width, height); err != nil {
				return err
			}
			// the local color table, the LZW code size and the image data
			if !skip_color_table(buf[8]) || !skip(1) || !skip_sub_blocks() {
				return nil
			}
		default: // trailer or unknown
			return nil
		}
	}
}
