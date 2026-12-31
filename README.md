# NuriX

XMPP in the neon rain.

NuriX is the Jabber client in the [NuriNet](https://github.com/IMetZach/NuriNet) suite. Your people and your rooms sit in one list. The conversation sits beside them. You stay in the terminal.

Say it *NOO-rix*.

## What you can do

NuriX looks and works like [NuriMat](https://github.com/IMetZach/NuriMat), the Matrix client in the suite. Direct messages and group chats sit on the left, the conversation in the middle, and the people in the open chat on the right. One status line runs along the bottom.

See who is available, away, or busy, and set that for yourself, with a short status if you want one. A count beside a chat shows messages you have not read.

Pick a message with `Ctrl+[` and `Ctrl+]`, then reply (`Ctrl+R`), edit your own (`Ctrl+E`), react (`Ctrl+Y`), or take your own back (`Ctrl+X`). Other XMPP clients see the same replies, edits, reactions, and retractions. You can see when someone is typing and who has read a message. One-to-one chat follows you to your other signed-in clients.

Rooms have a topic and a list of people. You can join, leave, forget, create, and invite. A room moderator can remove a message, kick, and ban. Rooms you bookmark come back when you log in.

Older messages load from the server when you open a chat, and more when you ask. Search looks through what this computer has kept. Messages can use XMPP's own styling, like `*bold*` and `_emphasis_`, and a block between ```` ``` ```` lines is drawn as a frame. XMPP has no Markdown, so NuriX does not try to read it. You can send and download files, set a mood, and drive a server's ad-hoc commands.

One-to-one chats, and rooms where people are not anonymous, can be encrypted on this device. OpenPGP is a second choice for one-to-one conversations. The app can tell you a call is happening. It does not join the call.

Press `Ctrl+P` for the command palette and `?` for every key. `Ctrl+K` jumps to a chat. `Ctrl+B` hides the left sidebar and `Ctrl+Shift+B` the right one. Any palette command can be given its own key under `[keybindings.commands]`.

Turn the URL grabber on for a chat and its links are saved, one file per chat, under `~/NuriNet/NuriX`. Save message writes the selected message to a file in the same place. Both stay off until you ask.

The protocol list, for anyone who wants the XEP names, is [docs/xeps.md](docs/xeps.md). What changed, newest first, is [CHANGELOG.md](CHANGELOG.md).

## For agents

`nurix --headless` speaks MCP on stdin and stdout when `[mcp] enabled = true` is in the config. It connects at once when `NURIX_PASSWORD` is set; otherwise the `login` tool connects. The tools are `status`, `list_chats`, `list_messages`, `list_members`, `send_message`, `join_room`, `leave_room`, and `login`. A launch without `--headless` is the terminal UI and never speaks MCP. `--config` (or `-c`) picks the TOML file, and `[paths] state` keeps two copies apart.

## The rest of the suite

NuriX is one app in NuriNet. The others, including the ones still on the way, are introduced on the [NuriNet page](https://github.com/IMetZach/NuriNet).

Questions and ideas about NuriX belong with the rest of the suite. Use [Discussions on NuriNet](https://github.com/IMetZach/NuriNet/discussions).

## Try it

```bash
make build
./bin/nurix
```

The longer build notes are in [BUILD.md](BUILD.md).

Copy [configs/example.toml](configs/example.toml) to `~/.config/nurix/config.toml` when you want the account filled in, or start NuriX and it asks for your JID. It asks for the password at launch. You can also pass it as `NURIX_PASSWORD`. It is not written into the config file.

Shared themes may live in `~/.config/nuri/themes/`. The built-in theme is monokai-neon.

NuriX is free software under GPL-3.0-or-later. The MCP server uses `github.com/modelcontextprotocol/go-sdk` (Apache-2.0, with residual MIT). Encryption uses `github.com/jim-ww/omemo-go` (GPL-3.0-or-later), so a build that includes it stays under a GPL-compatible license.
