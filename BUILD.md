# Building nurix

## Requirements

- Go at the version in the `go` line of `go.mod`. `GOTOOLCHAIN=auto` fetches it. That line matches every NuriNet module; see [conventions.md](https://github.com/IMetZach/NuriMeta/blob/main/docs/conventions.md#go-version)
- A terminal that supports ANSI colors

## Build

```bash
make build          # writes bin/nurix
make run            # build and run
make test
make lint           # golangci-lint if present, else go vet
make tidy
```

## Manual

```bash
go build -o bin/nurix ./cmd/nurix
```

## Packaging (later)

Homebrew, Omarchy, Fedora, and Ubuntu packages will be published by a GitHub Actions workflow in this repository. See [packaging.md](https://github.com/IMetZach/NuriMeta/blob/main/docs/packaging.md). Not part of Phase 0.

## Development

Optional live reload with [air](https://github.com/air-verse/air):

```bash
air -c .air.toml   # if configured
```

Integration tests against Prosody are planned for Phase 1+.
