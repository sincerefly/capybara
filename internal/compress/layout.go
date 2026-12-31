package compress

import (
	"bufio"
	"encoding/binary"
	"io"
	"os"
)

const pngSignature = "\x89PNG\r\n\x1a\n"

type layout int

const (
	ordinary layout = iota
	// JPEG with colors in separate scans: slimdeer 0.3.1 damages the picture and
	// reports success (https://github.com/heydeer/slimdeer/issues/16).
	separateScans
	// Grayscale or CMYK JPEG: slimdeer 0.3.1 gives WebP and AVIF an invalid color
	// profile (https://github.com/heydeer/slimdeer/issues/15), or rejects it.
	notRGB
	// Grayscale PNG with a color profile: slimdeer 0.3.1 saves a palette, which
	// cannot have that profile (https://github.com/heydeer/slimdeer/issues/12).
	grayWithProfile
	// PNG with exif, which may say it is turned, or with cICP colors: slimdeer
	// 0.3.1 ignores both (https://github.com/heydeer/slimdeer/issues/11).
	unusualPNG
)

// readLayout finds the layouts that need care. Files it cannot read or parse
// are ordinary, and left for the program processing them to report.
func readLayout(path string) layout {
	file, err := os.Open(path)
	if err != nil {
		return ordinary
	}
	defer func() { _ = file.Close() }()
	r := bufio.NewReader(file)
	if magic, _ := r.Peek(8); string(magic) == pngSignature {
		return readPNGLayout(r)
	}
	return readJPEGLayout(r)
}

func readJPEGLayout(r *bufio.Reader) layout {
	if _, err := r.Discard(2); err != nil {
		return ordinary
	}
	var components byte
	var progressive bool
	for {
		var header [4]byte // marker, length including itself
		if _, err := io.ReadFull(r, header[:1]); err != nil || header[0] != 0xff {
			return ordinary
		}
		for header[1] = 0xff; header[1] == 0xff; { // any number of fill bytes
			marker, err := r.ReadByte()
			if err != nil {
				return ordinary
			}
			header[1] = marker
		}
		if _, err := io.ReadFull(r, header[2:]); err != nil {
			return ordinary
		}
		length := int(binary.BigEndian.Uint16(header[2:])) - 2
		switch header[1] {
		case 0xc0, 0xc1, 0xc2: // frame
			frame, err := r.Peek(6)
			if err != nil {
				return ordinary
			}
			components, progressive = frame[5], header[1] == 0xc2
		case 0xda: // first scan
			inScan, err := r.ReadByte()
			switch {
			case err != nil:
				return ordinary
			case !progressive && inScan < components:
				return separateScans
			case components != 3:
				return notRGB
			}
			return ordinary
		}
		if _, err := r.Discard(length); err != nil {
			return ordinary
		}
	}
}

func readPNGLayout(r *bufio.Reader) layout {
	if _, err := r.Discard(len(pngSignature)); err != nil {
		return ordinary
	}
	var gray, unusual bool
	for {
		var header [8]byte // length, type
		_, err := io.ReadFull(r, header[:])
		if err != nil || string(header[4:]) == "IEND" {
			break
		}
		switch string(header[4:]) {
		case "IHDR":
			ihdr, err := r.Peek(10)
			if err != nil {
				return ordinary
			}
			gray = ihdr[9] == 0 || ihdr[9] == 4 // without and with alpha
		case "iCCP":
			if gray {
				return grayWithProfile
			}
		case "eXIf", "cICP":
			unusual = true
		}
		if _, err := r.Discard(int(binary.BigEndian.Uint32(header[:4])) + 4); err != nil { // and checksum
			break
		}
	}
	if unusual {
		return unusualPNG
	}
	return ordinary
}
