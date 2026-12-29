package webp

import (
	"bytes"
	"errors"
	"image"
	"io"

	"github.com/kovidgoyal/imaging/streams"
	"github.com/kovidgoyal/imaging/types"
	"golang.org/x/image/riff"
	"golang.org/x/image/vp8"
	"golang.org/x/image/vp8l"
)

var (
	errNotExtended = errors.New("there was no vp8x header in this webp file, it cannot be animated")
	errNotAnimated = errors.New("the vp8x header did not have the animation bit set")
)

func decodeAnimated(r io.Reader, budget *types.PixelBudget) (*AnimatedWEBP, error) {
	riffReader, err := webpRiffReader(r)
	if err != nil {
		return nil, err
	}

	vp8xHeader, err := validateVP8XHeader(riffReader)
	if err != nil {
		return nil, err
	}

	if err = budget.CheckSize(int(vp8xHeader.CanvasWidth), int(vp8xHeader.CanvasHeight)); err != nil {
		return nil, err
	}

	animHeader, err := validateANIMHeader(riffReader)
	if err != nil {
		return nil, err
	}
	awp := AnimatedWEBP{
		Frames: make([]Frame, 0, 128),
		Header: animHeader,
		Config: image.Config{
			ColorModel: nil, // TODO(patricsss) set the color model correctly
			Width:      int(vp8xHeader.CanvasWidth),
			Height:     int(vp8xHeader.CanvasHeight),
		},
	}

	for {
		frame, err := parseFrame(riffReader, budget)
		if err != nil {
			if err == io.EOF {
				break
			}
			return nil, err
		}

		awp.Frames = append(awp.Frames, *frame)
	}

	return &awp, nil
}

func validateVP8XHeader(r *riff.Reader) (VP8XHeader, error) {
	fourCC, chunkLen, chunkData, err := r.Next()
	if err != nil {
		return VP8XHeader{}, err
	}
	if fourCC != fccVP8X {
		return VP8XHeader{}, errNotExtended
	}
	if chunkLen != 10 {
		return VP8XHeader{}, errInvalidFormat
	}

	h := parseVP8XHeader(chunkData)
	if !h.Animation {
		return VP8XHeader{}, errNotAnimated
	}

	return h, nil
}

func validateANIMHeader(r *riff.Reader) (ANIMHeader, error) {
	fourCC, chunkLen, chunkData, err := r.Next()
	if err != nil {
		return ANIMHeader{}, err
	}
	if fourCC != fccANIM {
		return ANIMHeader{}, errInvalidFormat
	}
	if chunkLen != 6 {
		return ANIMHeader{}, errInvalidFormat
	}

	h := parseANIMHeader(chunkData)

	return h, nil
}

func parseFrame(r *riff.Reader, budget *types.PixelBudget) (*Frame, error) {
	fourCC, chunkLen, chunkData, err := r.Next()
	if err != nil {
		return nil, err
	}
	if fourCC != fccANMF {
		return nil, errInvalidFormat
	}

	// ANMF headers are 16 bytes
	if chunkLen < 16 {
		return nil, errInvalidFormat
	}
	anmfHeader := parseANMFHeader(chunkData)
	// the alpha channel is allocated using the size from this header
	if err = budget.CheckSize(int(anmfHeader.FrameWidth), int(anmfHeader.FrameHeight)); err != nil {
		return nil, err
	}
	// the size in the image data can differ from that in the header
	add_to_budget := func(width, height int) error {
		return budget.Add(max(width, int(anmfHeader.FrameWidth)), max(height, int(anmfHeader.FrameHeight)))
	}

	// buffer chunk data based on chunkLen for safety
	// TODO(patricsss): establish if this is necessary, perhaps chunkData has a bounds
	wrappedChunkData, err := rewrap(chunkData, int(chunkLen-16))
	if err != nil {
		return nil, err
	}
	subReader := NewSubChunkReader(wrappedChunkData)

	var (
		alpha  []byte
		stride int
		i      *image.YCbCr
	)

	subFourCC, subChunkData, subChunkLen, err := subReader.Next()
	if subFourCC == fccALPH {
		alpha, stride, err = decodeAlpha(subChunkData, int(subChunkLen), anmfHeader)
		if err != nil {
			return nil, err
		}
		// read next chunk
		subFourCC, subChunkData, subChunkLen, err = subReader.Next()
		if err != nil {
			return nil, err
		}
	}
	var out image.Image
	switch subFourCC {
	case fccVP8:
		i, err = decodeVp8Bitstream(subChunkData, int(subChunkLen), add_to_budget)
		if err != nil {
			return nil, err
		}
		if len(alpha) > 0 {
			out = &image.NYCbCrA{
				YCbCr:   *i,
				A:       alpha,
				AStride: stride,
			}
		} else {
			out = i
		}
	case fccVP8L:
		// read the size from the header first, then rewind
		data, err := io.ReadAll(subChunkData)
		if err != nil {
			return nil, err
		}
		c, err := vp8l.DecodeConfig(bytes.NewReader(data))
		if err != nil {
			return nil, err
		}
		if err = add_to_budget(c.Width, c.Height); err != nil {
			return nil, err
		}
		out, err = vp8l.Decode(bytes.NewReader(data))
		if err != nil {
			return nil, err
		}
	default:
		return nil, errInvalidFormat
	}

	return &Frame{
		Header: anmfHeader,
		Frame:  out,
	}, nil
}

func decodeVp8Bitstream(chunkData io.Reader, chunkLen int, add_to_budget func(int, int) error) (*image.YCbCr, error) {
	dec := vp8.NewDecoder()
	dec.Init(chunkData, chunkLen)

	fh, err := dec.DecodeFrameHeader()
	if err != nil {
		return nil, err
	}
	if err = add_to_budget(fh.Width, fh.Height); err != nil {
		return nil, err
	}

	i, err := dec.DecodeFrame()
	if err != nil {
		return nil, err
	}

	return i, nil
}

func decodeAlpha(chunkData io.Reader, chunkLen int, h ANMFHeader) (alpha []byte, alphaStride int, err error) {
	if chunkLen < 1 {
		return nil, 0, errInvalidFormat
	}
	alphHeader := parseALPHHeader(chunkData)
	// Length of the chunk minus 1 byte for the ALPH header
	buf := make([]byte, chunkLen-1)
	n, err := io.ReadFull(chunkData, buf)
	if err != nil {
		return nil, 0, err
	}
	if n != len(buf) {
		return nil, 0, errInvalidFormat
	}

	alpha, alphaStride, err = readAlpha(bytes.NewReader(buf), h.FrameWidth-1, h.FrameHeight-1, alphHeader.Compression)
	unfilterAlpha(alpha, alphaStride, alphHeader.FilteringMethod)
	return alpha, alphaStride, nil
}

func rewrap(r io.Reader, length int) (io.Reader, error) {
	data, err := streams.ReadExactly(r, int64(length))
	if err != nil {
		return nil, err
	}
	return bytes.NewReader(data), nil
}
