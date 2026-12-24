# Developer guide

## Build locally

Run this command from the repository root with Go 1.26 or later installed.

```sh
go build -o kym .
./kym --version
```

Local builds print `kym dev`. The release script embeds the supplied tag, so a package built for `v1.2.3` prints `kym v1.2.3`.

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

### Publish a release

From the repository root, run the following command after Go CI passes on `main`. Replace `v0.3.1` with a new version. GitHub creates the tag on the remote `main` branch and publishes the release with generated notes in one step.

```sh
gh release create v0.3.1 --target main --generate-notes
```

If you already pushed the tag, use `gh release create v0.3.1 --verify-tag --generate-notes` instead. This requires the tag to exist on GitHub.

To publish through the GitHub website, follow these steps.

1. Open [Draft a new release](https://github.com/tsugumi-sys/koyomi/releases/new) after Go CI passes on the target commit.
2. Choose or create a tag in the form `vMAJOR.MINOR.PATCH`, such as `v0.3.1`. For a new tag, select the branch or commit to release.
3. Enter a title and write or generate the release notes. Leave **Set as a pre-release** unchecked and leave the assets empty.
4. Click **Publish release**.

Both methods make the release public immediately. The [release workflow](../.github/workflows/release.yml) runs Go CI on the tagged commit, builds and verifies the packages, then attaches four `.tar.gz` archives for macOS and Linux on arm64 and amd64, `checksums.txt`, and `koyomi.rb`. It preserves the title and notes. Follow the [Release run](https://github.com/tsugumi-sys/koyomi/actions/workflows/release.yml) until it finishes.

Pushing a tag alone or saving a draft does not start the workflow. Pre-releases and tags outside the required format (including `v0.3.1-rc.1`) skip packaging and Homebrew updates.

If a job fails, use **Re-run failed jobs** on the same run. Uploads never overwrite existing assets. If an upload stopped partway through, remove only the incomplete set of generated files from the release before retrying. Keep the release and tag.

### Homebrew tap

The shared [tsugumi-sys/homebrew-tap](https://github.com/tsugumi-sys/homebrew-tap) repository hosts `Formula/koyomi.rb`. Before the first release, push the tap's initial commit to `main`.

For automatic updates, add `HOMEBREW_TAP_TOKEN` as an Actions secret in `tsugumi-sys/koyomi`. Use a fine-grained token limited to `tsugumi-sys/homebrew-tap` with **Contents** read and write access. After publishing a release, the `homebrew` job updates the formula on the tap's `main` branch only if the formula is missing or the release is newer.

Without that secret, the workflow still uploads the release assets. To update the tap manually, run the following commands in a clean `homebrew-tap` checkout. Replace `v0.1.0` with the published tag. Use the formula from the release so the checksums match the published archives.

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
