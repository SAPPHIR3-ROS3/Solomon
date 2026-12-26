package video

import (
	"fmt"
	"io"
	"time"

	"github.com/gen2brain/gav1d/av1"
	"github.com/gen2brain/h264/avc"
	"github.com/gen2brain/h265/hevc"
	"github.com/gen2brain/vpx/vp8"
	"github.com/gen2brain/vpx/vp9"
)

const maxFramePixels = 7680 * 4320

type frameReader interface {
	seek(at time.Duration) error
	next() (frame, time.Duration, error)
}

func newFrameReader(src *source) (frameReader, error) {
	switch src.info.Codec {
	case codecH264:
		v, err := avc.NewVideo(src.video)
		if err != nil {
			return nil, err
		}
		v.Decoder.Threads = 1
		v.Decoder.SizeLimit = maxFramePixels
		return &h264Reader{video: v}, nil
	case codecHEVC:
		v, err := hevc.NewVideo(src.video)
		if err != nil {
			return nil, err
		}
		v.Decoder.Threads(1)
		v.Decoder.FrameThreads(1)
		v.Decoder.FrameSizeLimit(maxFramePixels)
		return &hevcReader{video: v}, nil
	case codecVP8:
		return &sampleReader{track: src.video, reset: newVP8}, nil
	case codecVP9:
		return &sampleReader{track: src.video, reset: newVP9}, nil
	case codecAV1:
		return &sampleReader{track: src.video, reset: newAV1}, nil
	}
	return nil, fmt.Errorf("%w codec", ErrUnsupported)
}

type h264Reader struct {
	video   *avc.Video
	current *avc.Picture
}

func (r *h264Reader) seek(at time.Duration) error { return r.video.Seek(at) }

func (r *h264Reader) next() (frame, time.Duration, error) {
	if r.current != nil {
		r.current.Release()
		r.current = nil
	}
	p, at, err := r.video.Next()
	if err != nil {
		return frame{}, 0, err
	}
	r.current = p
	f := frame{depth: p.BitDepth, matrix: int(p.Color.Matrix), fullRange: p.Color.FullRange}
	f.setCropped(cropped{
		width: p.Width, height: p.Height, chromaWidth: p.WidthC, chromaHeight: p.HeightC,
		left: p.CropX, top: p.CropY, cropWidth: p.CropW, cropHeight: p.CropH,
		stride: p.StrideY, chromaStride: p.StrideC,
		y: p.Y, cb: p.Cb, cr: p.Cr, y16: p.Y16, cb16: p.Cb16, cr16: p.Cr16,
	})
	return f, at, nil
}

type hevcReader struct {
	video   *hevc.Video
	current *hevc.Picture
}

func (r *hevcReader) seek(at time.Duration) error { return r.video.Seek(at) }

func (r *hevcReader) next() (frame, time.Duration, error) {
	if r.current != nil {
		r.current.Release()
		r.current = nil
	}
	p, at, err := r.video.Next()
	if err != nil {
		return frame{}, 0, err
	}
	r.current = p
	f := frame{depth: p.BitDepth, matrix: int(p.ColorMatrix), fullRange: p.FullRange}
	f.setCropped(cropped{
		width: p.Width, height: p.Height, chromaWidth: p.WidthC, chromaHeight: p.HeightC,
		left: p.CropX, top: p.CropY, cropWidth: p.CropW, cropHeight: p.CropH,
		stride: p.StrideY, chromaStride: p.StrideC,
		y: p.Y, cb: p.Cb, cr: p.Cr, y16: p.Y16, cb16: p.Cb16, cr16: p.Cr16,
	})
	return f, at, nil
}

type cropped struct {
	width, height, chromaWidth, chromaHeight int
	left, top, cropWidth, cropHeight         int
	stride, chromaStride                     int
	y, cb, cr                                []byte
	y16, cb16, cr16                          []uint16
}

func (f *frame) setCropped(c cropped) {
	f.luma = plane{bytes: c.y, words: c.y16, stride: c.stride, left: c.left, top: c.top, width: c.cropWidth, height: c.cropHeight}
	if c.chromaWidth <= 0 || c.chromaHeight <= 0 {
		return
	}
	sx, sy := max(1, c.width/c.chromaWidth), max(1, c.height/c.chromaHeight)
	chroma := plane{stride: c.chromaStride, left: c.left / sx, top: c.top / sy, width: c.cropWidth / sx, height: c.cropHeight / sy}
	f.blue, f.red = chroma, chroma
	f.blue.bytes, f.blue.words = c.cb, c.cb16
	f.red.bytes, f.red.words = c.cr, c.cr16
}

type sampleDecoder func(data []byte) (frame, bool, error)

type sampleReader struct {
	track  samples
	reset  func() sampleDecoder
	decode sampleDecoder
	index  int
	from   time.Duration
}

func (r *sampleReader) seek(at time.Duration) error {
	r.index, r.decode, r.from = 0, nil, at
	for i := range r.track.Len() {
		if when, key := r.track.SampleTime(i); key && when <= at {
			r.index = i
		}
	}
	return nil
}

func (r *sampleReader) next() (frame, time.Duration, error) {
	if r.decode == nil {
		r.decode = r.reset()
	}
	for r.index < r.track.Len() {
		i := r.index
		r.index++
		data, _, err := r.track.SampleData(i, nil)
		if err != nil {
			return frame{}, 0, err
		}
		if len(data) == 0 {
			continue
		}
		f, shown, err := r.decode(data)
		if err != nil {
			return frame{}, 0, err
		}
		if at, _ := r.track.SampleTime(i); shown && at >= r.from {
			return f, at, nil
		}
	}
	return frame{}, 0, io.EOF
}

func newVP8() sampleDecoder {
	d := &vp8.Decoder{Threads: 1, FrameSizeLimit: maxFramePixels}
	return func(data []byte) (frame, bool, error) {
		p, err := d.DecodeFrame(data)
		if err != nil || p == nil {
			return frame{}, false, err
		}
		return frame{
			depth: 8, matrix: 6,
			luma: plane{bytes: p.Y, stride: p.YStride, width: p.Width, height: p.Height},
			blue: plane{bytes: p.U, stride: p.UVStride, width: (p.Width + 1) / 2, height: (p.Height + 1) / 2},
			red:  plane{bytes: p.V, stride: p.UVStride, width: (p.Width + 1) / 2, height: (p.Height + 1) / 2},
		}, true, nil
	}
}

func newVP9() sampleDecoder {
	d := &vp9.Decoder{Threads: 1, FrameSizeLimit: maxFramePixels}
	var current *vp9.Picture
	return func(data []byte) (frame, bool, error) {
		if current != nil {
			current.Release()
			current = nil
		}
		if err := d.Send(data); err != nil {
			return frame{}, false, err
		}
		p, err := d.Receive()
		if err != nil || p == nil {
			return frame{}, false, err
		}
		current = p
		f := frame{depth: p.BitDepth, fullRange: p.FullRange, matrix: vp9Matrix(p.ColorSpace)}
		f.setLayout(p.Data, p.Stride, p.Width, p.Height, p.Layout)
		return f, true, nil
	}
}

func vp9Matrix(space int) int {
	switch space {
	case 1, 3:
		return 6
	case 2:
		return matrixBT709
	case 5:
		return matrixBT2020
	}
	return matrixUnspecified
}

func newAV1() sampleDecoder {
	d := &av1.Decoder{Threads: 1, FrameThreads: 1, FrameSizeLimit: maxFramePixels}
	var current []*av1.Picture
	return func(data []byte) (frame, bool, error) {
		for _, p := range current {
			p.Release()
		}
		current = nil
		pictures, err := d.DecodeOBUs(data)
		current = pictures
		if err != nil || len(pictures) == 0 {
			return frame{}, false, err
		}
		p := pictures[len(pictures)-1]
		f := frame{depth: p.BitDepth, fullRange: p.FullRange, matrix: p.MatrixCoeffs}
		f.setLayout(p.Data, p.Stride, p.Width, p.Height, av1Layout(p.Layout))
		return f, true, nil
	}
}

func av1Layout(layout int) int {
	return [...]int{400, 420, 422, 444}[layout&3]
}

func (f *frame) setLayout(data [3][]byte, stride [3]int, width, height, layout int) {
	f.luma = packedPlane(data[0], stride[0], width, height, f.depth)
	chromaWidth, chromaHeight := width, height
	switch layout {
	case 420:
		chromaWidth, chromaHeight = (width+1)/2, (height+1)/2
	case 422:
		chromaWidth = (width + 1) / 2
	case 440:
		chromaHeight = (height + 1) / 2
	case 444:
	default:
		return
	}
	f.blue = packedPlane(data[1], stride[1], chromaWidth, chromaHeight, f.depth)
	f.red = packedPlane(data[2], stride[2], chromaWidth, chromaHeight, f.depth)
}
