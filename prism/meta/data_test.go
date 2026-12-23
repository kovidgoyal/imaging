package meta

import (
	"testing"

	"github.com/kovidgoyal/imaging/exif"
	"github.com/stretchr/testify/require"
)

func TestCloneKeepsExif(t *testing.T) {
	e, err := exif.Decode([]byte("II*\x00\x08\x00\x00\x00\x00\x00"))
	require.NoError(t, err)
	md := &Data{}
	// as done for TIFF files, where there is no separate Exif data
	md.SetExif(e)
	got, err := md.Clone().Exif()
	require.NoError(t, err)
	require.Same(t, e, got)
}
