# Agent notes — nurix

## Project

- **Binary:** `nurix` (display: NuriX)
- **Module:** `gitlab.com/nurinet/nurix`
- **Suite:** NuriNet — https://github.com/IMetZach/NuriNet
- **Plan:** [plans/NuriX](https://github.com/IMetZach/NuriMeta/tree/main/plans/NuriX) in NuriMeta. This repository keeps no plan or phase files. Check a box there when a feature lands.
- **Scope now:** Phases 0–7 are in the client. `cmd/nurix` starts the terminal UI.

## Conventions

- Language: Go
- TUI: Charm Bubble Tea + Bubbles + Lip Gloss
- XMPP: mellium.im/xmpp
- Config: koanf + TOML, XDG paths (`~/.config/nurix/`)
- Logging: `log/slog` under XDG state
- Command Palette: `Ctrl+P` — the registry is `github.com/IMetZach/LibNuri/command`. This app registers its own commands.
- Default theme: `monokai-neon`

## Layout

```
cmd/nurix/          entrypoint
internal/app/       Bubble Tea models
internal/command/   aliases the LibNuri palette registry; this app registers commands
internal/config/    XDG + TOML loading
internal/ui/        themes, shared widgets
internal/xmpp/      session client; one feature per file (see naming bible §8)
internal/xmpp/omemo OMEMO crypto
internal/xmpp/ox    OX crypto
internal/storage/   cache paths
themes/             built-in themes
docs/xeps.md        supported XEPs
```

Feature files in `internal/xmpp` (`caps.go`, `muc.go`, `mam.go`, `presence.go`, and the rest) are named for the capability they own. Library names are defined in the NuriNet naming bible, section 8. Do not add `phaseN` files.

## Shared libraries

Keep reusable helpers in `internal/` until a package moves to [LibNuri](https://github.com/IMetZach/LibNuri). Do not extract a package while adding a feature.

## Naming

Follow the NuriNet naming bible (suite-level). Do not rename apps or invent alternate brand names.
