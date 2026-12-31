package embedding

import (
	"bufio"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"os"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/neural"
)

const (
	ggufMagic     = "GGUF"
	ggufVersion   = 3
	ggufAlignment = 32
	maxText       = 1 << 20
	maxItems      = 1 << 28
	maxEntries    = 1 << 16

	typeFloat = 0
	typeQ8    = 8
	typeBrain = 30

	valueUint8   = 0
	valueInt8    = 1
	valueUint16  = 2
	valueInt16   = 3
	valueUint32  = 4
	valueInt32   = 5
	valueFloat32 = 6
	valueBool    = 7
	valueText    = 8
	valueArray   = 9
	valueUint64  = 10
	valueInt64   = 11
	valueFloat64 = 12
)

var ErrModel = errors.New("unsupported embedding model")

var valueSizes = map[uint32]int{
	valueUint8: 1, valueInt8: 1, valueUint16: 2, valueInt16: 2, valueUint32: 4, valueInt32: 4,
	valueFloat32: 4, valueBool: 1, valueUint64: 8, valueInt64: 8, valueFloat64: 8,
}

type tensor struct {
	rows, cols int
	kind       uint32
	offset     int64
}

type gguf struct {
	file    *os.File
	in      *bufio.Reader
	read    int64
	numbers map[string][]float64
	texts   map[string][]string
	tensors map[string]tensor
	err     error
}

func openGGUF(file *os.File) (*gguf, error) {
	g := &gguf{file: file, in: bufio.NewReaderSize(file, 1<<20), numbers: map[string][]float64{}, texts: map[string][]string{}, tensors: map[string]tensor{}}
	if string(g.bytes(4)) != ggufMagic || g.number(valueUint32) != ggufVersion {
		return nil, fmt.Errorf("%w: not a GGUF file", ErrModel)
	}
	tensors, pairs := g.count(maxEntries), g.count(maxEntries)
	for range pairs {
		g.value(g.text())
	}
	for range tensors {
		g.tensor()
	}
	if g.err != nil {
		return nil, fmt.Errorf("%w: %w", ErrModel, g.err)
	}
	base := (g.read + ggufAlignment - 1) / ggufAlignment * ggufAlignment
	for name, item := range g.tensors {
		item.offset += base
		g.tensors[name] = item
	}
	return g, nil
}

func (g *gguf) bytes(size int) []byte {
	data := make([]byte, size)
	if g.err == nil {
		_, g.err = io.ReadFull(g.in, data)
		g.read += int64(size)
	}
	return data
}

func (g *gguf) number(kind uint32) float64 {
	size, known := valueSizes[kind]
	if !known {
		g.fail("unknown value type")
		return 0
	}
	var data [8]byte
	copy(data[:], g.bytes(size))
	bits := binary.LittleEndian.Uint64(data[:])
	switch kind {
	case valueInt8:
		return float64(int8(bits))
	case valueInt16:
		return float64(int16(bits))
	case valueInt32:
		return float64(int32(bits))
	case valueInt64:
		return float64(int64(bits))
	case valueFloat32:
		return float64(math.Float32frombits(uint32(bits)))
	case valueFloat64:
		return math.Float64frombits(bits)
	}
	return float64(bits)
}

func (g *gguf) count(limit int) int {
	value := g.number(valueUint64)
	if value > float64(limit) {
		g.fail("damaged file")
	}
	if g.err != nil {
		return 0
	}
	return int(value)
}

func (g *gguf) text() string {
	return string(g.bytes(g.count(maxText)))
}

func (g *gguf) value(name string) {
	kind, count := uint32(g.number(valueUint32)), 1
	if kind == valueArray {
		kind = uint32(g.number(valueUint32))
		count = g.count(maxItems)
	}
	for range count {
		if g.err != nil {
			return
		}
		if kind == valueText {
			g.texts[name] = append(g.texts[name], g.text())
		} else {
			g.numbers[name] = append(g.numbers[name], g.number(kind))
		}
	}
}

func (g *gguf) tensor() {
	name, item := g.text(), tensor{rows: 1, cols: 1}
	for i := range min(4, int(g.number(valueUint32))) {
		size := g.count(maxItems)
		if i == 0 {
			item.cols = size
		} else {
			item.rows *= size
		}
	}
	item.kind = uint32(g.number(valueUint32))
	item.offset = int64(g.count(math.MaxInt64 / 2))
	g.tensors[name] = item
}

func (g *gguf) fail(reason string) {
	if g.err == nil {
		g.err = errors.New(reason)
	}
}

func (g *gguf) setting(name string) int {
	if values := g.numbers[name]; len(values) == 1 {
		return int(values[0])
	}
	g.fail("missing " + name)
	return 0
}

func (g *gguf) load(name string, rows, cols int, kinds ...uint32) (uint32, []byte) {
	item, found := g.tensors[name]
	if !found || item.rows != rows || item.cols != cols {
		g.fail("missing " + name)
	}
	for _, kind := range kinds {
		if g.err != nil || item.kind != kind {
			continue
		}
		size := rows * cols * 4
		switch kind {
		case typeBrain:
			size = rows * cols * 2
		case typeQ8:
			size = rows * cols / neural.BlockSize * neural.Q8Block
		}
		data := make([]byte, size)
		_, g.err = g.file.ReadAt(data, item.offset)
		return kind, data
	}
	g.fail("unexpected type of " + name)
	return 0, nil
}

func (g *gguf) floats(name string, rows, cols int) []float32 {
	kind, data := g.load(name, rows, cols, typeFloat, typeBrain)
	if g.err != nil {
		return nil
	}
	values := make([]float32, rows*cols)
	for i := range values {
		if kind == typeBrain {
			values[i] = math.Float32frombits(uint32(binary.LittleEndian.Uint16(data[2*i:])) << 16)
		} else {
			values[i] = math.Float32frombits(binary.LittleEndian.Uint32(data[4*i:]))
		}
	}
	return values
}

func (g *gguf) packed(name string, rows, cols int) *neural.Packed {
	_, data := g.load(name, rows, cols, typeQ8)
	if g.err != nil {
		return nil
	}
	return neural.PackQ8(data, rows, cols)
}
