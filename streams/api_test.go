package streams

import (
	"bytes"
	"io"
	"math"
	"testing"
	"testing/iotest"

	"github.com/stretchr/testify/require"
)

func TestReadExactly(t *testing.T) {
	data := make([]byte, 300*1024+7)
	for i := range data {
		data[i] = byte(i % 251)
	}
	for _, n := range []int{0, 1, 64 * 1024, 64*1024 + 1, len(data)} {
		ans, err := ReadExactly(bytes.NewReader(data), int64(n))
		require.NoError(t, err)
		require.Equal(t, data[:n], ans)
		ans, err = ReadExactly(iotest.HalfReader(bytes.NewReader(data)), int64(n))
		require.NoError(t, err)
		require.Equal(t, data[:n], ans)
	}
	r := bytes.NewReader(data)
	_, err := ReadExactly(r, 3)
	require.NoError(t, err)
	require.Equal(t, len(data)-3, r.Len(), "read more than requested")
	_, err = ReadExactly(bytes.NewReader(nil), 1)
	require.ErrorIs(t, err, io.EOF)
	_, err = ReadExactly(bytes.NewReader(data), math.MaxInt32)
	require.ErrorIs(t, err, io.ErrUnexpectedEOF)
	_, err = ReadExactly(bytes.NewReader(data), -1)
	require.Error(t, err)
}
