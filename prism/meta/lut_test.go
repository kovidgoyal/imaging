package meta

import (
	"math"
	"math/rand/v2"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestLookupTables(t *testing.T) {
	type pipelines struct {
		src        CodingIndependentCodePoints
		fast, slow func(r, g, b float64) (float64, float64, float64)
	}
	var all []pipelines
	for p := range primaries {
		for tf := range transfer_functions {
			src := CodingIndependentCodePoints{ColorPrimaries: uint8(p), TransferCharacteristics: uint8(tf), VideoFullRange: 1, IsSet: true}
			use_lookup_tables = false
			slow := src.PipelineToSRGB()
			use_lookup_tables = true
			fast := src.PipelineToSRGB()
			if slow == nil {
				require.Nil(t, fast)
				continue
			}
			all = append(all, pipelines{src, fast.Transform, slow.Transform})
		}
	}
	require.NotEmpty(t, all)
	rng := rand.New(rand.NewPCG(1, 2))
	inputs := make([][3]float64, 0, 256+20000)
	for i := range 256 {
		v := float64(i) / 255
		inputs = append(inputs, [3]float64{v, float64((i*7)%256) / 255, float64((i*31)%256) / 255})
	}
	for range 20000 {
		inputs = append(inputs, [3]float64{float64(rng.IntN(65536)) / 65535, float64(rng.IntN(65536)) / 65535, float64(rng.IntN(65536)) / 65535})
	}
	for _, p := range all {
		var maxerr float64
		for _, in := range inputs {
			a, b, c := p.fast(in[0], in[1], in[2])
			x, y, z := p.slow(in[0], in[1], in[2])
			maxerr = max(maxerr, math.Abs(a-x), math.Abs(b-y), math.Abs(c-z))
		}
		require.LessOrEqual(t, maxerr*65535, 0.5, "%s", p.src)
	}
}

func TestLookupTablesNaN(t *testing.T) {
	f := outputCurve("13", transfer_functions[13].OETF)
	require.True(t, math.IsNaN(f(math.NaN())))
	require.Equal(t, 0., f(-1))
	require.Equal(t, 1., f(2))
	g := inputCurve("13", transfer_functions[13].EOTF)
	require.True(t, math.IsNaN(g(math.NaN())))
}
