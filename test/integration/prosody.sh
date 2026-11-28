#!/usr/bin/env bash
# Copyright (C) 2026 NuriNet contributors
# SPDX-License-Identifier: GPL-3.0-or-later
#
# Starts a throwaway Prosody on localhost for `make test-integration`.
# Needs prosody, prosodyctl, and openssl on PATH. Nothing outside the work
# directory is touched. The client verifies TLS, so the script makes its own
# CA and points the Go test at it with SSL_CERT_FILE.
#
#   eval "$(test/integration/prosody.sh start)"
#   make test-integration
#   test/integration/prosody.sh stop
set -euo pipefail

root="$(cd "$(dirname "$0")/../.." && pwd)"
work="${NURIX_PROSODY_DIR:-${TMPDIR:-/tmp}/nurix-prosody}"
cfg="$work/prosody.cfg.lua"

fail() {
	echo "prosody.sh: failed at line $1" >&2
	cat "$work/openssl.log" "$work/stdout.log" "$work/prosody.log" >&2 2>/dev/null || true
}
trap 'fail $LINENO' ERR

start() {
	stop >/dev/null 2>&1 || true
	rm -rf "$work"
	mkdir -p "$work/data" "$work/certs"
	chmod 700 "$work"

	openssl req -x509 -newkey rsa:2048 -nodes -days 2 -subj "/CN=NuriX test CA" \
		-keyout "$work/certs/ca.key" -out "$work/certs/ca.crt" 2>>"$work/openssl.log"
	openssl req -newkey rsa:2048 -nodes -subj "/CN=localhost" \
		-keyout "$work/certs/localhost.key" -out "$work/certs/localhost.csr" 2>>"$work/openssl.log"
	printf 'subjectAltName=DNS:localhost,DNS:conference.localhost\n' >"$work/certs/san.ext"
	openssl x509 -req -in "$work/certs/localhost.csr" -days 2 \
		-CA "$work/certs/ca.crt" -CAkey "$work/certs/ca.key" -CAcreateserial \
		-extfile "$work/certs/san.ext" -out "$work/certs/localhost.crt" 2>>"$work/openssl.log"

	# Global options must come before the first VirtualHost in the test config.
	{
		cat <<EOF
-- Added by test/integration/prosody.sh
data_path = "$work/data"
pidfile = "$work/prosody.pid"
log = { info = "$work/prosody.log" }
http_ports = { 5280 }
https_ports = {}
ssl = { certificate = "$work/certs/localhost.crt", key = "$work/certs/localhost.key" }

EOF
		cat "$root/testdata/prosody.cfg.lua"
	} >"$cfg"

	prosodyctl --config "$cfg" register "${NURIX_TEST_USER:-alice}" localhost "${NURIX_TEST_PASS:-alice}" >/dev/null
	nohup prosody --config "$cfg" >"$work/stdout.log" 2>&1 &
	echo $! >"$work/run.pid"

	for _ in $(seq 1 50); do
		if (exec 3<>/dev/tcp/127.0.0.1/5222) 2>/dev/null; then
			echo "export NURIX_INTEGRATION=1"
			echo "export NURIX_TEST_JID=${NURIX_TEST_USER:-alice}@localhost"
			echo "export NURIX_TEST_PASSWORD=${NURIX_TEST_PASS:-alice}"
			echo "export NURIX_TEST_MUC=nurix-itest@conference.localhost"
			echo "export SSL_CERT_FILE=$work/certs/ca.crt"
			return 0
		fi
		sleep 0.2
	done
	echo "prosody did not open port 5222; see $work/prosody.log and $work/stdout.log" >&2
	cat "$work/stdout.log" >&2 || true
	return 1
}

stop() {
	if [[ -f "$work/run.pid" ]]; then
		pid="$(cat "$work/run.pid")"
		kill "$pid" 2>/dev/null || true
		for _ in $(seq 1 50); do
			kill -0 "$pid" 2>/dev/null || break
			sleep 0.1
		done
		rm -f "$work/run.pid"
	fi
}

case "${1:-}" in
start) start ;;
stop) stop ;;
*)
	echo "usage: $0 start|stop" >&2
	exit 2
	;;
esac
