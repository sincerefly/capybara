// Command exifviewer prints every exif field of a photo.
//
//	bin/exifviewer input/nikon-z30.jpg
package main

import (
	"fmt"
	"maps"
	"os"
	"slices"

	"github.com/barasher/go-exiftool"
)

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "Usage: exifviewer input/photo.jpg")
		os.Exit(2)
	}
	if err := run(os.Args[1]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(path string) error {
	et, err := exiftool.NewExiftool()
	if err != nil {
		return err
	}
	defer func() { _ = et.Close() }()

	meta := et.ExtractMetadata(path)[0]
	if meta.Err != nil {
		return meta.Err
	}
	for _, field := range slices.Sorted(maps.Keys(meta.Fields)) {
		fmt.Printf("[%s] %v\n", field, meta.Fields[field])
	}
	return nil
}
