package meta

import (
	"math"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestPQ(t *testing.T) {
	for _, nits := range []float64{0, 0.01, 1, 100, 203, 1000, 4000, 10000} {
		require.InDelta(t, nits, pqDecode(pqEncode(nits)), 1e-6*max(1, nits))
	}
	// PQ code for 100 nits is ~0.508 and 10000 nits is 1
	require.InDelta(t, 0.508, pqEncode(100), 1e-3)
	require.InDelta(t, 1, pqEncode(10000), 1e-9)
	// Agrees with the CICP transfer function
	tf := transfer_functions[16]
	for _, e := range []float64{0, 0.1, 0.5, 0.75, 1} {
		require.InDelta(t, tf.EOTF(e)*10000, pqDecode(e), 1e-6)
	}
}

func TestToneMapping(t *testing.T) {
	lum := [3]float64{0.2627, 0.6780, 0.0593} // BT.2020
	tm := newRec2408ToneMapper(0, pqSourcePeakNits, 0, sdrTargetNits, lum)
	gray := func(nits float64) float64 {
		v := nits / pqSourcePeakNits
		r, g, b := tm.toneMap(v, v, v)
		require.InDelta(t, r, g, 1e-9)
		require.InDelta(t, r, b, 1e-9)
		return r
	}
	// monotonic, black stays black, peak maps to at most target peak
	prev := -1.
	for nits := 0.; nits <= 10000; nits += 25 {
		v := gray(nits)
		// allow for tiny interpolation errors from the lookup table
		require.GreaterOrEqual(t, v, prev-1e-6, "nits: %v", nits)
		prev = v
	}
	require.InDelta(t, 0, gray(0), 1e-9)
	require.InDelta(t, 1, gray(10000), 1e-3)
	// low luminances are unchanged, apart from scaling to target peak
	require.InDelta(t, 10./sdrTargetNits, gray(10), 1e-3)

	o := newHLGOOTF(hlgSourceNits, hlgTargetNits, lum)
	require.Less(t, o.exponent, 0.)
	r, g, b := o.apply(0.5, 0.5, 0.5)
	require.InDelta(t, math.Pow(0.5, 1+o.exponent), r, 1e-9)
	require.Equal(t, r, g)
	require.Equal(t, r, b)

	// gamut mapping leaves in gamut colors alone and brings others into range
	require.Equal(t, [3]float64{0.2, 0.5, 0.7}, gamutMap([3]float64{0.2, 0.5, 0.7}, lum, 0.3))
	for _, c := range [][3]float64{{1.5, 0.2, -0.1}, {-0.2, 0.9, 0.1}, {3, 3, 3}} {
		m := gamutMap(c, lum, 0.3)
		for _, x := range m {
			require.GreaterOrEqual(t, x, -1e-9, "%v -> %v", c, m)
			require.LessOrEqual(t, x, 1+1e-9, "%v -> %v", c, m)
		}
	}
}
