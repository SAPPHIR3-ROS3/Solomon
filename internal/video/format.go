package video

import (
	"bytes"
	"os"
	"slices"
	"strings"
)

const (
	MIMEMP4       = "video/mp4"
	MIMEQuickTime = "video/quicktime"
	MIMEWebM      = "video/webm"
	MIMEMatroska  = "video/x-matroska"

	MaxBytes    = 64 << 20
	headerBytes = 64
)

var (
	ebmlMagic   = []byte("\x1a\x45\xdf\xa3")
	stillBrands = []string{"heic", "heix", "heim", "heis", "hevc", "hevx", "mif1", "msf1", "avif", "avis", "M4A ", "M4B ", "crx "}
)

func MIME(data []byte) (string, bool) {
	header := data[:min(len(data), headerBytes)]
	switch {
	case bytes.HasPrefix(header, ebmlMagic):
		if bytes.Contains(header, []byte("webm")) {
			return MIMEWebM, true
		}
		if bytes.Contains(header, []byte("matroska")) {
			return MIMEMatroska, true
		}
	case len(header) >= 12 && string(header[4:8]) == "ftyp":
		brand := string(header[8:12])
		if brand == "qt  " {
			return MIMEQuickTime, true
		}
		if !slices.Contains(stillBrands, brand) {
			return MIMEMP4, true
		}
	case len(header) >= 12 && slices.Contains([]string{"moov", "mdat", "wide"}, string(header[4:8])):
		return MIMEQuickTime, true
	}
	return "", false
}

func FileMIME(path string) (string, bool) {
	file, err := os.Open(strings.TrimSpace(path))
	if err != nil {
		return "", false
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return "", false
	}
	header := make([]byte, headerBytes)
	n, _ := file.ReadAt(header, 0)
	return MIME(header[:n])
}

func Extension(mime string) string {
	switch mime {
	case MIMEQuickTime:
		return ".mov"
	case MIMEWebM:
		return ".webm"
	case MIMEMatroska:
		return ".mkv"
	}
	return ".mp4"
}
