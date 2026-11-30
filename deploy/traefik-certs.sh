#!/bin/sh
# ownmail-traefik-certs: copies the certificate Traefik holds for the mail
# host out of Traefik's acme.json into PEM files for `ownmail serve -tls
# files` (OwnMail reads them again when they change).
#
# Meant for Coolify, where Traefik answers every ACME HTTP-01 challenge on
# port 80 itself and OwnMail's own (-tls acme) cannot get through. Traefik
# gets a certificate for the mail host anyway, because the web interface is
# served under that name.
#
# Runs as root (acme.json is readable by root only) and writes only the mail
# host's certificate and key, readable by OwnMail's user.
#
# Environment:
#   OWNMAIL_HOSTNAME   the mail host (required)
#   ACME_JSON          Traefik's store (default /traefik/acme.json)
#   CERT_DIR           where cert.pem and key.pem go (default /certs)
#   CERT_OWNER         owner of the files (default 10001:10001)
#   INTERVAL           seconds between looks (default 300); 0 runs once
set -eu

host=$(printf '%s' "${OWNMAIL_HOSTNAME:-}" | tr '[:upper:]' '[:lower:]')
acme=${ACME_JSON:-/traefik/acme.json}
dir=${CERT_DIR:-/certs}
owner=${CERT_OWNER:-10001:10001}
interval=${INTERVAL:-300}

if [ -z "$host" ]; then
	echo "ownmail-traefik-certs: OWNMAIL_HOSTNAME is not set" >&2
	exit 1
fi
mkdir -p "$dir"
umask 077
last=""

copy() {
	if [ ! -r "$acme" ]; then
		echo "ownmail-traefik-certs: cannot read $acme (yet)" >&2
		return 1
	fi
	# Every resolver's certificates; the main name or one of the SANs must
	# be the mail host.
	entry=$(jq -c --arg h "$host" '
		[.[]? | objects | .Certificates? // [] | .[]
		 | select(((.domain.main // "") | ascii_downcase) == $h
		          or ([(.domain.sans // [])[] | ascii_downcase] | index($h)))]
		| first // empty' "$acme")
	if [ -z "$entry" ]; then
		echo "ownmail-traefik-certs: Traefik has no certificate for $host yet" >&2
		return 1
	fi
	sum=$(printf '%s' "$entry" | sha256sum | cut -d' ' -f1)
	[ "$sum" = "$last" ] && [ -s "$dir/cert.pem" ] && return 0
	printf '%s' "$entry" | jq -r .certificate | base64 -d > "$dir/.cert.pem.new"
	printf '%s' "$entry" | jq -r .key | base64 -d > "$dir/.key.pem.new"
	chown "$owner" "$dir/.cert.pem.new" "$dir/.key.pem.new"
	chmod 0600 "$dir/.key.pem.new"
	chmod 0644 "$dir/.cert.pem.new"
	# Key first: OwnMail checks that both belong together and keeps the old
	# pair until they do.
	mv -f "$dir/.key.pem.new" "$dir/key.pem"
	mv -f "$dir/.cert.pem.new" "$dir/cert.pem"
	last=$sum
	echo "ownmail-traefik-certs: certificate for $host written to $dir"
}

if [ "$interval" = 0 ]; then
	copy
	exit $?
fi
trap 'exit 0' TERM INT
while :; do
	copy || true
	sleep "$interval" &
	wait $!
done
