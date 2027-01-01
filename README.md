# Capybara

<p>
    <picture>
      <img src="docs/logo/capybara.png" width="180"  alt="capybara"/>
    </picture>
</p>

[![CI](https://github.com/sincerefly/capybara/actions/workflows/ci.yml/badge.svg)](https://github.com/sincerefly/capybara/actions/workflows/ci.yml)
[![Go Report Card](https://goreportcard.com/badge/github.com/sincerefly/capybara)](https://goreportcard.com/report/github.com/sincerefly/capybara)
<a href="https://opensource.org/licenses/MIT"><img src="https://img.shields.io/badge/license-MIT-_red.svg"></a>
<a href="https://github.com/sincerefly/capybara/issues"><img src="https://img.shields.io/badge/contributions-welcome-brightgreen.svg?style=flat"></a>
[![codecov](https://codecov.io/gh/sincerefly/capybara/graph/badge.svg?token=D8RGT9H0TU)](https://codecov.io/gh/sincerefly/capybara)
<img src="https://img.shields.io/github/repo-size/sincerefly/capybara?style=flat-square&color=328657" alt="Repo Size">

A command-line tool for photos: add borders and watermarks, compress, convert, resize, rotate, flip, join panoramas, and stack star trails.

**Note: The project is in its early development stage, so parameters and commands may be subject to change.**

### Usage

Install capybara and every tool it uses with [Homebrew](https://brew.sh/), on macOS or Linux:

```bash
$ brew install sincerefly/tap/capybara
```

Or download a binary from [Releases](https://github.com/sincerefly/capybara/releases), or build from source with Go 1.27+:

```bash
$ git clone https://github.com/sincerefly/capybara
$ cd capybara
$ make build   # bin/capybara
```

Then install [exiftool](https://exiftool.org/), which is always required, to read and keep photo metadata. Version 12.43 or
later is recommended, as older ones are slow on photos retouched in Camera Raw. Some commands below need more tools.

```bash
$ brew install exiftool                      # macOS
$ sudo apt install libimage-exiftool-perl    # Debian, Ubuntu
```

Photos in other color spaces, such as the Display P3 of iPhones, are converted to sRGB.

Saved photos keep the shooting information of the original, such as camera, lens and time.
**The location is removed** unless you pass `--keep-gps`. Camera and lens serial numbers are always removed.
Maker notes and XMP are never copied, as they may hold either.

### Quick Start

add border with default parameters

```bash
$ capybara style simple
```

using 'simple' style, with 100 border size, process 'input' folder images, save to 'output' folder

```bash
$ capybara style simple -w 100 -i input -o output
```

border color

```bash
# with html color names, case-insensitive
$ capybara style simple --color AliceBlue

# with hex
$ capybara style simple --color "#228B22"

# with rgb
$ capybara style simple --color "rgb(238, 130, 238)"

# with rgba
$ capybara style simple --color "rgba(238, 130, 238, 255)"
```

some photos instead of a folder, also for `compress`, `convert`, `resize`, `rotate` and `flip`

```bash
$ capybara style simple a.jpg b.jpg -o output
```

Results that exist in the output folder are skipped, so running a command again only handles new photos.
To save them again, for example with other options, add `--overwrite`. The output must be outside the input folder.

### Style Example

```bash
$ capybara style simple
$ capybara style text_bottom
$ capybara style melon
```

<table>
  <tr>
    <td>style: simple</td>
    <td>style: text_bottom</td>
    <td>style: melon</td>
  </tr>
  <tr>
    <td><img src="docs/image/style-simple.webp" width=270></td>
    <td><img src="docs/image/style-text_bottom.webp" width=270></td>
    <td><img src="docs/image/style-melon.webp" width=270></td>
  </tr>
</table>

```bash
$ capybara style pineapple
$ capybara style durian
```

<table>
  <tr>
    <td>style: pineapple</td>
  </tr>
  <tr>
    <td><img src="docs/image/style-pineapple.webp" width=270></td>
    <td><img src="docs/image/style-durian.webp" width=270></td>
  </tr>
</table>

### Presets

Add a border, resize and convert in one step, with the options kept under a name.

```bash
# list all presets
$ capybara preset

# melon border, fits into 2048x2048 pixels, JPEG or PNG: output/share
$ capybara preset share

# also small AVIF copies in full size: output/archive
$ capybara preset share archive -i input -o output

# options given here win
$ capybara preset share --style none --width 1600
```

Photos are compressed only once, so they look better than after `style`, `resize` and `convert` in turn, which each lose
some quality. The border is added first, so `width` and `height` are those of the final photo.

`share` and `archive` are built in. Add your own in `config.toml`, or replace them by using their name:

```toml
[preset.web]
style = "simple"        # or leave it out for no border
border-width = 60
color = "AliceBlue"
width = 2048
height = 2048
to = "auto"             # the default; or jpeg, png, webp, avif
quality = 80            # the default

[preset.web-small]
extends = "web"         # start from another preset, one level only
width = 1080
height = 1080
```

Presets take the options of `convert` and of their style, whose `width` is called `border-width` here. They read the same
formats as `convert`, including HEIC, and need the same tools. All styles but `simple` print shooting information;
`melon` and `pineapple` fail for photos without a shooting time.

### Star Trails

Stack photos taken from a fixed tripod into a single star trail photo. The brightest pixels win, compared by luminance.

```bash
# full trails
$ capybara startrail -i input -o startrail.jpg

# comet-like trails, fading to half brightness after 100 photos
$ capybara startrail -i input -o startrail.jpg --decay 0.993
```

`--decay` is the share of brightness an older star keeps at every new photo. To halve it after N photos, use `0.5^(1/N)`:
0.986 for 50 photos, 0.993 for 100, 0.998 for 300. The default, 1, never fades.

Photos are stacked by file name, `IMG_2` before `IMG_10`. If the camera counter wrapped from 9999 to 0001, use
`--sort time` to follow the shooting time instead. The order only matters when trails fade.

The result gets the shooting information of the first photo, except its exposure time.

All photos must have the same size, and the output must be outside the input folder. An existing output
file is only replaced with `--overwrite`.

### Panorama

Join overlapping photos into a panorama.

```bash
$ capybara panorama a.heic b.heic c.heic -o panorama.jpg

# look at a small version first, saved as panorama-preview.jpg
$ capybara panorama a.heic b.heic c.heic -o panorama.jpg --preview

# all photos in a folder, at most 8000 pixels wide
$ capybara panorama -i input -o panorama.avif --width 8000
```

Stand still, turn the camera, and let neighbors share about a third of the picture. Things close to you may not line up,
as the camera then sees them from different places, and moving people may show up twice. Photos are ordered by shooting
time, so take them one after the other. If one does not fit, capybara names it rather than leaving it out.

`--preview` takes about a quarter of the time. It aligns the photos in the same way, so it shows whether they fit and
what is cut off. It ignores the size and quality options, and replaces the last preview.

The result is cut to a rectangle. `--no-crop` keeps everything, with an uneven border that is transparent, or white in
JPEG. It is in sRGB, with the shooting information of the first photo.

This uses [OpenCV](https://opencv.org/), which [uv](https://docs.astral.sh/uv/) downloads the first time, and the tools
for `convert`:

```bash
$ brew install uv
```

### Compress

Make JPEG and PNG photos smaller, in the same format.

```bash
# looks almost the same, often less than half the size
$ capybara compress -i input -o output

# some photos
$ capybara compress a.png b.jpg --quality 90

# keeps every pixel, saves up to about 20%
$ capybara compress -i input -o output --lossless
```

`--quality` is the visual quality to keep, as a [SSIMULACRA2](https://github.com/cloudinary/ssimulacra2) score. The default,
80, suits sharing; 90 looks identical, and 70 or less suits web pages. Expect a few seconds per photo.
Compress originals rather than earlier results, as every pass without `--lossless` loses some quality.

Compression needs more tools:

```bash
$ brew install heydeer/tap/slimdeer    # default; for Linux see https://github.com/heydeer/slimdeer
$ brew install jpeg-turbo oxipng       # --lossless
```

slimdeer damages two rare kinds of photos, so the default needs the other tools for them: JPEGs with colors in separate
scans go through jpegtran first, and grayscale PNGs with a color profile are compressed without loss by oxipng.

A photo that cannot get smaller keeps its image data. Shooting information is handled as described above, and color
profiles are kept. Embedded previews and HDR gain maps are removed. The output must be outside the input folder.

### Convert

Save photos as JPEG, PNG, WebP or AVIF. HEIC, the format of iPhones, and SVG can be read too.

```bash
$ capybara convert -i input -o output --to jpeg
$ capybara convert -i input -o output --to avif --quality 90

# JPEG or PNG, whichever is smaller for each picture
$ capybara convert -i input -o output --to auto

# resize in the same step, see below; SVG is drawn at that size and stays sharp
$ capybara convert logo.svg --to png --width 1024
```

AVIF is the smallest and takes the longest, up to half a minute per photo. WebP opens in more programs, and JPEG
everywhere. PNG keeps every pixel, so photos get very large. `--quality` works as for `compress`; JPEG cannot always
reach it for screenshots and charts.

`auto` is for files that must open everywhere: it saves photos as JPEG, and usually charts, icons and screenshots as PNG
with fewer colors, by trying both. Transparent pictures become PNG. JPEG and PNG files that would hardly get smaller are
copied. If size matters most, use `avif`: it is nearly always the smallest, whatever the picture.

Photos that already have the format and size are copied. Transparent areas become white in JPEG. Only the first picture of
HEIC and AVIF files with several is saved, and animated WebP is not supported. Shooting information is handled as described above, color profiles are kept
or converted to sRGB, and HDR gain maps are removed.

```bash
$ brew install heydeer/tap/slimdeer    # to JPEG, WebP, AVIF and auto
$ brew install jpeg-turbo              # to JPEG and auto
$ brew install oxipng                  # to PNG
$ brew install libheif webp librsvg    # from HEIC and AVIF, from WebP, and from SVG
```

SVG text uses the fonts installed on your computer. Without a size, SVG gets the one it asks for, often that of a small icon.

### Resize

Make JPEG, PNG, WebP and AVIF photos smaller or larger, in the same format. Proportions are always kept.

```bash
# half the width and height
$ capybara resize --scale 50%

# fit into 2048x2048 pixels, for portrait and landscape photos alike
$ capybara resize --width 2048 --height 2048

# one side, for some photos
$ capybara resize a.jpg b.jpg --width 1600 -o output
```

Photos that already fit are copied, unless you pass `--enlarge`. `--scale` can enlarge up to `1000%`. JPEG, WebP and AVIF
are compressed again, to the `--quality` explained above, and need the same tools as `convert`.

### Rotate

Turn JPEG and PNG photos without loss. Angles are clockwise, starting from how viewers show the photo.

```bash
# all photos in the input folder
$ capybara rotate --by 90

# some photos, counterclockwise
$ capybara rotate a.jpg b.jpg --by -90 -o output

# only make photos upright that are marked as turned
$ capybara rotate --auto
```

The pixels are turned, so every program shows the result upright. Some JPEGs have a size that does not allow this without
loss. They are only marked as turned, which most viewers follow, and the log says so. JPEGs need jpegtran:
`brew install jpeg-turbo`. Convert HEIC, WebP and AVIF photos first.

### Flip

Mirror JPEG and PNG photos without loss, for example selfies saved the wrong way round.

```bash
# left and right, all photos in the input folder
$ capybara flip --horizontal

# top and bottom, some photos
$ capybara flip a.jpg b.jpg --vertical -o output
```

Directions are those you see, even for photos marked as turned. As with `rotate`, JPEGs need jpegtran, and some are only
marked as flipped because of their size. Fewer programs follow that mark than the one for turned photos.

### Help

Different styles support different parameters. Please refer to the documentation for details

You can use `subcommand --help` to view the default parameters.

```bash
$ capybara style text_bottom --help
Style: Footer text, with photo exif

Usage:
  capybara style text_bottom [flags]

Flags:
  -c, --color string                    specify border color (default "white")
      --container-height uint           bottom text container height (default 300)
  -h, --help[=true|false]               help for text_bottom
  -i, --input string                    specify input folder, or a single photo (default "input")
      --keep-gps[=true|false]           keep the location in the saved photo, removed by default
  -o, --output string                   specify output folder (default "output")
  -w, --width int                       specify border width (default 100)
      --without-subtitle[=true|false]   without subtitle

Global Flags:
      --debug[=true|false]            enables detailed logging for debugging.
      --no-parallelism[=true|false]   disables parallel processing, without goroutine.
```

### Configuration

Any option can also be set by environment variable, e.g. `CAPYBARA_CONTAINER_HEIGHT=200`, or in a `config.toml`
in the working directory, your home directory or `/etc/capybara`. Flags win over the environment, which wins over the file.

```toml
width = 200
color = "AliceBlue"

[startrail]
decay = 0.993
```

`startrail`, `panorama`, `compress`, `convert`, `resize`, `rotate` and `flip` read their options from their own table, or from variables such as `CAPYBARA_STARTRAIL_DECAY=0.993`.
`preset` reads [presets](#presets) from the file only.

### Development

See [AGENTS.md](AGENTS.md) for the code layout, checks and release process.
