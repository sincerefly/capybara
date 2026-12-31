package compress

import (
	"bufio"
	"encoding/binary"
	"io"
	"os"
)

type layout int

const (
	ordinary layout = iota
	// JPEG with colors in separate scans: slimdeer 0.3.1 damages the picture and
	// reports success (https://github.com/heydeer/slimdeer/issues/16).
	separateScans
	// Grayscale PNG with a color profile: slimdeer 0.3.1 saves a palette, which
	// cannot have that profile (https://github.com/heydeer/slimdeer/issues/12).
	grayWithProfile
)

// readLayout finds the layouts that need care. Files it cannot read or parse
// are ordinary, and left for the program compressing them to report.
func readLayout(path string) layout {
	file, err := os.Open(path)
	if err != nil {
		return ordinary
	}
	defer func() { _ = file.Close() }()
	r := bufio.NewReader(file)
	if magic, _ := r.Peek(8); string(magic) == "\x89PNG\r\n\x1a\n" {
		if isGrayPNGWithProfile(r) {
			return grayWithProfile
		}
	} else if hasSeparateScans(r) {
		return separateScans
	}
	return ordinary
}

// hasSeparateScans reports whether the first scan of a sequential JPEG lacks
// some of the color components.
func hasSeparateScans(r *bufio.Reader) bool {
	if _, err := r.Discard(2); err != nil {
		return false
	}
	var components byte
	for {
		var header [4]byte // marker, length including itself
		if _, err := io.ReadFull(r, header[:1]); err != nil || header[0] != 0xff {
			return false
		}
		for header[1] = 0xff; header[1] == 0xff; { // any number of fill bytes
			marker, err := r.ReadByte()
			if err != nil {
				return false
			}
			header[1] = marker
		}
		if _, err := io.ReadFull(r, header[2:]); err != nil {
			return false
		}
		length := int(binary.BigEndian.Uint16(header[2:])) - 2
		switch header[1] {
		case 0xc0, 0xc1: // sequential frame
			frame, err := r.Peek(6)
			if err != nil {
				return false
			}
			components = frame[5]
		case 0xda: // scan
			inScan, err := r.ReadByte()
			return err == nil && inScan < components
		}
		if _, err := r.Discard(length); err != nil {
			return false
		}
	}
}

func isGrayPNGWithProfile(r *bufio.Reader) bool {
	if _, err := r.Discard(8); err != nil {
		return false
	}
	for {
		var header [8]byte // length, type
		if _, err := io.ReadFull(r, header[:]); err != nil {
			return false
		}
		switch string(header[4:]) {
		case "IHDR":
			ihdr, err := r.Peek(10)
			if err != nil || ihdr[9] != 0 && ihdr[9] != 4 { // gray, gray with alpha
				return false
			}
		case "iCCP":
			return true
		case "IDAT":
			return false
		}
		if _, err := r.Discard(int(binary.BigEndian.Uint32(header[:4])) + 4); err != nil { // and checksum
			return false
		}
	}
}
