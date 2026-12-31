// Package exif reads the photo metadata shown by the styles, and copies it to
// saved photos. It requires the exiftool binary, see Check.
package exif

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/barasher/go-exiftool"

	"github.com/sincerefly/capybara/internal/tool"
)

// Info holds display-ready values. A tag missing from the photo is empty.
type Info struct {
	Make          string
	Model         string
	LensModel     string
	FocalLength35 string // e.g. "70 mm"
	Aperture      string
	ShutterSpeed  string
	ISO           string
	CreateDate    string // e.g. "2024:05:21 06:22:58"
}

// Result is the outcome for one photo.
type Result struct {
	Info Info
	Err  error
}

// tags lists what parse reads and, as exiftool calculates some of it, every tag
// that may go into those calculations. A missing one silently changes results.
var tags = []string{
	"Make", "Model", "LensModel", "FocalLengthIn35mmFormat", "FocalLength", "CreateDate",
	// Aperture
	"Aperture", "FNumber", "ApertureValue",
	// ShutterSpeed
	"ShutterSpeed", "ExposureTime", "ShutterSpeedValue", "BulbDuration",
	// ISO
	"ISO", "BaseISO", "CameraISO", "AutoISO",
	// ScaleFactor35efl
	"ScaleFactor35efl", "DigitalZoom", "ZoomSourceWidth", "ZoomTargetWidth", "SensorSize",
	"FocalPlaneDiagonal", "FocalPlaneXSize", "FocalPlaneYSize",
	"FocalPlaneResolutionUnit", "FocalPlaneXResolution", "FocalPlaneYResolution",
	"ExifImageWidth", "ExifImageHeight", "CanonImageWidth", "CanonImageHeight", "ImageWidth", "ImageHeight",
}

// Check returns an error explaining how to install exiftool if it is not on the PATH.
func Check() error {
	return tool.Tool{
		Name:    "exiftool",
		MacOS:   "brew install exiftool",
		Debian:  "sudo apt install libimage-exiftool-perl",
		Website: "https://exiftool.org/",
	}.Check()
}

// Read extracts the metadata of paths, in order.
//
// Tags not needed are ignored: photos retouched in Camera Raw can hold thousands,
// which take exiftool longer to handle than everything else. Versions before
// 12.43 do not know IgnoreTags and read everything.
func Read(paths []string) ([]Result, error) {
	et, err := exiftool.NewExiftool(
		exiftool.Api("IgnoreTags=all"),
		exiftool.Api("RequestTags="+strings.Join(tags, ",")),
	)
	if err != nil {
		return nil, fmt.Errorf("start exiftool: %w", err)
	}
	// Closing can fail, as exiftool may quit before go-exiftool has written its
	// last line. By then every photo has its result.
	defer func() { _ = et.Close() }()

	results := make([]Result, len(paths))
	for i, meta := range et.ExtractMetadata(paths...) {
		results[i] = Result{Info: parse(meta), Err: meta.Err}
	}
	return results, nil
}

func parse(meta exiftool.FileMetadata) Info {
	get := func(tag string) string {
		value, err := meta.GetString(tag)
		if err != nil {
			return ""
		}
		return value
	}
	info := Info{
		Make:          get("Make"),
		Model:         get("Model"),
		LensModel:     get("LensModel"),
		FocalLength35: get("FocalLengthIn35mmFormat"),
		Aperture:      get("Aperture"),
		ShutterSpeed:  get("ShutterSpeed"),
		ISO:           get("ISO"),
		CreateDate:    get("CreateDate"),
	}
	if strings.Contains(strings.ToUpper(info.Make), "NIKON") {
		fixNikon(&info, meta)
	}
	return info
}

// fixNikon shortens the maker name and derives the 35mm focal length, which
// some Nikon bodies omit, from the scale factor.
func fixNikon(info *Info, meta exiftool.FileMetadata) {
	if info.Make == "NIKON CORPORATION" {
		info.Make = "NIKON"
	}
	if info.FocalLength35 != "" {
		return
	}
	focalText, err := meta.GetString("FocalLength")
	if err != nil {
		return
	}
	number, _, _ := strings.Cut(focalText, " ")
	focal, err := strconv.ParseFloat(number, 64)
	if err != nil {
		return
	}
	if scale, err := meta.GetFloat("ScaleFactor35efl"); err == nil {
		info.FocalLength35 = strconv.Itoa(int(focal*scale)) + " mm"
	}
}

// Exposure formats the shooting parameters, e.g. "70mm f/4.0 1/800s ISO250".
func (i Info) Exposure() string {
	focal := strings.ReplaceAll(i.FocalLength35, " ", "")
	return fmt.Sprintf("%s f/%s %ss ISO%s", focal, i.Aperture, i.ShutterSpeed, i.ISO)
}

// Taken parses CreateDate.
func (i Info) Taken() (time.Time, error) {
	if i.CreateDate == "" {
		return time.Time{}, errors.New("photo has no CreateDate")
	}
	return time.Parse("2006:01:02 15:04:05", i.CreateDate)
}
