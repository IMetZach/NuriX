# NuriX

XMPP in the neon rain.

NuriX is the Jabber client in the [NuriNet](https://github.com/IMetZach/NuriNet) suite. Your people and your rooms sit in one list. The conversation sits beside them. You stay in the terminal.

Say it *NOO-rix*.

## What you can do

See who is available, away, or busy, and set that for yourself, with a short status if you want one. A mark on the roster shows a conversation you have not read.

One-to-one chat follows you to your other signed-in clients. You can see when someone is typing, when a message was received, and when you correct a line you already sent.

Rooms have a topic, a list of people, and a color that stays put for each nickname. You can join, leave, invite someone, and return to rooms you have bookmarked.

Older messages are there when you ask for them. Search looks through what this computer has already kept. Messages can use simple styling, like emphasis. You can set a mood, and you can see the pictures people use as avatars. A server that offers ad-hoc commands can be driven from here too.

One-to-one chats, and rooms where people are not anonymous, can be encrypted on this device. OpenPGP is a second choice for one-to-one conversations. The app can tell you a call is happening. It does not join the call.

Press `Ctrl+P` for the command palette. `Ctrl+K` jumps to a chat. `Ctrl+B` hides the list of people and rooms. `Ctrl+Shift+B` hides the member list. Direct messages sit above group chats.

Links in a chat stay on the screen until you turn the URL grabber on for that chat. The links are then saved, one file per chat, under `~/NuriNet/NuriX`. It stays off until you ask.

The protocol list, for anyone who wants the XEP names, is [docs/xeps.md](docs/xeps.md).

## The rest of the suite

NuriX is one app in NuriNet. The others, including the ones still on the way, are introduced on the [NuriNet page](https://github.com/IMetZach/NuriNet).

Questions and ideas about NuriX belong with the rest of the suite. Use [Discussions on NuriNet](https://github.com/IMetZach/NuriNet/discussions).

## Try it

```bash
make build
./bin/nurix
```

The longer build notes are in [BUILD.md](BUILD.md).

Copy [configs/example.toml](configs/example.toml) to `~/.config/nurix/config.toml` when you want the account filled in. NuriX asks for the password when it connects. You can also pass it as `NURIX_PASSWORD`. It is not written into the config file.

Shared themes may live in `~/.config/nuri/themes/`. The built-in theme is monokai-neon.

NuriX is free software. Encryption uses `github.com/jim-ww/omemo-go` (GPL-3.0-or-later), so a build that includes it stays under a GPL-compatible license.
