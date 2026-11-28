# Supported XEPs — nurix

Living list of XMPP extensions. Update as features land.

## Phase 0 (MVP)

| Spec | Status | Notes |
|------|--------|-------|
| RFC 6120 (Core) | yes | Dial, TLS, SASL, bind, serve |
| RFC 6121 (IM) | yes | Roster, presence, 1:1 chat |
| [XEP-0199](https://xmpp.org/extensions/xep-0199.html) XMPP Ping | yes | Respond + keepalive ticker |
| [XEP-0030](https://xmpp.org/extensions/xep-0030.html) Service Discovery | partial | Used for HTTP upload discovery |
| [XEP-0115](https://xmpp.org/extensions/xep-0115.html) Entity Capabilities | yes | Caps in presence + disco#info |
| [XEP-0198](https://xmpp.org/extensions/xep-0198.html) Stream Management | deferred | Not in mellium; reconnect UX instead |
| [XEP-0203](https://xmpp.org/extensions/xep-0203.html) Delayed Delivery | yes | Timestamps on delayed/history messages |

## Phase 1 (Core Messaging)

| Spec | Status | Notes |
|------|--------|-------|
| [XEP-0280](https://xmpp.org/extensions/xep-0280.html) Message Carbons | yes | Enable on connect; show carbon copies |
| [XEP-0184](https://xmpp.org/extensions/xep-0184.html) Message Delivery Receipts | yes | Request on outbound; ✓ when received |
| [XEP-0085](https://xmpp.org/extensions/xep-0085.html) Chat State Notifications | yes | composing / paused / active |
| [XEP-0045](https://xmpp.org/extensions/xep-0045.html) Multi-User Chat | yes | Join/leave, subject, groupchat |
| [XEP-0249](https://xmpp.org/extensions/xep-0249.html) Direct MUC Invitations | yes | Receive + send (Phase 7 palette) |
| [XEP-0313](https://xmpp.org/extensions/xep-0313.html) MAM | yes | Lazy 1:1 fetch (page 50) |
| [XEP-0363](https://xmpp.org/extensions/xep-0363.html) HTTP File Upload | yes | Disco + upload + send URL |
| [XEP-0191](https://xmpp.org/extensions/xep-0191.html) Blocking Command | yes | Block/unblock/list |
| [XEP-0308](https://xmpp.org/extensions/xep-0308.html) Last Message Correction | yes | `Ctrl+E` on the selected message |
| [XEP-0333](https://xmpp.org/extensions/xep-0333.html) Displayed Markers | yes | Send/receive displayed |
| [XEP-0245](https://xmpp.org/extensions/xep-0245.html) The /me Command | yes | `* nick action` rendering |

## Phase 2 (Polish)

| Spec | Status | Notes |
|------|--------|-------|
| [XEP-0402](https://xmpp.org/extensions/xep-0402.html) PEP Native Bookmarks | yes | Fetch/publish/delete; auto-join |
| [XEP-0393](https://xmpp.org/extensions/xep-0393.html) Message Styling | yes | Bold/italic/strike/pre/quote via lipgloss |
| [XEP-0392](https://xmpp.org/extensions/xep-0392.html) Consistent Color Generation | yes | Roster + MUC nick colors |
| [XEP-0050](https://xmpp.org/extensions/xep-0050.html) Ad-Hoc Commands | yes | Discover + execute no-form commands |
| [XEP-0054](https://xmpp.org/extensions/xep-0054.html) vcard-temp | yes | PHOTO fetch → avatar cache |
| [XEP-0084](https://xmpp.org/extensions/xep-0084.html) User Avatar | yes | PEP metadata+data; vcard-temp fallback |
| [XEP-0092](https://xmpp.org/extensions/xep-0092.html) Software Version | yes | Respond as `nurix` |
| [XEP-0202](https://xmpp.org/extensions/xep-0202.html) Entity Time | yes | Respond with local time |

Local SQLite message store + search in `$XDG_STATE_HOME/nurix/nurix.db`. Auto-reconnect with exponential backoff after unexpected disconnect.

## Phase 3 (Encryption)

| Spec | Status | Notes |
|------|--------|-------|
| [XEP-0384](https://xmpp.org/extensions/xep-0384.html) OMEMO Encryption | yes | OMEMO 2; 1:1 + non-anonymous MUC |
| [XEP-0380](https://xmpp.org/extensions/xep-0380.html) Explicit Message Encryption | yes | EME hint on OMEMO/OX stanzas |
| [XEP-0420](https://xmpp.org/extensions/xep-0420.html) Stanza Content Encryption | yes | SCE envelope around plaintext body |
| [XEP-0373](https://xmpp.org/extensions/xep-0373.html) OpenPGP for XMPP | yes | Key publish/fetch via PEP |
| [XEP-0374](https://xmpp.org/extensions/xep-0374.html) OX Instant Messaging | yes | 1:1 signcrypt; secondary to OMEMO |
| [XEP-0027](https://xmpp.org/extensions/xep-0027.html) Current Jabber OpenPGP Usage | later | Legacy |

OMEMO private state: `$XDG_STATE_HOME/nurix/omemo.db`. OX keys: `$XDG_STATE_HOME/nurix/ox/`. Both follow `[paths] state`, and a store an older build left in the cache is moved there once. Enable with `[features] omemo = true` / `ox = true`.

## Phase 4 (Compliance polish)

| Spec | Status | Notes |
|------|--------|-------|
| [XEP-0115](https://xmpp.org/extensions/xep-0115.html) Entity Capabilities | yes | Caps in presence + disco#info |
| [XEP-0313](https://xmpp.org/extensions/xep-0313.html) MAM (MUC) | yes | Fetch History targets room archive |
| [XEP-0410](https://xmpp.org/extensions/xep-0410.html) MUC Self-Ping | yes | Periodic ping; status on failure |

## Phase 5 (Modern extras)

| Spec | Status | Notes |
|------|--------|-------|
| [XEP-0421](https://xmpp.org/extensions/xep-0421.html) Occupant Identifiers | yes | Track nick↔id; status on nick change; never show id as chat label |
| [XEP-0012](https://xmpp.org/extensions/xep-0012.html) Last Activity | yes | Palette → Last Activity |
| [XEP-0224](https://xmpp.org/extensions/xep-0224.html) Attention | yes | Send/receive nudge; terminal bell |
| [XEP-0084](https://xmpp.org/extensions/xep-0084.html) User Avatar | yes | Full PEP fetch (see Phase 2 row) |
| Jingle (detect) | partial | `session-initiate` → unsupported status; feature-not-implemented reply |

## Phase 6 (MUC UX)

| Area | Status | Notes |
|------|--------|-------|
| Roster room dedupe | yes | Joined rooms listed once from `c.rooms` |
| MUC nick attribution | yes | Resource nick in chat; occupant-id never used as label |
| In-room participants | yes | Display-only list under roster when room focused |

## Phase 7 (Daily-driver UX)

| Spec / Area | Status | Notes |
|------|--------|-------|
| Own presence / status | yes | Palette Set Available/Away/XA/DND + status text |
| [XEP-0059](https://xmpp.org/extensions/xep-0059.html) RSM | yes | Fetch More History via mellium paging |
| [XEP-0249](https://xmpp.org/extensions/xep-0249.html) Direct invite (outbound) | yes | Palette Invite to Room |
| Roster unread badges | yes | Count when unfocused; clear on select |
| [XEP-0107](https://xmpp.org/extensions/xep-0107.html) User Mood | yes | PEP publish/fetch; advertised in caps |

Integration: `make test-integration` (build tag `integration`; needs Prosody + env — see `docker-compose.prosody.yml`).

## NuriMat parity

Phases 8–12 in the [NuriMat parity plan](https://github.com/IMetZach/NuriMeta/blob/main/plans/NuriX/nurimat-parity-plan.md).

| Spec | Status | Notes |
|------|--------|-------|
| [XEP-0359](https://xmpp.org/extensions/xep-0359.html) Unique and Stable Stanza IDs | yes | `origin-id` on every outgoing message; a room's `stanza-id` is trusted only when `by` is the room |
| [XEP-0461](https://xmpp.org/extensions/xep-0461.html) Message Replies | yes | `Ctrl+R`. Rooms reference the room's stanza id |
| [XEP-0428](https://xmpp.org/extensions/xep-0428.html) Fallback Indication | yes | Reply quote sent as a fallback; stripped on receipt |
| [XEP-0444](https://xmpp.org/extensions/xep-0444.html) Message Reactions | yes | `Ctrl+Y`. Each sender's full set replaces the last |
| [XEP-0424](https://xmpp.org/extensions/xep-0424.html) Message Retraction | yes | `Ctrl+X` on your own message. Only the original sender's retraction is applied |
| [XEP-0425](https://xmpp.org/extensions/xep-0425.html) Message Moderation | yes | `Ctrl+X` on someone else's message when you are a room moderator; the room's announcement is applied |
| [XEP-0308](https://xmpp.org/extensions/xep-0308.html) Last Message Correction | yes | `Ctrl+E` corrects any of your messages. A correction from anyone but the sender is ignored |
| [XEP-0334](https://xmpp.org/extensions/xep-0334.html) Message Processing Hints | yes | `store` on reactions and retractions so the archive keeps them |
| [XEP-0085](https://xmpp.org/extensions/xep-0085.html) Chat States in rooms | yes | Typing line for rooms as well as direct chats |
| [XEP-0393](https://xmpp.org/extensions/xep-0393.html) preformatted blocks | yes | Drawn as a frame like NuriMat's code blocks |
| [XEP-0045](https://xmpp.org/extensions/xep-0045.html) MUC administration | yes | Kick (role `none`), Ban (affiliation `outcast`), instant room creation. Roles and real JIDs are read from each whole presence |
| [XEP-0377](https://xmpp.org/extensions/xep-0377.html) Spam Reporting | yes | Report message blocks the sender with a spam report and the stanza id |
| [XEP-0066](https://xmpp.org/extensions/xep-0066.html) Out of Band Data | yes | Sent with uploads; Download file saves the linked file into the cache |
| [XEP-0363](https://xmpp.org/extensions/xep-0363.html) HTTP File Upload | yes | The PUT carries `Content-Length`; before, servers refused it |
| Mutual rooms | yes | Joined rooms where the person's real JID is an occupant |
| Favourite / low priority | local | XMPP has no room tag; kept on this machine |
| Markdown | no | XMPP has no Markdown. XEP-0393 is the styling NuriX reads. XEP-0071 XHTML-IM is deprecated and not used |

## Later

See [xmpp-tui-client-plan.md](https://github.com/IMetZach/NuriMeta/blob/main/plans/NuriX/xmpp-tui-client-plan.md) in NuriMeta for Stream Management, IBB, full Jingle A/V, etc.
