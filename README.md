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

A convenient tool for adding borders, watermarks to images, with possible future additions such as format conversion, image compression, and more.

**Note: The project is in its early development stage, so parameters and commands may be subject to change.**

### Usage

Download a binary from [Releases](https://github.com/sincerefly/capybara/releases), or build from source with Go 1.27+

```bash
$ git clone https://github.com/sincerefly/capybara
$ cd capybara
$ make build   # bin/capybara
```

Every style except `simple` reads photo metadata with [exiftool](https://exiftool.org/), which must be on your PATH.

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
  -i, --input string                    specify input folder (default "input")
  -o, --output string                   specify output folder (default "output")
  -w, --width int                       specify border width (default 100)
      --without-subtitle[=true|false]   without subtitle

Global Flags:
      --debug[=true|false]            enables detailed logging for debugging.
      --no-parallelism[=true|false]   disables parallel processing, without goroutine.
```

### Configuration

Any option can also be set by environment variable, e.g. `BORDER_CONTAINER_HEIGHT=200`, or in a `config.toml`
in the working directory, your home directory or `/etc/border`. Flags win over the environment, which wins over the file.

```toml
width = 200
color = "AliceBlue"
```

### Development

See [AGENTS.md](AGENTS.md) for the code layout, checks and release process.
