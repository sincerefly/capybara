package exif

import (
	"bytes"
	"fmt"
	"image"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
)

// CopyOptions adapts copied metadata to the photo receiving it.
type CopyOptions struct {
	Size    image.Point // of the target photo
	KeepGPS bool
	// Stacked drops the exposure time, as the target combines several photos.
	Stacked bool
}

// Installed reports whether the exiftool binary is on the PATH.
func Installed() bool {
	_, err := exec.LookPath("exiftool")
	return err == nil
}

// Copy copies the shooting information of the photo source to target, an
// upright sRGB photo rendered from it. It requires the exiftool binary.
//
// Only standard exif is copied, without serial numbers, which would link photos
// to the same camera. Maker notes and XMP are not copied: they may hold serial
// numbers too, and the location in places KeepGPS does not cover.
func Copy(source, target string, opts CopyOptions) error {
	input, err := os.Open(source)
	if err != nil {
		return err
	}
	defer func() { _ = input.Close() }()
	// An absolute path cannot be mistaken for an option.
	target, err = filepath.Abs(target)
	if err != nil {
		return err
	}

	args := []string{
		"-q", "-m", "-overwrite_original",
		"-tagsFromFile", "-", // stdin, as % in a source path would start a format code, with no way to escape it
		"-EXIF:all",
		"--MakerNotes",
		"--SerialNumber", "--LensSerialNumber", "--CameraSerialNumber",
		"--IFD1:all",                         // thumbnail of the source
		"--InteropIFD:all",                   // color space of the source
		"--SubjectArea", "--SubjectLocation", // pixel positions in the source
	}
	if !opts.KeepGPS {
		args = append(args, "--GPS:all")
	}
	if opts.Stacked {
		args = append(args, "--ExposureTime", "--ShutterSpeedValue")
	}
	args = append(args,
		"-Orientation#=1", "-ColorSpace#=1",
		"-ExifImageWidth="+strconv.Itoa(opts.Size.X), "-ExifImageHeight="+strconv.Itoa(opts.Size.Y),
		target,
	)
	cmd := exec.Command("exiftool", args...)
	cmd.Stdin = input
	if output, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("exiftool: %w: %s", err, bytes.TrimSpace(output))
	}
	return nil
}
