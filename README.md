# nurix

**NuriX** — XMPP in the neon rain.

A modern XMPP (Jabber) terminal client written in pure Go. Part of the [NuriNet](https://gitlab.com/nurinet) suite.

## Features (Phase 7)

- Bubble Tea TUI: roster (+ rooms), chat buffer, status bar
- VSCode-style Command Palette (`Ctrl+P`)
- XDG config under `~/.config/nurix/`
- Own presence (available/away/xa/dnd) + status text; unread roster badges
- 1:1 messaging with carbons, receipts, chat states, corrections, markers
- MUC join/leave, invites (send/receive), subjects; PEP bookmarks + auto-join
- MAM history + RSM “Fetch More History”; MUC MAM + self-ping
- MUC roster: single room entry, nick attribution, participant list
- Occupant IDs, Last Activity, Attention, PEP mood, PEP/vcard avatars
- Message styling (XEP-0393) and consistent nick colors (XEP-0392)
- Ad-hoc commands, local SQLite search
- **OMEMO 2** for 1:1 and non-anonymous MUC; **OX (OpenPGP)** secondary for 1:1
- Entity Capabilities (XEP-0115); Jingle call detection (status only)
- Keepalive ping + auto-reconnect backoff; software version + entity time

See [docs/xeps.md](docs/xeps.md) for the supported XEP list.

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

## License note

OMEMO uses `github.com/jim-ww/omemo-go` (GPL-3.0-or-later). Distributing nurix binaries that link this package requires GPL-compatible licensing for the combined work.
