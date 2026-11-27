# NuriX – XMPP/Jabber Terminal Client  
**Implementation Plan**

**Official Name:** `nurix` (display: NuriX)  
**Suite:** NuriNet  
**Naming Authority:** See `../naming-bible.md` (single source of truth)

**Goal:** A modern, feature-rich XMPP (Jabber) client written in pure Go that runs entirely in the terminal. Designed to live in TMUX sessions, share UI/config conventions with the rest of the NuriNet family (nurimat, nuriwire, soripulse), and support as many relevant XEPs as practical.

**Target users:** Power users who live in the terminal, want strong encryption, multi-device sync, MUC, history, and a VSCode-style Command Palette.

**Visual identity:** Monokai-inspired dark default with neon cyan/magenta cyberpunk accents (fully customizable themes).

---

## 1. Shared NuriNet Conventions

These must be consistent across every app in the suite (nurix, nurimat, nuriwire, soripulse):

- **Language:** Go (1.22+)
- **Command Palette:** Global keybinding (default `Ctrl+P` or `Ctrl+Shift+P`). Fuzzy-searchable list of all actions. Inspired by VSCode / Neovim.
- **Configuration Layout (XDG Base Directory):**
  - Shared ecosystem root (optional): `~/.config/nuri/`
  - Per-app: `~/.config/nurix/` (or `$XDG_CONFIG_HOME/nurix`)
  - Common structure:
    ```
    config.toml          # main settings (accounts, UI theme, keybindings)
    accounts/            # per-account files or one accounts.toml
    themes/              # theme files (can also load from ~/.config/nuri/themes/)
    cache/               # runtime cache (avatars, MAM, etc.) — usually under XDG_CACHE_HOME
    ```
  - Prefer a shared internal package (or future `nuri` common module) for config loading, theme handling, and command-palette helpers.
- **UI Configuration:** Standard theme system (colors, borders, status bar, roster layout). Themes loadable/switchable at runtime and shareable across the NuriNet suite. Default theme: `monokai-neon`.
- **Keybindings:** Configurable, with a standard help overlay (`?` or `Ctrl+/`).
- **Logging:** Structured logging (zerolog or slog) to file + optional TUI log pane.
- **TMUX awareness:** Optional integration (status line updates, session naming, etc.) but never required.
- **Packaging targets:** RPM, .deb, Homebrew.

See `naming-bible.md` for full naming, pronunciation, package names, and consistency rules.

---

## 2. Recommended Tech Stack

### Core
- **XMPP Library:** [`mellium.im/xmpp`](https://mellium.im/xmpp) (primary — modern, actively maintained, good XEP coverage, OMEMO ecosystem work).  
  Fallback / complementary: `github.com/xmppo/go-xmpp`.
- **TUI Framework:** [Charmbracelet Bubble Tea](https://github.com/charmbracelet/bubbletea) + [Bubbles](https://github.com/charmbracelet/bubbles) + [Lip Gloss](https://github.com/charmbracelet/lipgloss).  
  Excellent for custom layouts, command palettes, and composable models.  
  Alternative if you prefer widget-heavy: `github.com/rivo/tview`.
- **Config:** `github.com/spf13/viper` or `github.com/knadh/koanf` + TOML.
- **Fuzzy Search (Command Palette):** `github.com/sahilm/fuzzy` or `github.com/charmbracelet/bubbles/list` with filtering.
- **Encryption:**
  - OMEMO: Explore `mellium.im/omemo` and related crypto packages.
  - OpenPGP / OX: `golang.org/x/crypto/openpgp` + XEP-0373/0374 handling.
- **HTTP File Upload helpers:** Standard `net/http` + XEP-0363.
- **Other useful:** `github.com/charmbracelet/huh` (forms), `github.com/muesli/termenv` (colors).

### Development
- Go modules
- `golangci-lint`
- Optional: `air` for live reload during TUI development
- Testing: table-driven tests + integration tests against a local Prosody/ejabberd

---

## 3. High-Level Architecture

```
┌─────────────────────────────────────────────────────────────┐
│                        TUI Layer (Bubble Tea)               │
│  ┌─────────────┐  ┌──────────────┐  ┌─────────────────────┐ │
│  │ Roster View │  │ Chat Buffer  │  │ Command Palette     │ │
│  │ + Presence  │  │ + Input      │  │ (global Ctrl+P)     │ │
│  └─────────────┘  └──────────────┘  └─────────────────────┘ │
│  ┌─────────────────────────────────────────────────────────┐ │
│  │ Status Bar / Notifications / Encryption Indicators      │ │
│  └─────────────────────────────────────────────────────────┘ │
└────────────────────────────┬────────────────────────────────┘
                             │ messages / events
┌────────────────────────────▼────────────────────────────────┐
│                     Application Core                        │
│  - Session Manager                                          │
│  - Account Manager                                          │
│  - Command Registry (feeds the Palette)                     │
│  - Feature Flags / XEP Capability Tracker                   │
└────────────────────────────┬────────────────────────────────┘
                             │
┌────────────────────────────▼────────────────────────────────┐
│                     XMPP Layer (mellium)                    │
│  - Connection / Stream Management (XEP-0198)                │
│  - Roster, Presence, IQ handlers                            │
│  - MUC, MAM, Carbons, PubSub, HTTP Upload, etc.             │
│  - Encryption modules (OMEMO / OX / PGP)                    │
└─────────────────────────────────────────────────────────────┘
```

**Key design principles:**
- Everything that can be an action goes into the Command Registry → appears in the Palette.
- XEP support is modular (feature packages that register themselves).
- UI is reactive to XMPP events (presence changes, new messages, chat states, etc.).

---

## 4. XEP Support Roadmap (Prioritized)

Focus on **Final / Stable / Active** status where possible. OMEMO is Experimental but essential.

### Phase 0 – Foundation (MVP)
- Core XMPP (RFC 6120 / 6121)
- Service Discovery (XEP-0030)
- Entity Capabilities (XEP-0115)
- XMPP Ping (XEP-0199)
- Stream Management (XEP-0198)
- Delayed Delivery (XEP-0203)
- Basic 1:1 messaging + roster + presence
- In-Band Registration (XEP-0077) – optional
- Data Forms (XEP-0004) – for future config/registration
- Basic Command Palette skeleton

### Phase 1 – Solid IM Experience
- Multi-User Chat (XEP-0045) + Direct MUC Invitations (XEP-0249)
- Message Carbons (XEP-0280)
- Message Delivery Receipts (XEP-0184)
- Chat State Notifications (XEP-0085)
- Message Archive Management (XEP-0313) – at least 1:1
- HTTP File Upload (XEP-0363) – show URL + optional download
- Blocking Command (XEP-0191)
- Last Message Correction (XEP-0308)
- Displayed Markers (XEP-0333)
- The /me Command (XEP-0245)
- Message Styling (XEP-0393) – render bold/italic etc. in TUI
- Consistent Color Generation (XEP-0392) – for nicks
- Bookmarks (prefer XEP-0402 PEP Native Bookmarks; fallback XEP-0048)
- Private XML Storage / PubSub private data (XEP-0049 / XEP-0223)

### Phase 2 – Polish & Modern Features
- Ad-Hoc Commands (XEP-0050) – integrate into Command Palette
- User Avatar (XEP-0084) – download + optional ASCII/external view
- vcard-temp (XEP-0054)
- Last Activity (XEP-0012) + presence variants
- MUC Self-Ping (XEP-0410)
- Occupant IDs (XEP-0421)
- Result Set Management (XEP-0059)
- Software Version (XEP-0092)
- Entity Time (XEP-0202)

### Phase 3 – Encryption (Highest Impact)
- OMEMO (XEP-0384) – priority (1:1 + MUC where possible)
- OpenPGP for XMPP / OX (XEP-0373 + XEP-0374)
- Legacy OpenPGP (XEP-0027) for compatibility
- Trust management UI (fingerprints, BTBV/TOFU style)

### Later / Optional
- In-Band Bytestreams / SOCKS5 (XEP-0047 / XEP-0065)
- Attention (XEP-0224)
- Mood / Activity / Location as text
- Jingle detection only (no full A/V UI)
- Advanced MAM for MUC, more PubSub use cases

**Compliance Target:** Aim for XMPP Compliance Suites (IM Core fully, then as much Advanced as TUI allows). Reference XEP-0479 and Profanity’s supported list.

---

## 5. Suggested Directory Structure

```
nurix/                              # Repository / module root
├── cmd/
│   └── nurix/
│       └── main.go
├── internal/
│   ├── app/                        # Bubble Tea models, views, update
│   ├── command/                    # Command Registry + Palette
│   ├── config/                     # Config loading (designed for reuse across NuriNet)
│   ├── ui/                         # Themes, common widgets, status bar
│   ├── xmpp/                       # Session client; one feature per file
│   │   ├── client.go               # connection, roster, carbons, chat, upload, block
│   │   ├── omemo/                  # OMEMO crypto (own types)
│   │   ├── ox/                     # OX crypto (own types)
│   │   ├── omemo_wire.go           # OMEMO client wiring, including MUC
│   │   ├── ox_wire.go              # OX client wiring
│   │   ├── muc.go mam.go caps.go   # and the other feature files
│   │   └── ...                     # see naming-bible.md §8
│   └── storage/                    # Local cache, bookmarks, etc.
├── pkg/                            # Reusable public packages later (optional)
├── themes/                         # Built-in themes (monokai-neon, etc.)
├── configs/                        # Example configs
├── docs/
│   └── xeps.md                     # Living list of supported XEPs
├── go.mod
├── go.sum
├── Makefile
├── README.md
├── BUILD.md
└── AGENTS.md                       # Or reference the suite-wide one
```

Library names live in `naming-bible.md` section 8. The phases in section 6 are a delivery checklist. They are not directories or file names.

---

## 6. Implementation Phases (Cursor / Grok-Agent Friendly Checklist)

### Phase 0 – Skeleton (1–2 days)
- [ ] Initialize Go module as `nurix`
- [ ] Basic Bubble Tea app with roster pane + chat pane + status bar
- [ ] Command Palette (Ctrl+P) with a few dummy commands
- [ ] Config loading (TOML, XDG paths: `~/.config/nurix/` + optional shared `~/.config/nuri/`)
- [ ] Theme system stub (default `monokai-neon`)
- [ ] Connect to a test XMPP server (Prosody recommended) with basic auth
- [ ] Send/receive plain messages
- [ ] Basic roster + presence

### Phase 1 – Core Messaging
- [ ] Stream Management
- [ ] Message Carbons
- [ ] Chat states + receipts
- [ ] MUC join/leave, basic room UI
- [ ] HTTP File Upload (send + display links)
- [ ] MAM history fetch (lazy)
- [ ] Blocking
- [ ] Message correction + markers
- [ ] Expand Command Palette with real actions

### Phase 2 – Polish
- [x] Bookmarks + auto-join
- [x] Ad-Hoc Commands integration
- [x] Avatars (download)
- [x] Message styling rendering
- [x] Consistent nick colors
- [x] Better error handling + reconnect UX
- [x] Local message storage / search

### Phase 3 – Encryption
- [x] OMEMO integration (start with 1:1)
- [x] Trust UI in Command Palette / dedicated view
- [x] OX / PGP as secondary options

### Phase 4 – Crypto completion & compliance
- [x] OMEMO MUC (non-anonymous rooms)
- [x] Entity Capabilities (XEP-0115)
- [x] MUC MAM history
- [x] MUC Self-Ping (XEP-0410)

### Phase 5 – Modern extras & quality
- [x] Occupant IDs (XEP-0421)
- [x] Last Activity (XEP-0012)
- [x] Attention (XEP-0224)
- [x] PEP User Avatar (XEP-0084) + vcard fallback
- [x] Jingle session-initiate detection (no A/V)
- [x] Prosody integration smoke test harness (`make test-integration`)

### Phase 6 – MUC UX fixes (backlog)
- [x] **Duplicate room in roster** — `rosterSnapshotLocked` appends both `c.roster[room]` and every `c.rooms` entry; `JoinRoom` writes both maps. Fix: emit rooms only from `c.rooms` (or mark roster entries and skip duplicates).
- [x] **MUC chat shows numerical ID instead of nick** — Investigate attribution: ensure groupchat lines use `From` resource (MUC nick), not occupant-id / bare JID / device id; cover live, carbons, and MAM paths; add a regression test with nick + occupant-id present.
- [x] **No in-room participant list** — Occupants are tracked (`occupants` / `occupantIDs`) but never rendered. When active chat is a room, show a participant list (roster subsection or side pane): nick, presence, optional real JID when non-anonymous.

### Phase 7 – Daily-driver UX
- [x] Own presence / status (available, away, xa, dnd + status text)
- [x] MAM RSM pagination (Fetch More History)
- [x] Outbound MUC direct invite (XEP-0249)
- [x] Roster unread badges
- [x] PEP User Mood (XEP-0107)

### Continuous
- [x] Document every supported XEP in `docs/xeps.md`
- [x] Keep a “Supported XEPs” section in README (Profanity style)
- [x] Unit + integration tests (integration gated by `NURIX_INTEGRATION=1`)
- [ ] Keep `internal/config` and `internal/ui` packages designed for sharing with nurimat / nuriwire / soripulse

---

## 7. Command Palette Design Notes

Every action should be registrable:

```go
type Command struct {
    ID          string
    Title       string
    Description string
    Category    string   // "Chat", "Room", "Account", "XEP", "UI"...
    Aliases     []string
    Handler     func(ctx context.Context) error
    // Optional: only show when in a MUC, when encrypted, etc.
}
```

- Fuzzy filter on Title + Description + Aliases
- Keyboard navigation + Enter to execute
- Categories for grouping
- Can surface XEP-0050 Ad-Hoc Commands dynamically after disco

This becomes the primary power-user interface across the entire NuriNet suite.

---

## 8. Configuration Example (Sketch)

```toml
# ~/.config/nurix/config.toml

[ui]
theme = "monokai-neon"          # default NuriNet theme
roster_width = 30
show_avatars = false            # TUI limitation
message_style = true            # XEP-0393

[keybindings]
command_palette = "ctrl+p"
next_chat = "ctrl+n"
# ...

[[accounts]]
jid = "user@example.com"
# password via keyring or prompt
resource = "nurix"
priority = 5

[features]
omemo = true
http_upload = true
mam = true
```

Shared themes can live in `~/.config/nuri/themes/` and be referenced by any NuriNet app.

---

## 9. Testing Strategy

- Unit tests for command registry, config, message parsing, styling
- Integration tests against a Dockerized Prosody with required modules
- Manual testing checklist per XEP
- Compare behavior with Profanity / Conversations for interoperability

---

## 10. References & Inspiration

- Official XEP list: https://xmpp.org/extensions/
- Compliance Suites: XEP-0479 (and earlier)
- Profanity supported XEPs: https://profanity-im.github.io/xeps.html (best real-world TUI reference)
- mellium.im documentation and examples
- Charmbracelet Bubble Tea examples (especially lists, viewports, keybindings)
- Existing terminal clients: Profanity, Poezio, mcabber, Jackline, Aparté
- NuriNet Naming Bible: `naming-bible.md`

---

## Next Immediate Steps for Cursor (Grok Agent)

1. Create the Go module named `nurix` and a basic Bubble Tea skeleton with a working Command Palette.
2. Implement config loading using the NuriNet XDG layout (`~/.config/nurix/` + shared `~/.config/nuri/` support).
3. Add a minimal XMPP connection + roster + 1:1 messaging using mellium.
4. Flesh out the Command Registry so every future feature plugs into the Palette.
5. Stub the `monokai-neon` theme.

Once the skeleton is solid, iterate on XEPs one phase at a time. Keep this plan and the naming bible in context for every Cursor session.

This plan is written so an AI coding agent (Grok via Cursor) can pick up full context quickly. Update the checklist and `docs/xeps.md` as features land.
