package pipeline

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/kovidgoyal/imaging"

	"github.com/sincerefly/capybara/internal/compress"
	"github.com/sincerefly/capybara/internal/exif"
	"github.com/sincerefly/capybara/internal/panorama"
)

// maxDecoders bounds memory use: photos are decoded to full-size bitmaps.
const maxDecoders = 4

type PanoramaOptions struct {
	Inputs    []string      // folders or photos
	Output    string        // file
	NoCrop    bool          // keep the uneven border, transparent or, for JPEG, white
	Preview   bool          // only save a small JPEG beside Output, ignoring Size and Quality
	Size      compress.Size // of the result
	Quality   float64       // SSIMULACRA2 score to keep, 0 to 100, except for PNG
	KeepGPS   bool          // keep the location along with the other shooting information
	Overwrite bool          // replace Output if it exists
	Workers   int
}

// Panorama joins all photos of opts.Inputs, taken from one spot and
// overlapping, into the single photo opts.Output. It gets the shooting
// information of the first photo.
func Panorama(ctx context.Context, opts PanoramaOptions) error {
	to := compress.FormatOfName(opts.Output)
	if !slices.Contains([]compress.Format{compress.JPEG, compress.PNG, compress.WebP, compress.AVIF}, to) {
		return fmt.Errorf("output %q must be a file ending in .jpg, .png, .webp or .avif", opts.Output)
	}
	if err := errors.Join(checkQuality(opts.Quality), opts.Size.Check()); err != nil {
		return err
	}
	if err := errors.Join(exif.Check(), panorama.Check()); err != nil {
		return err
	}
	if opts.Preview {
		// Another name, so that the preview is not in the way of the result.
		opts.Output = strings.TrimSuffix(opts.Output, filepath.Ext(opts.Output)) + "-preview.jpg"
		opts.Overwrite = true
	}
	photos, err := panoramaPhotos(opts.Inputs, opts.Output)
	if err != nil {
		return err
	}
	if len(photos) < 2 {
		return fmt.Errorf("a panorama needs at least 2 photos, got %d", len(photos))
	}
	if !opts.Overwrite && exists(opts.Output) {
		return fmt.Errorf("output %q exists, use --overwrite to replace it", opts.Output)
	}

	dir, err := os.MkdirTemp("", "capybara-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	stitched := filepath.Join(dir, "panorama.png")
	save := compress.ChooseConversion(stitched, to)
	methods := []compress.Method{save}
	for _, p := range photos {
		methods = append(methods, compress.ChooseConversion(p, to)) // includes what decodes them
	}
	if err := compress.Check(methods); err != nil {
		return err
	}

	info, err := exif.Read(photos)
	if err != nil {
		return err
	}
	// Neighbors were usually taken one after the other, whatever the order given.
	if sorted, err := sortByTaken(photos, info); err != nil {
		slog.Debug("keeping the order given", "reason", err)
	} else if !slices.Equal(sorted, photos) {
		photos = sorted
		if info, err = exif.Read(photos); err != nil {
			return err
		}
	}
	slog.Info("stitching", "photos", len(photos), "first", photos[0], "last", photos[len(photos)-1], "note", "the first time, uv downloads OpenCV")

	request := panorama.Request{Crop: !opts.NoCrop, Preview: opts.Preview, Output: stitched}
	indexes := make([]int, len(photos))
	for i := range photos {
		indexes[i] = i
		request.Photos = append(request.Photos, filepath.Join(dir, strconv.Itoa(i)+".ppm"))
		request.Focals = append(request.Focals, focalLength(info[i].Info))
	}
	err = forEach(ctx, min(opts.Workers, maxDecoders), indexes, func(i int) error {
		if err := saveBitmap(ctx, photos[i], request.Photos[i]); err != nil {
			return fmt.Errorf("%s: %w", photos[i], err)
		}
		return nil
	})
	if err != nil {
		return err
	}
	if err := panorama.Stitch(ctx, request); err != nil {
		if missing, ok := errors.AsType[panorama.MissingError](err); ok {
			var names []string
			for _, i := range missing {
				names = append(names, photos[i])
			}
			return fmt.Errorf("found no reliable overlap of %s with the other photos; neighbors should share about a third of the picture, and be taken from the same spot", strings.Join(names, ", "))
		}
		return err
	}

	_, _, size, err := saveTo(photos[0], opts.Output, func(target string) (string, error) {
		var err error
		if opts.Preview {
			err = savePreview(stitched, target)
		} else {
			err = save.Run(ctx, stitched, target, compress.Options{Quality: opts.Quality, Size: opts.Size})
		}
		if errors.Is(err, compress.ErrUnchanged) {
			lossless := compress.Options{Lossless: true}
			err = compress.Choose(stitched, lossless).Run(ctx, stitched, target, lossless)
		}
		if err != nil {
			return "", err
		}
		return target, exif.Copy(photos[0], target, exif.CopyOptions{KeepGPS: opts.KeepGPS})
	})
	if err != nil {
		return err
	}
	slog.Info("saved", "path", opts.Output, "size", fmt.Sprintf("%d KB", (size+500)/1000))
	if opts.Preview {
		slog.Info("this is a small preview, run again without --preview for the full panorama")
	}
	return nil
}

// savePreview saves the PNG source as a JPEG, on white. It is much faster than
// searching for the smallest file of some quality.
func savePreview(source, target string) error {
	img, err := imaging.Open(source, imaging.Background(color.White))
	if err != nil {
		return err
	}
	return imaging.Save(img, target, imaging.JPEGQuality(90))
}

// panoramaPhotos lists the photos of inputs, folders by file name. Unlike other
// results, the output may be beside photos given one by one.
func panoramaPhotos(inputs []string, output string) ([]string, error) {
	allowed := slices.DeleteFunc(slices.Clone(convertExtensions), func(e string) bool { return strings.HasPrefix(e, ".svg") })
	out, outErr := os.Stat(output)
	var photos []string
	for _, input := range inputs {
		info, err := os.Stat(input)
		if err != nil {
			return nil, fmt.Errorf("load input: %w", err)
		}
		if !info.IsDir() {
			if !hasExtension(input, allowed) {
				return nil, fmt.Errorf("input %q must be a folder or a file ending in %s", input, strings.Join(allowed, ", "))
			}
			if outErr == nil && os.SameFile(info, out) {
				return nil, fmt.Errorf("output %q is one of the photos", output)
			}
			photos = append(photos, input)
			continue
		}
		// The next run would use the result as a photo.
		if inside, err := isInside(output, input); err != nil {
			return nil, err
		} else if inside {
			return nil, fmt.Errorf("output %q must be outside the input folder %q", output, input)
		}
		paths, err := find(input, allowed...)
		if err != nil {
			return nil, fmt.Errorf("load input: %w", err)
		}
		slices.SortFunc(paths, naturalCompare)
		for _, path := range paths {
			photos = append(photos, filepath.Join(input, path))
		}
	}
	return photos, nil
}

// focalLength returns the focal length for 35 mm film, or 0 if it is unknown.
func focalLength(info exif.Info) float64 {
	number, _, _ := strings.Cut(info.FocalLength35, " ")
	focal, err := strconv.ParseFloat(number, 64)
	if err != nil || focal < 0 {
		return 0
	}
	return focal
}

// saveBitmap saves a photo upright and in sRGB as a PPM file, which is fast.
func saveBitmap(ctx context.Context, source, target string) error {
	dir, err := os.MkdirTemp(filepath.Dir(target), "decoded-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	decoded, err := compress.Decode(ctx, source, dir)
	if err != nil {
		return err
	}
	img, err := open(decoded)
	if err != nil {
		return fmt.Errorf("open image: %w", err)
	}
	return writePPM(img, target)
}

func writePPM(img image.Image, target string) error {
	pixels := imaging.Clone(img)
	file, err := os.Create(target)
	if err != nil {
		return err
	}
	w := bufio.NewWriterSize(file, 1<<20)
	_, _ = fmt.Fprintf(w, "P6 %d %d 255\n", pixels.Rect.Dx(), pixels.Rect.Dy()) // Flush returns any error
	for i := 0; i < len(pixels.Pix); i += 4 {
		_, _ = w.Write(pixels.Pix[i : i+3])
	}
	return errors.Join(w.Flush(), file.Close())
}
