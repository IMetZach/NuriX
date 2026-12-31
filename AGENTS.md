# Agent notes — nurix

## Project

- **Binary:** `nurix` (display: NuriX)
- **Module:** `github.com/IMetZach/NuriX`
- **Suite:** NuriNet — https://github.com/IMetZach/NuriNet
- **Plan:** [plans/NuriX](https://github.com/IMetZach/NuriMeta/tree/main/plans/NuriX) in NuriMeta. This repository keeps no plan or phase files. Check a box there when a feature lands.
- **Scope now:** Phases 0–12 are in the client. Phases 8–12 are the [NuriMat parity plan](https://github.com/IMetZach/NuriMeta/blob/main/plans/NuriX/nurimat-parity-plan.md): NuriX's look, keys, and features follow NuriMat. When the two disagree about the UI, NuriMat wins. `cmd/nurix` starts the terminal UI; `--headless` serves stdio MCP.

## Conventions

- Go version: the `go` line in `go.mod` is major.minor only (never a patch) and the same in every NuriNet module (NuriX, LibNuri, NuriMat). Do not add a `toolchain` line. Never bump it in this repository alone. CI builds with `GOTOOLCHAIN=local`. The rule and the update procedure are in [conventions.md](https://github.com/IMetZach/NuriMeta/blob/main/docs/conventions.md#go-version)
- Language: Go
- TUI: Charm Bubble Tea + Bubbles + Lip Gloss
- XMPP: mellium.im/xmpp
- Config: koanf + TOML, XDG paths (`~/.config/nurix/`)
- State: SQLite at `~/.local/state/nurix/nurix.db`, mode `0600`. The XMPP client writes it; the view and the MCP server read it
- Logging: `log/slog` under XDG state
- Command Palette: `Ctrl+P` — the registry is `github.com/IMetZach/LibNuri/command`. This app registers its own commands.
- Default theme: `monokai-neon`
- Changelog: `CHANGELOG.md` is a running log. Update it in the same change that lands a notable difference. See [Changelog](#changelog).

## Layout

```
cmd/nurix/          entrypoint
internal/app/       Bubble Tea models
internal/command/   aliases the LibNuri palette registry; this app registers commands
internal/config/    XDG + TOML loading
internal/ui/        styles and shared widgets; the theme type and loader come from LibNuri
internal/xmpp/      session client; one feature per file (see naming bible §8)
internal/xmpp/omemo OMEMO crypto
internal/xmpp/ox    OX crypto
internal/mcp/       stdio MCP server
internal/storage/   XDG paths, lock, and SQLite
docs/xeps.md        supported XEPs
```

Feature files in `internal/xmpp` (`caps.go`, `muc.go`, `mam.go`, `presence.go`, `messages.go`, `replies.go`, `reactions.go`, `retract.go`, `membership.go`, `contacts.go`, `media.go`, `report.go`, `grab.go`, `save.go`, and the rest) are named for the capability they own. `parse.go` reads each whole `<message>` and `<presence>` before mellium's mux sees a copy; do not register per-child message handlers on the mux for content NuriX stores. Test against a local Prosody with `make test-prosody` ([test/integration/prosody.sh](test/integration/prosody.sh) and `testdata/prosody.cfg.lua`). CI runs it on every push and pull request. Library names are defined in the NuriNet naming bible, section 8. Do not add `phaseN` files.

## Shared libraries

Keep reusable helpers in `internal/` until a package moves to [LibNuri](https://github.com/IMetZach/LibNuri). Do not extract a package while adding a feature. LibNuri already holds the palette registry (`command`), the theme type and loader with the embedded `monokai-neon` palette (`theme`), and the XDG directory helpers (`xdg`). `make build` stamps `VERSION` into the binary with `-ldflags -X`; the binary falls back to reading the file.

## Changelog

`CHANGELOG.md` is the running log of notable changes. Keep it by hand. Do not generate it from the git log, and do not add a workflow that writes, replaces, or formats it. CI currently has only `.github/workflows/test.yml`, which reads the tree and does not touch this file.

- Follow [Keep a Changelog](https://keepachangelog.com/en/1.1.0/): `Unreleased` at the top, newest heading first, ISO 8601 dates, and compare links at the bottom.
- Group each heading with `Added`, `Changed`, `Deprecated`, `Removed`, `Fixed`, and `Security`. Leave out a type that has no entry.
- Versions are `YY.MM` or `YY.MM.P` from `VERSION`. Do not prefix `v`. This repository does not use Semantic Versioning.
- Put the notable difference in `Unreleased` in the same change. A docs-only or build-only change that a user or packager would notice belongs there too.
- A release moves those `Unreleased` bullets under a new version heading dated that day, updates `VERSION` in the same change, and rewrites the compare links. Do not tag unless asked.
- NuriX has no tags yet, so the compare links use commit SHAs. After a tag exists, switch the matching link to that tag and keep the range.
- History before this file existed is already recorded. Do not drop those headings.

## Naming

Follow the NuriNet naming bible (suite-level). Do not rename apps or invent alternate brand names.
