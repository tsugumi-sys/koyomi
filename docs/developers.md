# Developer guide

## Build locally

Run this command from the repository root with Go 1.26 or later installed.

```sh
go build -o kym .
```

## Run the checks

[Go CI](../.github/workflows/go.yml) runs on pull requests and pushes to `main`. To run the same checks locally, use these commands from the repository root.

```sh
gofmt -l .
go build ./...
go vet ./...
go test -race ./...
```

If `gofmt -l .` lists any files, run `gofmt -w .` before pushing.

The tests use a temporary HTTP server on the loopback interface. They do not require a Google account.

## Release

To preview a release locally, run the packaging script with a sample version. It writes files to `dist/v0.0.0/` without creating a Git tag or publishing anything.

```sh
bash scripts/package-release.sh v0.0.0
(cd dist/v0.0.0 && shasum -a 256 -c checksums.txt)
```

To publish, push a new `vMAJOR.MINOR.PATCH` tag on the commit you want to release. Replace `v0.1.0` with the release version.

```sh
git tag -a v0.1.0 -m "Release v0.1.0"
git push origin v0.1.0
```

The [release workflow](../.github/workflows/release.yml) runs Go CI first. If the checks pass, it creates a GitHub release with four `.tar.gz` archives for macOS and Linux on arm64 and amd64, `checksums.txt`, and a Homebrew formula named `koyomi.rb`. Tags with prerelease suffixes such as `v0.1.0-rc.1` skip this workflow.

### Homebrew tap

The shared [tsugumi-sys/homebrew-tap](https://github.com/tsugumi-sys/homebrew-tap) repository hosts `Formula/koyomi.rb`. Before the first release, push the tap's initial commit to `main`.

For automatic updates, add `HOMEBREW_TAP_TOKEN` as an Actions secret in `tsugumi-sys/koyomi`. Use a fine-grained token limited to `tsugumi-sys/homebrew-tap` with **Contents** read and write access. After publishing a release, the `homebrew` job updates the formula on the tap's `main` branch only if the formula is missing or the release is newer.

Without that secret, the workflow still publishes the release. To update the tap manually, run the following commands in a clean `homebrew-tap` checkout. Replace `v0.1.0` with the published tag. Use the formula from the release so the checksums match the published archives.

```sh
git pull --ff-only origin main
mkdir -p Formula
gh release download v0.1.0 --repo tsugumi-sys/koyomi --pattern koyomi.rb --dir Formula --clobber
git add -- Formula/koyomi.rb
git commit -m "Update koyomi to 0.1.0" -- Formula/koyomi.rb
git push origin main
```

Once the formula is on the tap's `main` branch, verify the installation.

```sh
brew install tsugumi-sys/tap/koyomi
brew test tsugumi-sys/tap/koyomi
kym --help
```
