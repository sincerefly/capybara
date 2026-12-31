package compress

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Format is an image file format.
type Format string

const (
	JPEG Format = "jpeg"
	PNG  Format = "png"
	WebP Format = "webp"
	AVIF Format = "avif"
	HEIC Format = "heic" // can only be read, as SVG
	SVG  Format = "svg"
)

// AutoName stands for Auto where a format is asked for.
const AutoName = "auto"

// ParseFormat returns the format to save called name.
func ParseFormat(name string) (Format, error) {
	switch f := Format(strings.ToLower(name)); f {
	case "jpg":
		return JPEG, nil
	case JPEG, PNG, WebP, AVIF:
		return f, nil
	}
	return "", fmt.Errorf("format must be jpeg, png, webp, avif or auto, got %q", name)
}

// Extension returns the usual file extension, with the dot.
func (f Format) Extension() string {
	if f == JPEG {
		return ".jpg"
	}
	return "." + string(f)
}

// FormatOf returns the format of a photo by its content, as phones and
// messengers often misname HEIC and WebP, or else by its name.
func FormatOf(path string) Format {
	if file, err := os.Open(path); err == nil {
		defer func() { _ = file.Close() }()
		start, _ := bufio.NewReader(file).Peek(12)
		if f := sniff(string(start)); f != "" {
			return f
		}
	}
	return FormatOfName(path)
}

// FormatOfName returns the format that the extension of path stands for.
func FormatOfName(path string) Format {
	switch extension := strings.ToLower(filepath.Ext(path)); extension {
	case ".jpg":
		return JPEG
	case ".heif":
		return HEIC
	case ".svgz":
		return SVG
	default:
		return Format(strings.TrimPrefix(extension, "."))
	}
}

func sniff(start string) Format {
	switch {
	case strings.HasPrefix(start, "\xff\xd8\xff"):
		return JPEG
	case strings.HasPrefix(start, pngSignature):
		return PNG
	case len(start) < 12:
		return ""
	case start[:4] == "RIFF" && start[8:] == "WEBP":
		return WebP
	case start[4:8] != "ftyp":
		return ""
	}
	switch start[8:] {
	case "avif", "avis":
		return AVIF
	case "heic", "heix", "hevc", "hevx", "heim", "heis", "mif1", "msf1":
		return HEIC
	}
	return ""
}
