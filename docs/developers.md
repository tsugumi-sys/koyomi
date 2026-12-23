# Developer guide

## Build locally

Run this command from the repository root with Go 1.26 or later installed.

```sh
go build -o koyomi .
```

## Run the checks

From the repository root, run the tests with the race detector and check the code with `go vet`.

```sh
go test -race ./...
go vet ./...
```

The tests use a temporary HTTP server on the loopback interface. They do not require a Google account.
