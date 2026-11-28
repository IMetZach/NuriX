# Changelog

## 26.11 — 2026-11-28

- NuriX looks like NuriMat: square cyan panes on the monokai-neon background, `Direct messages` and `Group Chats` on the left, members on the right, and one status row at the bottom. The top border no longer falls off the screen.
- The palette, quick switcher, prompts, help, and pick lists use NuriMat's overlays. The palette lists only what can run now.
- The keys are NuriMat's: `Ctrl+[` and `Ctrl+]` select a message, `Ctrl+N` opens the next chat, `q` quits from the chat list, and any palette command can be bound under `[keybindings.commands]`.
- NuriX asks for the password at launch when an account is configured, and for the JID first when none is.
- Hiding a sidebar is saved to `config.toml`. The password is never written there.
- About in the palette shows the name, version, source, and license.
- Messages are kept in `~/.local/state/nurix/nurix.db`. Your own message in a room shows once, not twice. Your own JID is no longer listed as a direct message.
- An XEP-0393 preformatted block is drawn as a frame. XMPP has no Markdown, so NuriX does not parse it.
- Older messages load from the server archive when a chat with nothing stored is opened. The archive was read before, but the results were dropped.
- Saving a bookmark keeps your other bookmarks.
- Joining bookmarked rooms and the first requests after login no longer wait eight seconds.
- Select a message and reply (`Ctrl+R`), edit your own (`Ctrl+E`), react (`Ctrl+Y`), or retract your own (`Ctrl+X`). A room moderator can retract someone else's message. These use XEP-0461, XEP-0308, XEP-0444, XEP-0424, and XEP-0425, so other XMPP clients see them.
- A message shows `(edited)`, its reactions, `[retracted]`, and who has read it. A reply starts with the line it answers.
- The typing line works in rooms too.
- The palette has NuriMat's room and people commands: Forget room, Kick, Ban, Create room, New direct message, Download file, Favourite, Low priority, Clear tag, Mutual rooms, and Report message. Kick and Ban appear only when your room role allows them.
- Uploading a file works. The upload was refused before because it had no length.
- Save message writes the selected message to `<message id>.txt` in the URL grabber directory, or in `[paths] messages`.
- The URL grabber keeps the file name a chat first used. A name another chat owns gets the JID added.
- `[paths] state` and `[paths] cache` move the database, the log, the OMEMO store, the OX keys, avatars, and downloads. OMEMO and OX keys now live in the state directory; an existing store in the cache is moved there once.
- A second NuriX on the same state directory exits and names the directory.
- `nurix --headless` speaks MCP on stdin and stdout when `[mcp] enabled` is true. The tools are `status`, `list_chats`, `list_messages`, `list_members`, `send_message`, `join_room`, `leave_room`, and `login`. The terminal launch does not speak MCP. The MCP library is `github.com/modelcontextprotocol/go-sdk` (Apache-2.0, with residual MIT).
- A message you send from another client shows here as it should. The copy from your server was dropped before.
- The cyan diamond means NuriX would encrypt what you send to that chat.
- Room members' roles and JIDs are read correctly, so encryption in rooms and moderation see them. A contact's away status is no longer reset to available.
