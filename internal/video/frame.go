package video

import (
	"image"
	"math"
	"unsafe"
)

type plane struct {
	bytes  []byte
	words  []uint16
	stride int
	left   int
	top    int
	width  int
	height int
}

type frame struct {
	luma, blue, red plane
	depth           int
	matrix          int
	fullRange       bool
}

const (
	matrixUnspecified = 2
	matrixBT2020      = 9
	matrixBT2020CL    = 10
	matrixBT709       = 1
)

func (f frame) image(size image.Point, rotation int) *image.RGBA {
	target := size
	if rotation%180 != 0 {
		target = image.Pt(size.Y, size.X)
	}
	luma := f.luma.resize(target, f.depth)
	blue, red := f.blue.resize(target, f.depth), f.red.resize(target, f.depth)
	kr, kb := f.coefficients()
	kg := 1 - kr - kb
	offset, scale, chroma := 16.0, 255.0/219, 255.0/224
	if f.fullRange {
		offset, scale, chroma = 0, 1, 1
	}
	out := image.NewRGBA(image.Rectangle{Max: size})
	for y := range target.Y {
		for x := range target.X {
			i := y*target.X + x
			l := (float64(luma[i]) - offset) * scale
			cb, cr := 0.0, 0.0
			if blue != nil && red != nil {
				cb, cr = (float64(blue[i])-128)*chroma, (float64(red[i])-128)*chroma
			}
			r := l + 2*(1-kr)*cr
			b := l + 2*(1-kb)*cb
			g := (l - kr*r - kb*b) / kg
			dx, dy := rotate(x, y, target, rotation)
			p := out.Pix[dy*out.Stride+dx*4:][:4]
			p[0], p[1], p[2], p[3] = clamp(r), clamp(g), clamp(b), 255
		}
	}
	return out
}

func (f frame) coefficients() (kr, kb float64) {
	switch f.matrix {
	case matrixBT709:
		return 0.2126, 0.0722
	case matrixBT2020, matrixBT2020CL:
		return 0.2627, 0.0593
	case 0, matrixUnspecified:
		if max(f.luma.width, f.luma.height) >= 1280 {
			return 0.2126, 0.0722
		}
	}
	return 0.299, 0.114
}

func rotate(x, y int, size image.Point, rotation int) (int, int) {
	switch rotation {
	case 90:
		return size.Y - 1 - y, x
	case 180:
		return size.X - 1 - x, size.Y - 1 - y
	case 270:
		return y, size.X - 1 - x
	}
	return x, y
}

func clamp(v float64) uint8 {
	return uint8(math.Round(min(max(v, 0), 255)))
}

func (p plane) resize(size image.Point, depth int) []float32 {
	if p.width <= 0 || p.height <= 0 || (p.bytes == nil && p.words == nil) {
		return nil
	}
	if p.words != nil {
		return average(p.words, p, size, 1/float32(int(1)<<(depth-8)))
	}
	return average(p.bytes, p, size, 1)
}

func average[T uint8 | uint16](data []T, p plane, size image.Point, scale float32) []float32 {
	out := make([]float32, size.X*size.Y)
	for y := range size.Y {
		top := y * p.height / size.Y
		bottom := max(top+1, (y+1)*p.height/size.Y)
		for x := range size.X {
			left := x * p.width / size.X
			right := max(left+1, (x+1)*p.width/size.X)
			var sum uint64
			for sy := top; sy < bottom; sy++ {
				start := (p.top+sy)*p.stride + p.left
				for _, v := range data[start+left : start+right] {
					sum += uint64(v)
				}
			}
			out[y*size.X+x] = float32(sum) / float32((bottom-top)*(right-left)) * scale
		}
	}
	return out
}

func packedPlane(data []byte, stride, width, height, depth int) plane {
	p := plane{width: width, height: height, stride: stride}
	if len(data) == 0 {
		return plane{}
	}
	if depth > 8 {
		p.words = unsafe.Slice((*uint16)(unsafe.Pointer(unsafe.SliceData(data))), len(data)/2)
		p.stride /= 2
		return p
	}
	p.bytes = data
	return p
}

func fit(width, height, edge int) image.Point {
	longest := max(width, height, 1)
	if longest <= edge {
		return image.Pt(max(width, 1), max(height, 1))
	}
	return image.Pt(max(1, width*edge/longest), max(1, height*edge/longest))
}
