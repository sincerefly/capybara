#!/usr/bin/env bash
# Installs the programs capybara runs, on Ubuntu x86-64.
set -euo pipefail

sudo apt-get update
sudo apt-get install -y --no-install-recommends libimage-exiftool-perl libjpeg-turbo-progs webp librsvg2-bin \
  libheif-examples libheif-plugin-libde265 libheif-plugin-dav1d

# install_binary NAME URL SHA256
install_binary() {
  local dir
  dir=$(mktemp -d)
  curl -fsSL --retry 3 -o "$dir/archive.tar.gz" "$2"
  echo "$3  $dir/archive.tar.gz" | sha256sum --check
  tar -xzf "$dir/archive.tar.gz" -C "$dir"
  sudo install -m 755 "$(find "$dir" -type f -name "$1")" "/usr/local/bin/$1"
  "$1" --version
}

install_binary slimdeer \
  https://github.com/heydeer/homebrew-tap/releases/download/slimdeer-v0.3.1/slimdeer-0.3.1-x86_64-unknown-linux-gnu.tar.gz \
  5c1b8d0ba169cefa6b811711e1d86e688c5eb0d83f308855346e406ae2794d05
install_binary oxipng \
  https://github.com/oxipng/oxipng/releases/download/v10.2.1/oxipng-10.2.1-x86_64-unknown-linux-musl.tar.gz \
  1813750ef592c5350ca79c88f98b2c0876d05c826dc7156245256d4255c1ad17
install_binary uv \
  https://github.com/astral-sh/uv/releases/download/0.14.0/uv-x86_64-unknown-linux-gnu.tar.gz \
  5ef099434875a9c9178db4c6d058b829f9b0619aaf9258ee38dec848acc216b9
