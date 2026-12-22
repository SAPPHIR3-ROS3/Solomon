package imagegen

import "bytes"

// SoftwareAgent returns the generator named in the C2PA provenance of an
// encoded image, or empty when there is none.
func SoftwareAgent(data []byte) string {
	_, rest, found := bytes.Cut(data, []byte("\x6dsoftwareAgent"))
	if !found || len(rest) == 0 {
		return ""
	}
	if rest[0]>>5 == 5 {
		_, name, found := bytes.Cut(rest[:min(len(rest), 256)], []byte("\x64name"))
		if !found {
			return ""
		}
		rest = name
	}
	return cborText(rest)
}

func cborText(data []byte) string {
	if len(data) == 0 || data[0]>>5 != 3 {
		return ""
	}
	size, start := int(data[0]&0x1f), 1
	if size == 24 && len(data) > 1 {
		size, start = int(data[1]), 2
	} else if size >= 24 {
		return ""
	}
	if len(data) < start+size {
		return ""
	}
	return string(data[start : start+size])
}
