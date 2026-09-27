# Agent notes — nurix

## Project

- **Binary:** `nurix` (display: NuriX)
- **Module:** `gitlab.com/nurinet/nurix`
- **Suite:** NuriNet — separate repos under https://gitlab.com/nurinet
- **Scope now:** Phase 5 (occupant IDs, last activity, attention, PEP avatars, Jingle detect, integration tests)

## Conventions

- Language: Go
- TUI: Charm Bubble Tea + Bubbles + Lip Gloss
- XMPP: mellium.im/xmpp
- Config: koanf + TOML, XDG paths (`~/.config/nurix/`)
- Logging: `log/slog` under XDG state
- Command Palette: `Ctrl+P` — every action registers in `internal/command`
- Default theme: `monokai-neon`

## Layout

```
cmd/nurix/          entrypoint
internal/app/       Bubble Tea models
internal/command/   Command Registry + Palette helpers
internal/config/    XDG + TOML loading
internal/ui/        themes, shared widgets
internal/xmpp/      session, handlers
internal/storage/   cache paths (stub)
themes/             built-in themes
docs/xeps.md        supported XEPs
```

## Shared libraries

Keep reusable helpers in `internal/` for now. Later extract to `gitlab.com/nurinet/nuri` and consume via Git submodule — do not extract in Phase 0.

## Naming

Follow the NuriNet naming bible (suite-level). Do not rename apps or invent alternate brand names.
