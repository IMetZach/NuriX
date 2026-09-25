# Supported XEPs — nurix

Living list of XMPP extensions. Update as features land.

## Phase 0 (MVP)

| Spec | Status | Notes |
|------|--------|-------|
| RFC 6120 (Core) | yes | Dial, TLS, SASL, bind, serve |
| RFC 6121 (IM) | yes | Roster, presence, 1:1 chat |
| [XEP-0199](https://xmpp.org/extensions/xep-0199.html) XMPP Ping | yes | Respond + keepalive ticker |
| [XEP-0030](https://xmpp.org/extensions/xep-0030.html) Service Discovery | partial | Used for HTTP upload discovery |
| [XEP-0115](https://xmpp.org/extensions/xep-0115.html) Entity Capabilities | planned | |
| [XEP-0198](https://xmpp.org/extensions/xep-0198.html) Stream Management | deferred | Not in mellium; reconnect UX instead |
| [XEP-0203](https://xmpp.org/extensions/xep-0203.html) Delayed Delivery | yes | Timestamps on delayed/history messages |

## Phase 1 (Core Messaging)

| Spec | Status | Notes |
|------|--------|-------|
| [XEP-0280](https://xmpp.org/extensions/xep-0280.html) Message Carbons | yes | Enable on connect; show carbon copies |
| [XEP-0184](https://xmpp.org/extensions/xep-0184.html) Message Delivery Receipts | yes | Request on outbound; ✓ when received |
| [XEP-0085](https://xmpp.org/extensions/xep-0085.html) Chat State Notifications | yes | composing / paused / active |
| [XEP-0045](https://xmpp.org/extensions/xep-0045.html) Multi-User Chat | yes | Join/leave, subject, groupchat |
| [XEP-0249](https://xmpp.org/extensions/xep-0249.html) Direct MUC Invitations | yes | Status + Join Room prompt |
| [XEP-0313](https://xmpp.org/extensions/xep-0313.html) MAM | yes | Lazy 1:1 fetch (page 50) |
| [XEP-0363](https://xmpp.org/extensions/xep-0363.html) HTTP File Upload | yes | Disco + upload + send URL |
| [XEP-0191](https://xmpp.org/extensions/xep-0191.html) Blocking Command | yes | Block/unblock/list |
| [XEP-0308](https://xmpp.org/extensions/xep-0308.html) Last Message Correction | yes | Palette / `e` key |
| [XEP-0333](https://xmpp.org/extensions/xep-0333.html) Displayed Markers | yes | Send/receive displayed |
| [XEP-0245](https://xmpp.org/extensions/xep-0245.html) The /me Command | yes | `* nick action` rendering |

## Later

See `xmpp-tui-client-plan.md` for Phase 2+ (bookmarks, styling, OMEMO, etc.).
