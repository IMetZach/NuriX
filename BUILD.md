# Building nurix

## Requirements

- Go at the major.minor version in the `go` line of `go.mod` (for example `go 1.27`, never a patch). Install that toolchain locally; packaging and CI use `GOTOOLCHAIN=local` and must not download one. That line matches every NuriNet module; see [conventions.md](https://github.com/IMetZach/NuriMeta/blob/main/docs/conventions.md#go-version)
- A terminal that supports ANSI colors

## Build

```bash
make build          # writes bin/nurix
make run            # build and run
make test
make test-prosody   # integration test against a throwaway Prosody
make lint           # golangci-lint if present, else go vet
make tidy
```

## Manual

```bash
go build -o bin/nurix ./cmd/nurix
```

## Integration tests

`make test-prosody` starts a throwaway Prosody on localhost, logs in over TLS, joins and leaves a room, and stops the server. It needs `prosody` and `openssl` on `PATH` (`apt install prosody` on Debian). [test/integration/prosody.sh](test/integration/prosody.sh) keeps everything in a temporary directory and makes its own CA, which the test trusts through `SSL_CERT_FILE`.

```bash
make test-prosody
```

`make test-integration` runs the same test against a server you already have. It is skipped unless `NURIX_INTEGRATION=1`, with `NURIX_TEST_JID` and `NURIX_TEST_PASSWORD` set, and `NURIX_TEST_MUC` for the room check.

GitHub Actions runs the unit tests on Linux and macOS and this integration test against Prosody on every push and pull request (`.github/workflows/test.yml`). That workflow does not write `CHANGELOG.md`. Keep the changelog by hand; the running-log rules are in [AGENTS.md](AGENTS.md#changelog).

## Development

Optional live reload with [air](https://github.com/air-verse/air):

```bash
air -c .air.toml   # if configured
```
