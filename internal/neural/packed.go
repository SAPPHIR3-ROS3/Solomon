package neural

import (
	"encoding/binary"
	"math"
	"unsafe"
)

const (
	BlockSize      = 32
	packedRows     = 4
	laneSteps      = 8
	Q5Block        = 24
	Q8Block        = 34
	byteOffset     = 128
	vectorTile     = 16
	parallelWork   = 1 << 18
	parallelLoad   = 1 << 13
	evenLanes      = 0x0000ffff0000ffff
	quantizedSteps = 127
)

type blockScale struct {
	factor [packedRows]float32
	offset [packedRows]float32
	sum    [packedRows]int32
}

type Packed struct {
	Rows, Cols int
	words      []uint64
	bytes      []uint8
	scales     []blockScale
}

func PackQ5(data []byte, rows, cols int) *Packed {
	groups, blocks := (rows+packedRows-1)/packedRows, cols/BlockSize
	m := &Packed{Rows: rows, Cols: cols, scales: make([]blockScale, groups*blocks)}
	if vectors {
		m.bytes = make([]uint8, groups*cols*packedRows)
	} else {
		m.words = make([]uint64, groups*cols)
	}
	for row := range rows {
		group, lane := row/packedRows, row%packedRows
		for b := range blocks {
			block := data[(row*blocks+b)*Q5Block:][:Q5Block]
			scale := &m.scales[group*blocks+b]
			scale.factor[lane] = HalfToFloat(binary.LittleEndian.Uint16(block))
			scale.offset[lane] = HalfToFloat(binary.LittleEndian.Uint16(block[2:]))
			high := binary.LittleEndian.Uint32(block[4:])
			for i, value := range block[8:] {
				low := value&15 | uint8(high>>i&1)<<4
				top := value>>4 | uint8(high>>(i+BlockSize/2)&1)<<4
				m.set(group, b*BlockSize+i, lane, low)
				m.set(group, b*BlockSize+i+BlockSize/2, lane, top)
				scale.sum[lane] += int32(low) + int32(top)
			}
		}
	}
	return m
}

func PackQ8(data []byte, rows, cols int) *Packed {
	groups, blocks := (rows+packedRows-1)/packedRows, cols/BlockSize
	m := &Packed{Rows: rows, Cols: cols, scales: make([]blockScale, groups*blocks), bytes: make([]uint8, groups*cols*packedRows)}
	for row := range rows {
		group, lane := row/packedRows, row%packedRows
		for b := range blocks {
			block := data[(row*blocks+b)*Q8Block:][:Q8Block]
			m.scales[group*blocks+b].factor[lane] = HalfToFloat(binary.LittleEndian.Uint16(block))
			copy(m.bytes[m.at(group, b*BlockSize, lane):], block[2:])
		}
	}
	return m
}

func (m *Packed) at(group, col, lane int) int {
	return ((group*m.Cols+col/BlockSize*BlockSize)*packedRows + lane*BlockSize) + col%BlockSize
}

func (m *Packed) set(group, col, lane int, value uint8) {
	if m.bytes != nil {
		m.bytes[m.at(group, col, lane)] = value
		return
	}
	m.words[group*m.Cols+col] |= uint64(value) << (16 * lane)
}

func (m *Packed) get(group, col, lane int) uint8 {
	if m.bytes != nil {
		return m.bytes[m.at(group, col, lane)]
	}
	return uint8(m.words[group*m.Cols+col] >> (16 * lane))
}

func (m *Packed) Row(dst []float32, row int) {
	group, lane := row/packedRows, row%packedRows
	blocks := m.Cols / BlockSize
	for b := range blocks {
		scale := &m.scales[group*blocks+b]
		for i := range BlockSize {
			dst[b*BlockSize+i] = float32(m.get(group, b*BlockSize+i, lane))*scale.factor[lane] + scale.offset[lane]
		}
	}
}

type quantized struct {
	values []uint8
	scale  []float32
	sum    []float32
}

func (q *quantized) load(src []float32, signed bool, threads int) {
	blocks := len(src) / BlockSize
	q.values = Grow(q.values, len(src))
	q.scale, q.sum = Grow(q.scale, blocks), Grow(q.sum, blocks)
	if len(src) < parallelLoad {
		threads = 1
	}
	Parallel(threads, blocks, func(first, last int) { q.loadBlocks(src, signed, first, last) })
}

func (q *quantized) loadBlocks(src []float32, signed bool, first, last int) {
	for b := first; b < last; b++ {
		in := (*[BlockSize]float32)(src[b*BlockSize:])
		out := (*[BlockSize]uint8)(q.values[b*BlockSize:])
		var peak float32
		for _, value := range in {
			peak = max(peak, value, -value)
		}
		scale := peak / quantizedSteps
		inverse := float32(0)
		if scale > 0 {
			inverse = 1 / scale
		}
		var sum int32
		for i, value := range in {
			level := int32(value*inverse + byteOffset + 0.5)
			out[i] = uint8(level)
			sum += level
		}
		if signed {
			for i := range out {
				out[i] ^= byteOffset
			}
		}
		q.scale[b], q.sum[b] = scale, float32(sum-byteOffset*BlockSize)
	}
}

func (m *Packed) Mul(dst, src []float32, threads int) {
	count := len(src) / m.Cols
	groups, blocks := (m.Rows+packedRows-1)/packedRows, m.Cols/BlockSize
	columns := quantizedPool.Get().(*quantized)
	defer quantizedPool.Put(columns)
	columns.load(src, m.words == nil, threads)
	run := func(firstGroup, lastGroup int) {
		var sums [packedRows]float32
		for tile := 0; tile < count; tile += vectorTile {
			for group := firstGroup; group < lastGroup; group++ {
				scales := m.scales[group*blocks:][:blocks]
				for v := tile; v < min(tile+vectorTile, count); v++ {
					values, factors, totals := columns.values[v*m.Cols:][:m.Cols], columns.scale[v*blocks:][:blocks], columns.sum[v*blocks:][:blocks]
					if m.bytes != nil && vectors {
						bytes := m.bytes[group*m.Cols*packedRows:][:m.Cols*packedRows]
						dotBlocks(&bytes[0], &scales[0], (*int8)(unsafe.Pointer(&values[0])), &factors[0], &totals[0], blocks, &sums)
					} else if m.bytes != nil {
						sums = dotBytes(m.bytes[group*m.Cols*packedRows:][:m.Cols*packedRows], scales, values, factors, totals)
					} else {
						sums = dotPacked(m.words[group*m.Cols:][:m.Cols], scales, values, factors, totals)
					}
					copy(dst[v*m.Rows+group*packedRows:(v+1)*m.Rows], sums[:])
				}
			}
		}
	}
	if count*m.Rows*m.Cols < parallelWork {
		run(0, groups)
		return
	}
	Parallel(threads, groups, run)
}

func dotBytes(rows []uint8, scales []blockScale, values []uint8, factors, totals []float32) (sums [packedRows]float32) {
	for b := range scales {
		scale, block := &scales[b], (*[BlockSize]uint8)(values[b*BlockSize:])
		for lane := range sums {
			row := (*[BlockSize]uint8)(rows[(b*packedRows+lane)*BlockSize:])
			var sum int32
			for i, value := range block {
				sum += int32(int8(row[i])) * int32(int8(value))
			}
			sums[lane] += factors[b] * (scale.factor[lane]*float32(sum) + scale.offset[lane]*totals[b])
		}
	}
	return sums
}

func dotPacked(words []uint64, scales []blockScale, values []uint8, factors, totals []float32) [packedRows]float32 {
	var r0, r1, r2, r3 float32
	factors, totals = factors[:len(scales)], totals[:len(scales)]
	for b := range scales {
		w := (*[BlockSize]uint64)(words[b*BlockSize:])
		v := (*[BlockSize]uint8)(values[b*BlockSize:])
		var even, odd uint64
		for i := 0; i <= BlockSize-laneSteps; i += laneSteps {
			w8 := (*[laneSteps]uint64)(w[i:])
			v8 := (*[laneSteps]uint8)(v[i:])
			lanes := w8[0]*uint64(v8[0]) + w8[1]*uint64(v8[1]) + w8[2]*uint64(v8[2]) + w8[3]*uint64(v8[3]) +
				w8[4]*uint64(v8[4]) + w8[5]*uint64(v8[5]) + w8[6]*uint64(v8[6]) + w8[7]*uint64(v8[7])
			even += lanes & evenLanes
			odd += lanes >> 16 & evenLanes
		}
		scale := &scales[b]
		factor, total := factors[b], totals[b]
		r0 += factor * (scale.factor[0]*float32(int32(even)-byteOffset*scale.sum[0]) + scale.offset[0]*total)
		r1 += factor * (scale.factor[1]*float32(int32(odd)-byteOffset*scale.sum[1]) + scale.offset[1]*total)
		r2 += factor * (scale.factor[2]*float32(int32(even>>32)-byteOffset*scale.sum[2]) + scale.offset[2]*total)
		r3 += factor * (scale.factor[3]*float32(int32(odd>>32)-byteOffset*scale.sum[3]) + scale.offset[3]*total)
	}
	return [packedRows]float32{r0, r1, r2, r3}
}

func HalfToFloat(half uint16) float32 {
	sign, exponent, fraction := uint32(half>>15)<<31, uint32(half>>10)&31, uint32(half)&1023
	switch exponent {
	case 0:
		value := float32(fraction) / (1 << 24)
		return math.Float32frombits(math.Float32bits(value) | sign)
	case 31:
		return math.Float32frombits(sign | 255<<23 | fraction<<13)
	}
	return math.Float32frombits(sign | (exponent+112)<<23 | fraction<<13)
}
