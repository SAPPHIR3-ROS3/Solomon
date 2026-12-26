package whisper

import (
	"encoding/binary"
	"math/rand"
	"slices"
)

func KernelsForTest(seed int64) map[string][]float32 {
	random := rand.New(rand.NewSource(seed))
	numbers := func(count int, spread float64) []float32 {
		values := make([]float32, count)
		for i := range values {
			values[i] = float32(random.NormFloat64() * spread)
		}
		return values
	}
	results := map[string][]float32{}
	const rows, cols, columns = 70, 96, 5
	data := make([]byte, rows*cols/blockSize*quantBlock)
	random.Read(data)
	for block := 0; block < len(data); block += quantBlock {
		binary.LittleEndian.PutUint16(data[block:], 0x1c00+uint16(random.Intn(0x800)))
		binary.LittleEndian.PutUint16(data[block+2:], 0xac00+uint16(random.Intn(0x800)))
	}
	matrix := packQ5(data, rows, cols)
	input := numbers(cols*columns, 3)
	clear(input[blockSize : 2*blockSize])
	results["packed"] = make([]float32, rows*columns)
	matrix.mul(results["packed"], input, 1)
	results["row"] = make([]float32, cols)
	matrix.row(results["row"], 5)
	for name, size := range map[string]int{"float 64": 64, "float 77": 77, "float 240": 240} {
		source := rand.New(rand.NewSource(seed + int64(size)))
		random = source
		out := make([]float32, 7*5)
		mulFloat(out, numbers(7*size, 1), numbers(5*size, 1), size)
		results[name] = out
	}
	random = rand.New(rand.NewSource(seed))
	for _, count := range []int{5, 8, 1500} {
		weights := numbers(count, 6)
		softmax(weights)
		results["softmax"] = append(results["softmax"], weights...)
		sum := make([]float32, headWidth)
		addWeighted(sum, numbers(count*headWidth, 1), weights)
		results["sum"] = append(results["sum"], slices.Clone(sum)...)
	}
	return results
}
