package whisper

import (
	"bufio"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"strings"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/neural"
)

const (
	modelMagic     = 0x67676d6c
	quantVersion   = 1000
	typeFloat      = 0
	typeHalf       = 1
	typeQ5         = 7
	maxTensorItems = 1 << 28
	convWidth      = 3
	spectrumBins   = fftSize/2 + 1
)

var ErrModel = errors.New("unsupported speech model")

type shape struct {
	Vocab, AudioContext, AudioState, AudioHeads, AudioLayers int32
	TextContext, TextState, TextHeads, TextLayers            int32
	Mels, Type                                               int32
}

type norm struct{ weight, bias []float32 }

type linear struct {
	weight *neural.Packed
	bias   []float32
}

func (l linear) apply(dst, src []float32, threads int) {
	l.weight.Mul(dst, src, threads)
	if l.bias != nil {
		neural.AddEach(dst, l.bias)
	}
}

type attention struct {
	norm                    norm
	query, key, value, last linear
}

type layer struct {
	self, cross attention
	norm        norm
	up, down    linear
}

type conv struct{ weight, bias []float32 }

type Model struct {
	shape   shape
	filters []float32
	words   []string
	tokens  tokenSet

	audioPosition []float32
	first, second conv
	encoder       []layer
	encoderNorm   norm

	textPosition []float32
	embedding    *neural.Packed
	decoder      []layer
	decoderNorm  norm
}

type tensor struct {
	dims   [4]int
	floats []float32
	packed *neural.Packed
}

type modelReader struct {
	in  *bufio.Reader
	err error
}

func (r *modelReader) read(value any) {
	if r.err == nil {
		r.err = binary.Read(r.in, binary.LittleEndian, value)
	}
}

func (r *modelReader) number() int {
	var value int32
	r.read(&value)
	return int(value)
}

func (r *modelReader) bytes(size int) []byte {
	if r.err != nil {
		return nil
	}
	if size < 0 || size > maxTensorItems*4 {
		r.err = fmt.Errorf("%w: invalid size", ErrModel)
		return nil
	}
	data := make([]byte, size)
	_, r.err = io.ReadFull(r.in, data)
	return data
}

func Load(path string) (*Model, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	return read(file)
}

func read(source io.Reader) (*Model, error) {
	in := &modelReader{in: bufio.NewReaderSize(source, 1<<20)}
	if in.number() != modelMagic || in.err != nil {
		return nil, fmt.Errorf("%w: not a ggml file", ErrModel)
	}
	m := &Model{}
	in.read(&m.shape)
	if in.err != nil || !m.shape.valid() {
		return nil, fmt.Errorf("%w: unexpected layout", ErrModel)
	}
	mels, bins := in.number(), in.number()
	if mels != int(m.shape.Mels) || bins != spectrumBins {
		return nil, fmt.Errorf("%w: unexpected mel filters", ErrModel)
	}
	m.filters = make([]float32, mels*bins)
	in.read(m.filters)
	count := in.number()
	if in.err != nil || count <= 0 || count > int(m.shape.Vocab) {
		return nil, fmt.Errorf("%w: unexpected vocabulary", ErrModel)
	}
	m.words = make([]string, count)
	for i := range m.words {
		m.words[i] = string(in.bytes(in.number()))
	}
	if in.err != nil {
		return nil, in.err
	}
	m.tokens = newTokenSet(int(m.shape.Vocab), m.words)
	tensors, err := in.tensors()
	if err != nil {
		return nil, err
	}
	return m, m.assign(tensors)
}

func (s shape) valid() bool {
	return s.Vocab > multilingualVocab-1 && s.Vocab < 1<<17 && s.AudioState == s.TextState &&
		s.AudioState > 0 && s.AudioState <= 1280 && s.AudioState%neural.BlockSize == 0 &&
		s.AudioHeads > 0 && s.AudioState%s.AudioHeads == 0 && s.TextHeads > 0 && s.TextState%s.TextHeads == 0 &&
		s.AudioLayers > 0 && s.AudioLayers <= 32 && s.TextLayers > 0 && s.TextLayers <= 32 &&
		s.AudioContext == windowFrames/2 && s.TextContext == 448 && s.Mels > 0 && s.Mels <= 128 &&
		s.Type%quantVersion >= 0
}

func (r *modelReader) tensors() (map[string]tensor, error) {
	tensors := map[string]tensor{}
	for {
		if _, err := r.in.Peek(1); err == io.EOF {
			return tensors, r.err
		}
		count, length, kind := r.number(), r.number(), r.number()
		if r.err != nil || count < 1 || count > 4 || length < 1 || length > 256 {
			return nil, fmt.Errorf("%w: damaged file", ErrModel)
		}
		value := tensor{dims: [4]int{1, 1, 1, 1}}
		items := 1
		for i := range count {
			value.dims[i] = r.number()
			if value.dims[i] < 1 || value.dims[i] > maxTensorItems/items {
				return nil, fmt.Errorf("%w: damaged file", ErrModel)
			}
			items *= value.dims[i]
		}
		name := string(r.bytes(length))
		switch kind {
		case typeFloat:
			value.floats = make([]float32, items)
			for i, data := 0, r.bytes(items*4); len(data) >= 4; i, data = i+1, data[4:] {
				value.floats[i] = math.Float32frombits(binary.LittleEndian.Uint32(data))
			}
		case typeHalf:
			value.floats = make([]float32, items)
			for i, data := 0, r.bytes(items*2); len(data) >= 2; i, data = i+1, data[2:] {
				value.floats[i] = neural.HalfToFloat(binary.LittleEndian.Uint16(data))
			}
		case typeQ5:
			if count != 2 || value.dims[0]%neural.BlockSize != 0 {
				return nil, fmt.Errorf("%w: unexpected tensor %s", ErrModel, name)
			}
			if data := r.bytes(items / neural.BlockSize * neural.Q5Block); r.err == nil {
				value.packed = neural.PackQ5(data, value.dims[1], value.dims[0])
			}
		default:
			return nil, fmt.Errorf("%w: use a q5_1 file", ErrModel)
		}
		if r.err != nil {
			return nil, r.err
		}
		tensors[name] = value
	}
}

type tensorPicker struct {
	tensors map[string]tensor
	missing []string
}

func (p *tensorPicker) floats(name string, size int) []float32 {
	values := p.tensors[name].floats
	if len(values) != size {
		p.missing = append(p.missing, name)
	}
	return values
}

func (p *tensorPicker) packed(name string, rows, cols int) *neural.Packed {
	matrix := p.tensors[name].packed
	if matrix == nil || matrix.Rows != rows || matrix.Cols != cols {
		p.missing = append(p.missing, name)
	}
	return matrix
}

func (p *tensorPicker) norm(name string, size int) norm {
	return norm{p.floats(name+".weight", size), p.floats(name+".bias", size)}
}

func (p *tensorPicker) linear(name string, rows, cols int) linear {
	return linear{p.packed(name+".weight", rows, cols), p.floats(name+".bias", rows)}
}

func (p *tensorPicker) attention(name string, size int) attention {
	return attention{
		norm: p.norm(name+"_ln", size), query: p.linear(name+".query", size, size),
		key:   linear{weight: p.packed(name+".key.weight", size, size)},
		value: p.linear(name+".value", size, size), last: p.linear(name+".out", size, size),
	}
}

func (p *tensorPicker) layers(prefix string, count, size int, cross bool) []layer {
	layers := make([]layer, count)
	for i := range layers {
		name := fmt.Sprintf("%s.blocks.%d.", prefix, i)
		layers[i] = layer{
			self: p.attention(name+"attn", size), norm: p.norm(name+"mlp_ln", size),
			up: p.linear(name+"mlp.0", 4*size, size), down: p.linear(name+"mlp.2", size, 4*size),
		}
		if cross {
			layers[i].cross = p.attention(name+"cross_attn", size)
		}
	}
	return layers
}

func (m *Model) assign(tensors map[string]tensor) error {
	p := &tensorPicker{tensors: tensors}
	size, mels := int(m.shape.AudioState), int(m.shape.Mels)
	m.audioPosition = p.floats("encoder.positional_embedding", int(m.shape.AudioContext)*size)
	m.first = conv{p.floats("encoder.conv1.weight", convWidth*mels*size), p.floats("encoder.conv1.bias", size)}
	m.second = conv{p.floats("encoder.conv2.weight", convWidth*size*size), p.floats("encoder.conv2.bias", size)}
	m.encoder = p.layers("encoder", int(m.shape.AudioLayers), size, false)
	m.encoderNorm = p.norm("encoder.ln_post", size)
	m.textPosition = p.floats("decoder.positional_embedding", int(m.shape.TextContext)*size)
	m.embedding = p.packed("decoder.token_embedding.weight", int(m.shape.Vocab), size)
	m.decoder = p.layers("decoder", int(m.shape.TextLayers), size, true)
	m.decoderNorm = p.norm("decoder.ln", size)
	if len(p.missing) > 0 {
		return fmt.Errorf("%w: missing %s", ErrModel, strings.Join(p.missing[:min(3, len(p.missing))], ", "))
	}
	m.first, m.second = m.first.byFrame(mels), m.second.byFrame(size)
	return nil
}
