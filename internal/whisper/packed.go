package whisper

import (
	"encoding/binary"
	"math"
	"unsafe"
)

const (
	blockSize      = 32
	packedRows     = 4
	laneSteps      = 8
	quantBlock     = 24
	byteOffset     = 128
	vectorTile     = 16
	parallelWork   = 1 << 18
	evenLanes      = 0x0000ffff0000ffff
	quantizedSteps = 127
)

type blockScale struct {
	factor [packedRows]float32
	offset [packedRows]float32
	sum    [packedRows]int32
}

type packedMatrix struct {
	rows, cols int
	words      []uint64
	bytes      []uint8
	scales     []blockScale
}

func packQ5(data []byte, rows, cols int) *packedMatrix {
	groups, blocks := (rows+packedRows-1)/packedRows, cols/blockSize
	m := &packedMatrix{rows: rows, cols: cols, scales: make([]blockScale, groups*blocks)}
	if vectors {
		m.bytes = make([]uint8, groups*cols*packedRows)
	} else {
		m.words = make([]uint64, groups*cols)
	}
	for row := range rows {
		group, lane := row/packedRows, row%packedRows
		for b := range blocks {
			block := data[(row*blocks+b)*quantBlock:][:quantBlock]
			scale := &m.scales[group*blocks+b]
			scale.factor[lane] = halfToFloat(binary.LittleEndian.Uint16(block))
			scale.offset[lane] = halfToFloat(binary.LittleEndian.Uint16(block[2:]))
			high := binary.LittleEndian.Uint32(block[4:])
			for i, value := range block[8:] {
				low := value&15 | uint8(high>>i&1)<<4
				top := value>>4 | uint8(high>>(i+blockSize/2)&1)<<4
				m.set(group, b*blockSize+i, lane, low)
				m.set(group, b*blockSize+i+blockSize/2, lane, top)
				scale.sum[lane] += int32(low) + int32(top)
			}
		}
	}
	return m
}

func (m *packedMatrix) at(group, col, lane int) int {
	return ((group*m.cols+col/blockSize*blockSize)*packedRows + lane*blockSize) + col%blockSize
}

func (m *packedMatrix) set(group, col, lane int, value uint8) {
	if m.bytes != nil {
		m.bytes[m.at(group, col, lane)] = value
		return
	}
	m.words[group*m.cols+col] |= uint64(value) << (16 * lane)
}

func (m *packedMatrix) get(group, col, lane int) uint8 {
	if m.bytes != nil {
		return m.bytes[m.at(group, col, lane)]
	}
	return uint8(m.words[group*m.cols+col] >> (16 * lane))
}

func (m *packedMatrix) row(dst []float32, row int) {
	group, lane := row/packedRows, row%packedRows
	blocks := m.cols / blockSize
	for b := range blocks {
		scale := &m.scales[group*blocks+b]
		for i := range blockSize {
			dst[b*blockSize+i] = float32(m.get(group, b*blockSize+i, lane))*scale.factor[lane] + scale.offset[lane]
		}
	}
}

type quantized struct {
	values []uint8
	scale  []float32
	sum    []float32
}

func (q *quantized) load(src []float32, signed bool) {
	blocks := len(src) / blockSize
	q.values = grow(q.values, len(src))
	q.scale, q.sum = grow(q.scale, blocks), grow(q.sum, blocks)
	for b := range blocks {
		in := (*[blockSize]float32)(src[b*blockSize:])
		out := (*[blockSize]uint8)(q.values[b*blockSize:])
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
		q.scale[b], q.sum[b] = scale, float32(sum-byteOffset*blockSize)
	}
}

func (m *packedMatrix) mul(dst, src []float32, threads int) {
	vectors := len(src) / m.cols
	groups, blocks := (m.rows+packedRows-1)/packedRows, m.cols/blockSize
	columns := quantizedPool.Get().(*quantized)
	defer quantizedPool.Put(columns)
	columns.load(src, m.bytes != nil)
	run := func(firstVector, lastVector, firstGroup, lastGroup int) {
		var sums [packedRows]float32
		for tile := firstVector; tile < lastVector; tile += vectorTile {
			for group := firstGroup; group < lastGroup; group++ {
				scales := m.scales[group*blocks:][:blocks]
				for v := tile; v < min(tile+vectorTile, lastVector); v++ {
					values, factors, totals := columns.values[v*m.cols:][:m.cols], columns.scale[v*blocks:][:blocks], columns.sum[v*blocks:][:blocks]
					if m.bytes != nil {
						bytes := m.bytes[group*m.cols*packedRows:][:m.cols*packedRows]
						dotBlocks(&bytes[0], &scales[0], (*int8)(unsafe.Pointer(&values[0])), &factors[0], &totals[0], blocks, &sums)
					} else {
						sums = dotPacked(m.words[group*m.cols:][:m.cols], scales, values, factors, totals)
					}
					copy(dst[v*m.rows+group*packedRows:(v+1)*m.rows], sums[:])
				}
			}
		}
	}
	if vectors*m.rows*m.cols < parallelWork {
		run(0, vectors, 0, groups)
		return
	}
	if vectors >= threads*2 {
		parallel(threads, vectors, func(first, last int) { run(first, last, 0, groups) })
		return
	}
	parallel(threads, groups, func(first, last int) { run(0, vectors, first, last) })
}

func dotPacked(words []uint64, scales []blockScale, values []uint8, factors, totals []float32) [packedRows]float32 {
	var r0, r1, r2, r3 float32
	factors, totals = factors[:len(scales)], totals[:len(scales)]
	for b := range scales {
		w := (*[blockSize]uint64)(words[b*blockSize:])
		v := (*[blockSize]uint8)(values[b*blockSize:])
		var even, odd uint64
		for i := 0; i <= blockSize-laneSteps; i += laneSteps {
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

func halfToFloat(half uint16) float32 {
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
