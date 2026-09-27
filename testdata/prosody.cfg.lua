-- Minimal Prosody config for nurix integration smoke tests.
admins = {}
modules_enabled = {
  "roster"; "saslauth"; "tls"; "dialback"; "disco";
  "carbons"; "mam"; "csi"; "pep"; "blocklist";
  "ping"; "register"; "version"; "uptime"; "time";
  "muc"; "http_upload";
}
modules_disabled = { "s2s" }
allow_registration = true
c2s_require_encryption = false
authentication = "internal_hashed"
storage = "internal"

VirtualHost "localhost"
  enabled = true

Component "conference.localhost" "muc"
  modules_enabled = { "muc_mam" }
