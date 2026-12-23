// Package machosign gives a macOS executable an ad-hoc signature with the
// hardened runtime, like codesign --sign - --options runtime. codesign needs
// the developer tools to do that, which most Macs do not have.
package machosign

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"os"
)

const (
	magic64       = 0xfeedfacf
	headerSize    = 32
	executeType   = 2
	loadSegment64 = 0x19
	loadSignature = 0x1d
	signatureLoad = 16 // size of LC_CODE_SIGNATURE

	pageBits = 12
	pageSize = 1 << pageBits

	superBlobMagic     = 0xfade0cc0
	codeDirectoryMagic = 0xfade0c02
	// Version 0x20500 adds the runtime version to the code directory.
	codeDirectoryVersion = 0x20500
	codeDirectorySize    = 96
	flagAdhoc            = 0x2
	flagRuntime          = 0x10000
	hashSHA256           = 2
	mainBinary           = 1
	// runtimeVersion is macOS 10.14, the first with the hardened runtime.
	runtimeVersion = 10<<16 | 14<<8
)

var order = binary.LittleEndian

type segment struct {
	offset            int // of its load command
	vmAddress, vmSize uint64
	fileOffset        uint64
	fileSize          uint64
}

// Harden signs the 64-bit executable at path in place.
func Harden(path, identifier string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	signed, err := sign(data, identifier)
	if err != nil {
		return fmt.Errorf("sign %s: %w", path, err)
	}
	return os.WriteFile(path, signed, 0o755)
}

func sign(data []byte, identifier string) ([]byte, error) {
	if len(data) < headerSize || order.Uint32(data) != magic64 || order.Uint32(data[12:]) != executeType {
		return nil, errors.New("not a 64-bit macOS executable")
	}
	count, size := int(order.Uint32(data[16:])), int(order.Uint32(data[20:]))
	end := headerSize + size
	if end > len(data) {
		return nil, errors.New("damaged load commands")
	}
	var text, link *segment
	signature, firstSection := 0, uint64(len(data))
	for offset, index := headerSize, 0; index < count; index++ {
		if offset+8 > end {
			return nil, errors.New("damaged load commands")
		}
		command, length := order.Uint32(data[offset:]), int(order.Uint32(data[offset+4:]))
		if length < 8 || offset+length > end {
			return nil, errors.New("damaged load commands")
		}
		switch command {
		case loadSignature:
			if length != signatureLoad {
				return nil, errors.New("damaged signature command")
			}
			signature = offset
		case loadSegment64:
			if length < 72 {
				return nil, errors.New("damaged segment")
			}
			current := &segment{
				offset: offset, vmAddress: order.Uint64(data[offset+24:]), vmSize: order.Uint64(data[offset+32:]),
				fileOffset: order.Uint64(data[offset+40:]), fileSize: order.Uint64(data[offset+48:]),
			}
			switch string(bytes.TrimRight(data[offset+8:offset+24], "\x00")) {
			case "__TEXT":
				text = current
			case "__LINKEDIT":
				link = current
			}
			for section := offset + 72; section+80 <= offset+length; section += 80 {
				if start := uint64(order.Uint32(data[section+48:])); start != 0 && start < firstSection {
					firstSection = start
				}
			}
		}
		offset += length
	}
	if text == nil || link == nil || link.fileOffset+link.fileSize > uint64(len(data)) {
		return nil, errors.New("missing segments")
	}
	code := len(data)
	if signature != 0 {
		code = int(order.Uint32(data[signature+8:]))
		if code > len(data) || uint64(code) < link.fileOffset {
			return nil, errors.New("damaged signature command")
		}
	} else {
		if uint64(end+signatureLoad) > firstSection {
			return nil, errors.New("no room for the signature command")
		}
		signature = end
		order.PutUint32(data[16:], uint32(count+1))
		order.PutUint32(data[20:], uint32(size+signatureLoad))
	}
	output := append([]byte(nil), data[:code]...)
	for len(output)%16 != 0 {
		output = append(output, 0)
	}
	code = len(output)
	length := signatureSize(code, identifier)
	order.PutUint32(output[signature:], loadSignature)
	order.PutUint32(output[signature+4:], signatureLoad)
	order.PutUint32(output[signature+8:], uint32(code))
	order.PutUint32(output[signature+12:], uint32(length))
	// The signature is the end of __LINKEDIT.
	linkSize := uint64(code+length) - link.fileOffset
	order.PutUint64(output[link.offset+48:], linkSize)
	if mapped := (linkSize + 0x3fff) &^ 0x3fff; mapped > link.vmSize {
		order.PutUint64(output[link.offset+32:], mapped)
	}
	return append(output, buildSignature(output, identifier, text)...), nil
}

func signatureSize(code int, identifier string) int {
	pages := (code + pageSize - 1) / pageSize
	return 20 + codeDirectorySize + len(identifier) + 1 + pages*sha256.Size
}

// buildSignature returns an embedded signature with only a code directory.
func buildSignature(code []byte, identifier string, text *segment) []byte {
	pages := (len(code) + pageSize - 1) / pageSize
	hashes := codeDirectorySize + len(identifier) + 1
	length := hashes + pages*sha256.Size
	var out bytes.Buffer
	put := func(values ...any) {
		for _, value := range values {
			_ = binary.Write(&out, binary.BigEndian, value)
		}
	}
	put(uint32(superBlobMagic), uint32(20+length), uint32(1), uint32(0), uint32(20))
	put(uint32(codeDirectoryMagic), uint32(length), uint32(codeDirectoryVersion), uint32(flagAdhoc|flagRuntime))
	put(uint32(hashes), uint32(codeDirectorySize), uint32(0), uint32(pages), uint32(len(code)))
	put(uint8(sha256.Size), uint8(hashSHA256), uint8(0), uint8(pageBits), uint32(0))
	put(uint32(0), uint32(0), uint32(0), uint64(0))         // scatter, team, unused, 64-bit limit
	put(text.fileOffset, text.fileSize, uint64(mainBinary)) // executable segment
	put(uint32(runtimeVersion), uint32(0))                  // runtime, pre-encryption hashes
	out.WriteString(identifier)
	out.WriteByte(0)
	for start := 0; start < len(code); start += pageSize {
		sum := sha256.Sum256(code[start:min(start+pageSize, len(code))])
		out.Write(sum[:])
	}
	return out.Bytes()
}
