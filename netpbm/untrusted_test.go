package netpbm

import (
	"runtime"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestHugeDimensions(t *testing.T) {
	for _, data := range []string{
		"P1\n200000 200000\n0 ",
		"P2\n200000 200000\n255\n0 ",
		"P3\n200000 200000\n255\n0 ",
		"P4\n2000000 200000\n\x00",
		"P5\n200000 200000\n255\n\x00",
		"P6\n200000 200000\n65535\n\x00",
		"P7\nWIDTH 200000\nHEIGHT 200000\nDEPTH 3\nMAXVAL 255\nENDHDR\n\x00",
		// overflows
		"P6\n4294967296 4294967296\n255\n\x00",
		"P4\n0 18446744073709551615\n\x00",
	} {
		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)
		img, err := Decode(strings.NewReader(data))
		runtime.ReadMemStats(&after)
		// the ASCII grayscale formats return truncated data without an error
		if !strings.HasPrefix(data, "P1") && !strings.HasPrefix(data, "P2") {
			require.Error(t, err, "%q returned %T", data, img)
		}
		require.Less(t, after.TotalAlloc-before.TotalAlloc, uint64(16*1024*1024), "%q", data)
	}
}
