# nurix

**NuriX** — XMPP in the neon rain.

A modern XMPP (Jabber) terminal client written in pure Go. Part of the [NuriNet](https://gitlab.com/nurinet) suite.

## Features (Phase 0)

- Bubble Tea TUI: roster, chat buffer, status bar
- VSCode-style Command Palette (`Ctrl+P`)
- XDG config under `~/.config/nurix/`
- Connect, roster + presence, 1:1 messaging via [mellium](https://mellium.im/xmpp)

## Install / Build

See [BUILD.md](BUILD.md).

```bash
make build
./bin/nurix
```

## Configuration

Copy [configs/example.toml](configs/example.toml) to `~/.config/nurix/config.toml`.

Password is prompted at connect time, or set via `NURIX_PASSWORD`.

Shared NuriNet themes may live in `~/.config/nuri/themes/`.

## NuriNet conventions

- Go TUI + Command Palette
- XDG Base Directory layout
- Default theme: `monokai-neon`
- Suite docs: naming bible (suite-level)

## Module

```
gitlab.com/nurinet/nurix
```

## License

TBD
