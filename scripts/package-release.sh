#!/usr/bin/env bash
set -euo pipefail

if [[ $# != 1 || ! $1 =~ ^v[0-9]+\.[0-9]+\.[0-9]+$ ]]; then
  echo "Usage: bash scripts/package-release.sh v1.2.3" >&2
  exit 1
fi

tag=$1
version=${tag#v}
repo="https://github.com/${GITHUB_REPOSITORY:-tsugumi-sys/koyomi}"
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

cat > "$work/koyomi.rb" <<EOF
class Koyomi < Formula
  desc "Terminal calendar for Google Calendar"
  homepage "$repo"
  version "$version"
EOF

for os in darwin linux; do
  platform=linux
  if [[ $os == darwin ]]; then platform=macos; fi
  printf '\n  on_%s do\n' "$platform" >> "$work/koyomi.rb"

  for arch in arm64 amd64; do
    archive="koyomi_${version}_${os}_${arch}.tar.gz"
    CGO_ENABLED=0 GOOS=$os GOARCH=$arch go build -trimpath -ldflags="-s -w -X main.version=$tag" -o "$work/kym" .
    COPYFILE_DISABLE=1 tar -czf "$work/$archive" -C "$work" kym
    hash=$(shasum -a 256 "$work/$archive")
    hash=${hash%% *}
    printf '%s  %s\n' "$hash" "$archive" >> "$work/checksums.txt"

    cpu=arm
    if [[ $arch == amd64 ]]; then cpu=intel; fi
    cat >> "$work/koyomi.rb" <<EOF
    on_$cpu do
      url "$repo/releases/download/$tag/$archive"
      sha256 "$hash"
    end
EOF
  done
  echo '  end' >> "$work/koyomi.rb"
done

cat >> "$work/koyomi.rb" <<'EOF'

  def install
    bin.install "kym"
  end

  test do
    assert_equal "kym v#{version}", shell_output("#{bin}/kym --version").strip
    assert_match "kym auth google", shell_output("#{bin}/kym --help")
  end
end
EOF

out="dist/$tag"
mkdir -p "$out"
cp "$work"/*.tar.gz "$work/checksums.txt" "$work/koyomi.rb" "$out/"
