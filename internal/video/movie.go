package video

import (
	"encoding/binary"
	"io"
)

const maxMovieHeader = 64 << 20

func movieHeader(r io.ReaderAt, size int64) []byte {
	for offset := int64(0); offset+8 <= size; {
		var header [16]byte
		n, _ := r.ReadAt(header[:], offset)
		if n < 8 {
			return nil
		}
		length, body := int64(binary.BigEndian.Uint32(header[:4])), int64(8)
		switch length {
		case 0:
			length = size - offset
		case 1:
			if n < 16 {
				return nil
			}
			length, body = int64(binary.BigEndian.Uint64(header[8:16])), 16
		}
		if length < body || length > size-offset {
			return nil
		}
		if string(header[4:8]) == "moov" {
			if length > maxMovieHeader {
				return nil
			}
			movie := make([]byte, length-body)
			if _, err := r.ReadAt(movie, offset+body); err != nil && err != io.EOF {
				return nil
			}
			return movie
		}
		offset += length
	}
	return nil
}

func movieRotation(movie []byte, trackID uint32) int {
	rotation := 0
	eachBox(movie, func(kind string, track []byte) {
		if kind != "trak" {
			return
		}
		eachBox(track, func(kind string, header []byte) {
			if kind != "tkhd" || len(header) < 1 {
				return
			}
			id, matrix := 12, 40
			if header[0] == 1 {
				id, matrix = 20, 52
			}
			if len(header) < matrix+20 || binary.BigEndian.Uint32(header[id:]) != trackID {
				return
			}
			a := int32(binary.BigEndian.Uint32(header[matrix:]))
			b := int32(binary.BigEndian.Uint32(header[matrix+4:]))
			switch {
			case a == 0 && b > 0:
				rotation = 90
			case a < 0 && b == 0:
				rotation = 180
			case a == 0 && b < 0:
				rotation = 270
			}
		})
	})
	return rotation
}

func eachBox(data []byte, visit func(kind string, body []byte)) {
	for len(data) >= 8 {
		length := uint64(binary.BigEndian.Uint32(data))
		if length == 0 {
			length = uint64(len(data))
		}
		if length < 8 || length > uint64(len(data)) {
			return
		}
		visit(string(data[4:8]), data[8:length])
		data = data[length:]
	}
}

func childBox(data []byte, path ...string) []byte {
	for _, name := range path {
		var found []byte
		eachBox(data, func(kind string, body []byte) {
			if found == nil && kind == name {
				found = body
			}
		})
		data = found
	}
	return data
}

func quickTimeAudioConfig(movie []byte) []byte {
	const entryHeader, soundHeader = 8, 44
	var config []byte
	eachBox(movie, func(kind string, track []byte) {
		if kind != "trak" || config != nil {
			return
		}
		entries := childBox(track, "mdia", "minf", "stbl", "stsd")
		if len(entries) < entryHeader {
			return
		}
		if entry := childBox(entries[entryHeader:], "mp4a"); len(entry) > soundHeader {
			config = childBox(entry[soundHeader:], "wave", "esds")
		}
	})
	return config
}
