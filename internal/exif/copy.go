package exif

import (
	"image"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"

	"github.com/sincerefly/capybara/internal/tool"
)

// CopyOptions adapts copied metadata to the photo receiving it.
type CopyOptions struct {
	Size    image.Point // of the target photo, or zero to leave it out
	KeepGPS bool
	// Stacked drops the exposure time, as the target combines several photos.
	Stacked bool
}

// Copy copies the shooting information of the photo source to target, an
// upright sRGB photo rendered from it.
func Copy(source, target string, opts CopyOptions) error {
	args := append(shootingInformation(opts.KeepGPS),
		"--InteropIFD:all",                   // color space of the source
		"--SubjectArea", "--SubjectLocation", // pixel positions in the source
	)
	if opts.Stacked {
		args = append(args, "--ExposureTime", "--ShutterSpeedValue")
	}
	args = append(args, "-Orientation#=1", "-ColorSpace#=1")
	if opts.Size == (image.Point{}) {
		args = append(args, "--ExifImageWidth", "--ExifImageHeight")
	} else {
		args = append(args, "-ExifImageWidth="+strconv.Itoa(opts.Size.X), "-ExifImageHeight="+strconv.Itoa(opts.Size.Y))
	}
	return edit(source, target, args)
}

// Replace gives target, the photo source with its pixels encoded differently,
// the shooting information and color profile of source, and no other metadata.
func Replace(source, target string, keepGPS bool) error {
	args := append([]string{"-all="}, shootingInformation(keepGPS)...)
	return edit(source, target, append(args, "-ICC_Profile"))
}

// CopyUpright copies the shooting information of the photo source to target, an
// upright version of it that has a color profile if it needs one.
func CopyUpright(source, target string, keepGPS bool) error {
	return edit(source, target, append(shootingInformation(keepGPS),
		"--ExifImageWidth", "--ExifImageHeight", "--SubjectArea", "--SubjectLocation", // may be turned
		"-Orientation#=1",
	))
}

// CopyProfile copies the color profile of the photo source to target.
func CopyProfile(source, target string) error {
	return edit(source, target, []string{"-tagsFromFile", "-", "-ICC_Profile"})
}

// CopyAppearance copies the color profile and orientation of the photo source to target.
func CopyAppearance(source, target string) error {
	return edit(source, target, []string{"-tagsFromFile", "-", "-ICC_Profile", "-Orientation"})
}

// KeepProfileOnly removes all metadata of a photo but its color profile.
func KeepProfileOnly(path string) error {
	return edit(path, path, []string{"-all=", "--ICC_Profile:all"})
}

// TurnOptions says how a photo was turned.
type TurnOptions struct {
	KeepGPS     bool
	Orientation int  // left for viewers to apply, 1 for none
	Moved       bool // pixels are in other places
	Swapped     bool // width became height
}

// ReplaceTurned is like Replace for a target whose pixels were turned.
func ReplaceTurned(source, target string, opts TurnOptions) error {
	args := append([]string{"-all="}, shootingInformation(opts.KeepGPS)...)
	args = append(args, "-ICC_Profile")
	if opts.Moved {
		args = append(args, "--SubjectArea", "--SubjectLocation")
	}
	if opts.Swapped {
		args = append(args, "-ExifImageWidth<ExifImageHeight", "-ExifImageHeight<ExifImageWidth")
	}
	return edit(source, target, append(args, "-Orientation#="+strconv.Itoa(opts.Orientation)))
}

// shootingInformation returns the arguments that copy standard exif, without
// serial numbers, which would link photos to the same camera. Maker notes and
// XMP are not copied: they may hold serial numbers too, and the location in
// places keepGPS does not cover.
func shootingInformation(keepGPS bool) []string {
	args := []string{
		"-tagsFromFile", "-", // stdin, as % in a source path would start a format code, with no way to escape it
		"-EXIF:all",
		"--MakerNotes",
		"--SerialNumber", "--LensSerialNumber", "--CameraSerialNumber",
		"--IFD1:all", // thumbnail
	}
	if !keepGPS {
		args = append(args, "--GPS:all")
	}
	return args
}

// edit runs exiftool on target, with source as its input.
func edit(source, target string, args []string) error {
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
	cmd := exec.Command("exiftool", append([]string{"-q", "-m", "-overwrite_original"}, append(args, target)...)...)
	cmd.Stdin = input
	return tool.Run(cmd)
}
