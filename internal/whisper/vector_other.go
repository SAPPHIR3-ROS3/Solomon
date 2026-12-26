//go:build !amd64 && !arm64

package whisper

var vectors = false

func dotBlocks(rows *uint8, scales *blockScale, values *int8, factors, totals *float32, blocks int, out *[packedRows]float32) {
	panic("whisper: no vector instructions")
}

func dotFloats(rows, a, b *float32, stride, count int, x, y *[dotRows]float32) {
	panic("whisper: no vector instructions")
}

func sumHeads(dst, rows, weights *float32, count int) {
	panic("whisper: no vector instructions")
}

func peakOf(values *float32, count int) float32 {
	panic("whisper: no vector instructions")
}

func expSum(values *float32, count int, peak float32) float32 {
	panic("whisper: no vector instructions")
}
