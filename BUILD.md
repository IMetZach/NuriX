# Building nurix

## Requirements

- Go 1.26+ (the `go` line in `go.mod`; `GOTOOLCHAIN=auto` fetches it)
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

RPM, .deb, and Homebrew packages will be published via GitLab CI under the [nurinet](https://gitlab.com/nurinet) group (macOS Brew + Omarchy Linux). Not part of Phase 0.

## Development

Optional live reload with [air](https://github.com/air-verse/air):

```bash
air -c .air.toml   # if configured
```

Integration tests against Prosody are planned for Phase 1+.
