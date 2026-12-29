package types

import (
	"errors"
	"fmt"
)

// ErrTooManyPixels is returned when decoding an image would need more pixels
// than the specified limit.
var ErrTooManyPixels = errors.New("image has more pixels than the limit")

// PixelBudget limits the number of pixels that are decoded from an image. The
// zero value imposes no limit.
type PixelBudget struct {
	// The maximum number of pixels, zero or less means no limit
	Max  int64
	used int64
}

func (b *PixelBudget) check(width, height int, available int64) error {
	if b.Max <= 0 {
		return nil
	}
	// written to avoid overflow
	if width < 0 || height < 0 || (width > 0 && int64(height) > available/int64(width)) {
		return fmt.Errorf("%w of %d: %dx%d", ErrTooManyPixels, b.Max, width, height)
	}
	return nil
}

// CheckSize returns an error if an image of the specified size is larger than
// the limit, without using up any of the budget. Use it for the size of the
// canvas of an animation.
func (b *PixelBudget) CheckSize(width, height int) error {
	return b.check(width, height, b.Max)
}

// Add uses up the budget for a frame of the specified size, returning an error
// if the total for all frames exceeds the limit. Call it before allocating
// memory for the frame.
func (b *PixelBudget) Add(width, height int) error {
	if err := b.check(width, height, b.Max-b.used); err != nil {
		return err
	}
	if b.Max > 0 {
		b.used += int64(width) * int64(height)
	}
	return nil
}
