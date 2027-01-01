# Working on capybara

## Layout

- `main.go`: signals and exit code only.
- `internal/cli`: cobra commands, generated from `style.All()`, plus `preset`, `startrail`, `panorama`, `compress`, `convert`, `resize`, `rotate` and `flip`; option precedence is flag > `CAPYBARA_*` env > `config.toml` > default.
- `internal/pipeline`: finds photos, reads exif, runs workers, saves. The only package that touches the user's files.
- `internal/style`: one file per style; pure `Photo` in, `image.Image` out.
- `internal/startrail`: star trail stacking; pure frames in, one image out.
- `internal/panorama`: joins photos with `stitch.py`, which `uv` runs with the pinned OpenCV.
- `internal/render`: canvas and text primitives shared by styles.
- `internal/exif`: exiftool wrapper and per-maker fixes.
- `internal/compress`: chooses the external programs to compress or convert a photo, and runs them.
- `internal/rotate`: turns and flips JPEG with jpegtran and PNG in Go, without loss.
- `internal/tool`: checks for and runs external programs.
- `internal/assets`: embedded fonts and logos.

To add a style, implement `style.Style` in a new file and list it in `style.All()`.
To add a camera logo, put the PNG in `internal/assets/logo` and its name in `assets.Logo`.

## Checks

`make lint test`. Tests need `exiftool`, `slimdeer`, `jpegtran`, `cjpeg`, `oxipng`, `heif-convert`, `dwebp`, `rsvg-convert` and `uv` on the PATH; CI installs them
with `.github/scripts/install-tools.sh`.

## Release

1. Set `VERSION` to an unused `vMAJOR.MINOR.PATCH`, and merge it to `main`.
2. CI runs; when it passes, it creates the tag and publishes the GitHub Release with binaries and `SHA256SUMS`.
3. Watch it: `gh run watch`, then `gh release view "$(cat VERSION)"`.
4. The same workflow then updates `sincerefly/homebrew-tap` with `.github/scripts/formula.sh`, using the deploy key in
   the secret `HOMEBREW_TAP_KEY`. If only that job fails, run it again: `gh run rerun --failed <run id>`.
   Tools the user installs are dependencies of the formula; add new ones to the script.

Pushes that leave `VERSION` unchanged never release. Pushing a `v*` tag on a
`main` commit, or `gh workflow run release.yml --ref main -f version=v0.1.1`,
also releases. Existing tags are never moved and releases never overwritten.
