#!/usr/bin/env bash
# Prints the Homebrew formula of a published release, for sincerefly/homebrew-tap.
# Usage: formula.sh v0.7.0 > Formula/capybara.rb
set -euo pipefail

version=${1:?usage: formula.sh vMAJOR.MINOR.PATCH}
url="https://github.com/sincerefly/capybara/releases/download/$version"
sums=$(curl -fsSL --retry 3 "$url/SHA256SUMS")

# archive OS-ARCH prints the url and sha256 lines
archive() {
  local file="capybara-$1.tar.gz" sum
  sum=$(awk -v file="$file" '$2 == file { print $1 }' <<<"$sums")
  [[ $sum =~ ^[0-9a-f]{64}$ ]] || { echo "no checksum for $file" >&2; return 1; }
  printf '      url "%s/%s"\n      sha256 "%s"' "$url" "$file" "$sum"
}
darwin_arm64=$(archive darwin-arm64)
darwin_amd64=$(archive darwin-amd64)
linux_arm64=$(archive linux-arm64)
linux_amd64=$(archive linux-amd64)

cat <<FORMULA
class Capybara < Formula
  desc "Add borders to photos, and compress, convert, resize and rotate them"
  homepage "https://github.com/sincerefly/capybara"
  version "${version#v}"
  license "MIT"

  depends_on "exiftool"
  depends_on "heydeer/tap/slimdeer"
  depends_on "jpeg-turbo"
  depends_on "libheif"
  depends_on "librsvg"
  depends_on "oxipng"
  depends_on "webp"

  on_macos do
    on_arm do
$darwin_arm64
    end
    on_intel do
$darwin_amd64
    end
  end

  on_linux do
    on_arm do
$linux_arm64
    end
    on_intel do
$linux_amd64
    end
  end

  def install
    bin.install "capybara"
  end

  test do
    assert_match "capybara v#{version} ", shell_output("#{bin}/capybara version")
    (testpath/"input/a.svg").write <<~SVG
      <svg xmlns="http://www.w3.org/2000/svg" width="60" height="40"><rect width="30" height="40" fill="red"/></svg>
    SVG
    system bin/"capybara", "convert", "--to", "auto", "--width", "90"
    system bin/"capybara", "convert", "output/a.png", "--to", "avif", "-o", "avif"
    system bin/"capybara", "convert", "avif/a.avif", "--to", "jpeg", "-o", "jpeg"
    assert_path_exists testpath/"jpeg/a.jpg"
  end
end
FORMULA
