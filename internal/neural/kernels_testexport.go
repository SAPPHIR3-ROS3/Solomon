package neural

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
	data := make([]byte, rows*cols/BlockSize*Q5Block)
	random.Read(data)
	for block := 0; block < len(data); block += Q5Block {
		binary.LittleEndian.PutUint16(data[block:], 0x1c00+uint16(random.Intn(0x800)))
		binary.LittleEndian.PutUint16(data[block+2:], 0xac00+uint16(random.Intn(0x800)))
	}
	matrix := PackQ5(data, rows, cols)
	input := numbers(cols*columns, 3)
	clear(input[BlockSize : 2*BlockSize])
	results["packed"] = make([]float32, rows*columns)
	matrix.Mul(results["packed"], input, 1)
	wide := make([]byte, rows*cols/BlockSize*Q8Block)
	for i := range wide {
		wide[i] = byte(random.Intn(255) - 127)
		if i/Q8Block < cols/BlockSize {
			wide[i] = quantizedSteps
		}
	}
	for block := 0; block < len(wide); block += Q8Block {
		binary.LittleEndian.PutUint16(wide[block:], 0x1c00+uint16(random.Intn(0x800)))
	}
	results["packed 8"] = make([]float32, rows*columns)
	loud := slices.Repeat([]float32{3}, cols)
	PackQ8(wide, rows, cols).Mul(results["packed 8"], append(loud, input[cols:]...), 1)
	results["row"] = make([]float32, cols)
	matrix.Row(results["row"], 5)
	for name, size := range map[string]int{"float 64": 64, "float 77": 77, "float 240": 240} {
		source := rand.New(rand.NewSource(seed + int64(size)))
		random = source
		out := make([]float32, 7*5)
		MulFloat(out, numbers(7*size, 1), numbers(5*size, 1), size)
		results[name] = out
	}
	random = rand.New(rand.NewSource(seed))
	for _, count := range []int{5, 8, 1500} {
		weights := numbers(count, 6)
		Softmax(weights)
		results["softmax"] = append(results["softmax"], weights...)
		sum := make([]float32, HeadWidth)
		AddWeighted(sum, numbers(count*HeadWidth, 1), weights)
		results["sum"] = append(results["sum"], slices.Clone(sum)...)
	}
	return results
}
