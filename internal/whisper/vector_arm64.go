package whisper

var vectors = true

//go:noescape
func dotBlocks(rows *uint8, scales *blockScale, values *int8, factors, totals *float32, blocks int, out *[packedRows]float32)

//go:noescape
func dotFloats(rows, a, b *float32, stride, count int, x, y *[dotRows]float32)

//go:noescape
func sumHeads(dst, rows, weights *float32, count int)

//go:noescape
func peakOf(values *float32, count int) float32

//go:noescape
func expSum(values *float32, count int, peak float32) float32
