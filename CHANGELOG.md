# Changelog

All notable changes to NuriX are documented in this file.

The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/).
NuriX versions are `YY.MM`, with `YY.MM.P` for a later release in the same
month. Do not prefix a version with `v`. This project does not use Semantic
Versioning.

NuriX has no git tags yet. The compare links at the bottom use the commits
that landed each heading. When a version is tagged, point those links at the
tags and keep the same ranges.

## [Unreleased]

### Added

- GitHub Actions runs gofmt, `go vet`, race tests on Linux and macOS, the
  Prosody integration test, and cross-builds of every package target.
- `make test-prosody` starts a throwaway Prosody with its own CA, then stops
  it.

### Changed

- The Go module path is `github.com/IMetZach/NuriX`. It was
  `gitlab.com/nurinet/nurix`. The XEP-0115 capabilities node uses the new
  path.
- Themes and XDG directories come from LibNuri. The built-in `monokai-neon`
  palette is embedded there.
- `make build` stamps `VERSION` into the binary with `-ldflags -X`. A
  packaged binary no longer needs a `VERSION` file beside it.
- Software version replies (XEP-0092) report that version. They used to
  answer `0.7.0`.
- `go.mod` declares `go 1.27` with no patch and no `toolchain` line. CI
  builds with `GOTOOLCHAIN=local`.
- This file now records the full history in Keep a Changelog form.

### Removed

- The `.devcontainer` files are gone.
- The in-tree `themes/` directory is gone. A binary in `/usr/bin` used to
  look for `/usr/themes`.

## [26.11] - 2026-11-28

### Added

- NuriX looks like NuriMat: square cyan panes on the monokai-neon
  background, `Direct messages` and `Group Chats` on the left, members on
  the right, and one status row at the bottom.
- The palette, quick switcher, prompts, help, and pick lists use NuriMat's
  overlays. The palette lists only what can run now.
- The keys are NuriMat's: `Ctrl+[` and `Ctrl+]` select a message, `Ctrl+N`
  opens the next chat, `q` quits from the chat list, and any palette
  command can be bound under `[keybindings.commands]`.
- About in the palette shows the name, version, source, and license.
- An XEP-0393 preformatted block is drawn as a frame. XMPP has no Markdown,
  so NuriX does not parse it.
- Select a message and reply (`Ctrl+R`), edit your own (`Ctrl+E`), react
  (`Ctrl+Y`), or retract your own (`Ctrl+X`). A room moderator can retract
  someone else's message. These use XEP-0461, XEP-0308, XEP-0444, XEP-0424,
  and XEP-0425, so other XMPP clients see them.
- A message shows `(edited)`, its reactions, `[retracted]`, and who has
  read it. A reply starts with the line it answers.
- The typing line works in rooms too.
- The palette has NuriMat's room and people commands: Forget room, Kick,
  Ban, Create room, New direct message, Download file, Favourite, Low
  priority, Clear tag, Mutual rooms, and Report message. Kick and Ban
  appear only when your room role allows them.
- Save message writes the selected message to `<message id>.txt` in the
  URL grabber directory, or in `[paths] messages`.
- `[paths] state` and `[paths] cache` move the database, the log, the
  OMEMO store, the OX keys, avatars, and downloads.
- A second NuriX on the same state directory exits and names the directory.
- `nurix --headless` speaks MCP on stdin and stdout when `[mcp] enabled` is
  true. The tools are `status`, `list_chats`, `list_messages`,
  `list_members`, `send_message`, `join_room`, `leave_room`, and `login`.
  The terminal launch does not speak MCP. The MCP library is
  `github.com/modelcontextprotocol/go-sdk` (Apache-2.0, with residual MIT).
- The cyan diamond means NuriX would encrypt what you send to that chat.
- Root `LICENSE` (GPL-3.0-or-later), `VERSION` (`26.11`), and this
  changelog.

### Changed

- NuriX asks for the password at launch when an account is configured, and
  for the JID first when none is.
- Hiding a sidebar is saved to `config.toml`. The password is never written
  there.
- Messages are kept in `~/.local/state/nurix/nurix.db`. Your own message in
  a room shows once. Your own JID is no longer listed as a direct message.
- The URL grabber keeps the file name a chat first used. A name another
  chat owns gets the JID added.
- OMEMO and OX keys now live in the state directory. An existing store in
  the cache is moved there once.
- The top border no longer falls off the screen.

### Fixed

- Older messages load from the server archive when a chat with nothing
  stored is opened. The archive was read before, but the results were
  dropped.
- Saving a bookmark keeps your other bookmarks.
- Joining bookmarked rooms and the first requests after login no longer
  wait eight seconds.
- Uploading a file works. The upload was refused before because it had no
  length.
- A message you send from another client shows here as it should. The copy
  from your server was dropped before.
- Room members' roles and JIDs are read correctly, so encryption in rooms
  and moderation see them. A contact's away status is no longer reset to
  available.

## [2026-11-27] - 2026-11-27

Work that landed on GitHub after the client reached GitHub and before
`VERSION` existed.

### Added

- The left sidebar lists `Direct messages`, then `Group Chats`. Empty
  bands show a dash. `Ctrl+B` hides that list.
- `Ctrl+Shift+B` hides `Members` on the right. A room lists its
  participants there. A direct chat lists the other person.
- `Ctrl+K` opens a quick switcher. It lists chats with the latest message
  first. Typing filters the name or address. Enter opens the chat.
- The URL grabber stays off until it is turned on for the open chat. Links
  are appended to `~/NuriNet/NuriX/<name>.txt`, one file per chat, without
  repeating a URL.

### Changed

- The README is a product page. Questions about NuriX go to
  [Discussions on NuriNet](https://github.com/IMetZach/NuriNet/discussions).
- The command palette registry is `github.com/IMetZach/LibNuri/command`.
  This app still registers its own commands.
- The plan lives in NuriMeta. This repository no longer keeps a plan
  pointer.

### Fixed

- `cmd/nurix` is in the tree. A `.gitignore` rule named `nurix` had kept
  the entrypoint out of git, so `make build` could not compile. The rule
  now ignores only a binary at the repository root.

## [2026-11-26] - 2026-11-26

### Changed

- Protocol code is grouped into feature files (`muc.go`, `mam.go`,
  `presence.go`, and the rest). Phase-numbered source files are gone. The
  client behaved as it did after 2026-09-27.

## [2026-09-27] - 2026-09-27

### Added

- Occupant IDs are tracked beside the nickname and never shown as the chat
  label.
- Last activity for the open contact.
- Attention, a nudge with a terminal bell.
- PEP avatars, with a vCard photo when PEP has none.
- A Jingle `session-initiate` is noticed and declined. There is no call UI.
- A joined room appears once in the roster.
- A room line shows the nickname, including live messages, carbons, and
  history.
- The open room shows who is in it.
- Own presence: available, away, extended away, and do not disturb, plus a
  status line.
- Older history, one page at a time, through MAM result set management.
- Invite someone into the open room.
- Unread marks on the roster.
- PEP mood.

## [2026-09-25] - 2026-09-25

### Added

- Phase 0 skeleton: Bubble Tea roster, chat pane, and status bar; command
  palette on `Ctrl+P`; TOML config under `~/.config/nurix/`; `monokai-neon`
  theme; password login; 1:1 messages; roster and presence. The module
  started as `gitlab.com/nurinet/nurix`.
- Message carbons, chat states, and delivery receipts.
- Join and leave a room, with a basic room view.
- HTTP file upload: send a file and show the link.
- MAM history for the open chat, fetched when asked.
- Block, unblock, and list blocked JIDs.
- Correct the last message, and displayed markers.
- Command palette actions for those features.
- PEP bookmarks and auto-join.
- Ad-hoc commands from the palette.
- Avatars downloaded to the cache.
- Message styling (bold, italic, strike, pre, quote) and a stable color
  per nickname.
- Reconnect after an unexpected disconnect.
- Local SQLite message store and search.
- OMEMO 2 for 1:1 chats, with trust, distrust, fingerprints, and a device
  list in the palette.
- OX (OpenPGP) as a second choice for 1:1 chats.
- OMEMO in rooms that are not anonymous.
- Entity capabilities on presence.
- MAM history for the open room.
- MUC self-ping.

### Changed

- SCRAM login prefers the non-PLUS mechanisms, for public servers.
- Upload discovery runs in the background so login is not blocked.

## [2026-08-24] - 2026-08-24

### Added

- The repository started with a GitLab placeholder `README.md`. The client
  itself landed on 2026-09-25.

[Unreleased]: https://github.com/IMetZach/NuriX/compare/09d0d3d0c3162b44e0e60c1d370aeb56701b5cfd...HEAD
[26.11]: https://github.com/IMetZach/NuriX/compare/56b17b60c3939b9277d3b21b2a97ff85ac7e0344...09d0d3d0c3162b44e0e60c1d370aeb56701b5cfd
[2026-11-27]: https://github.com/IMetZach/NuriX/compare/0b5b2b98fd87642621a92a89303ca7c5233ccb45...56b17b60c3939b9277d3b21b2a97ff85ac7e0344
[2026-11-26]: https://github.com/IMetZach/NuriX/compare/d5c877a17d778288e8b595c1a3ba83df2c00d6c5...0b5b2b98fd87642621a92a89303ca7c5233ccb45
[2026-09-27]: https://github.com/IMetZach/NuriX/compare/49095e42ce0ee063226388f9b7057b0f93444ca6...d5c877a17d778288e8b595c1a3ba83df2c00d6c5
[2026-09-25]: https://github.com/IMetZach/NuriX/compare/ebd81ce0deaa10fdf4eb054cee9f2ffb709419f7...49095e42ce0ee063226388f9b7057b0f93444ca6
[2026-08-24]: https://github.com/IMetZach/NuriX/commit/ebd81ce0deaa10fdf4eb054cee9f2ffb709419f7
