# Developer guide

## Build locally

Run this command from the repository root with Go 1.26 or later installed.

```sh
go build -o koyomi .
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
