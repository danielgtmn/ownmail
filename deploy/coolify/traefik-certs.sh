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
# host's certificate and key, readable by OwnMail's user. Needs no
# capability but CHOWN (the files are chmod-ed before they are handed over).
#
# Which certificate: the usable one whose main name is the mail host and
# that ends last; only without such one, the usable one that lists the mail
# host as a SAN and ends last. Usable means: certificate and key decode to PEM, parse, belong
# together, name the mail host and have not expired. Wildcard certificates
# (*.example.com) are not looked at. Nothing usable leaves the files in
# place as they are.
#
# Environment:
#   OWNMAIL_HOSTNAME   the mail host (required); like ownmail serve it takes a
#                      URL too (https://mail.example.com/ is mail.example.com)
#   ACME_JSON          Traefik's store (default /traefik/acme.json)
#   CERT_DIR           where cert.pem and key.pem go (default /certs)
#   CERT_OWNER         owner of the files (default 10001:10001)
#   INTERVAL           seconds between looks (default 300); 0 looks once
#                      and exits 1 when nothing usable was written or there
set -u

# The name alone: lower case, without http:// or https://, a trailing "/"
# and a trailing dot (ownmail serve refuses anything else at start).
host=$(printf '%s' "${OWNMAIL_HOSTNAME:-}" | tr '[:upper:]' '[:lower:]' |
	sed -e 's/^[[:space:]]*//' -e 's/[[:space:]]*$//' -e 's#^https\{0,1\}://##' -e 's#/$##' -e 's/\.$//')
acme=${ACME_JSON:-/traefik/acme.json}
dir=${CERT_DIR:-/certs}
owner=${CERT_OWNER:-10001:10001}
interval=${INTERVAL:-300}
last=""

log() { echo "ownmail-traefik-certs: $*" >&2; }

if [ -z "$host" ]; then
	log "OWNMAIL_HOSTNAME is not set"
	exit 1
fi
mkdir -p "$dir" || exit 1
umask 077

# usable CERT KEY: both files are PEM, parse, belong together, name the
# host and have not expired. Says why not on stderr.
usable() {
	for f in "$1" "$2"; do
		if [ ! -s "$f" ] || ! head -n 1 "$f" | grep -q '^-----BEGIN '; then
			echo "not PEM"
			return 1
		fi
	done
	openssl x509 -in "$1" -noout 2>/dev/null || { echo "certificate does not parse"; return 1; }
	openssl pkey -in "$2" -noout 2>/dev/null || { echo "key does not parse"; return 1; }
	cpub=$(openssl x509 -in "$1" -noout -pubkey 2>/dev/null) || { echo "certificate has no public key"; return 1; }
	kpub=$(openssl pkey -in "$2" -pubout 2>/dev/null) || { echo "key has no public key"; return 1; }
	[ -n "$cpub" ] && [ "$cpub" = "$kpub" ] || { echo "key does not belong to the certificate"; return 1; }
	openssl x509 -in "$1" -noout -checkhost "$host" 2>/dev/null | grep -q ' does match ' ||
		{ echo "certificate does not name $host"; return 1; }
	openssl x509 -in "$1" -noout -checkend 0 >/dev/null 2>&1 || { echo "certificate has expired"; return 1; }
	return 0
}

# look TMP: picks the certificate (see the top) in TMP and installs it.
look() {
	tmp=$1
	if [ ! -r "$acme" ]; then
		log "cannot read $acme (yet)"
		return 1
	fi
	# One line per candidate: "<1 if main name, 0 if SAN> <cert> <key>",
	# certificate and key base64 (no spaces). Entries without both as
	# strings are left out here.
	if ! jq -r --arg h "$host" '
		[.[]? | objects | (.Certificates? // [])[]? | objects
		 | {main: (((.domain.main? // "") | tostring | ascii_downcase) == $h),
		    san: ([(.domain.sans? // [])[]? | strings | ascii_downcase] | index($h) != null),
		    certificate, key}
		 | select(.main or .san)]
		| .[]
		| if (.certificate | type) == "string" and (.key | type) == "string"
		  then "\(if .main then 1 else 0 end) \(.certificate) \(.key)"
		  else "skip" end' "$acme" > "$tmp/list" 2>"$tmp/err"; then
		log "cannot parse $acme: $(head -n 1 "$tmp/err")"
		return 1
	fi
	best="" bestmain="" bestend="" n=0
	while read -r main cert key; do
		n=$((n + 1))
		if [ "$main" = skip ]; then
			log "entry $n for $host: certificate or key missing"
			continue
		fi
		if ! printf '%s' "$cert" | base64 -d > "$tmp/$n.cert" 2>/dev/null ||
			! printf '%s' "$key" | base64 -d > "$tmp/$n.key" 2>/dev/null; then
			log "entry $n for $host: not base64"
			continue
		fi
		if ! why=$(usable "$tmp/$n.cert" "$tmp/$n.key"); then
			log "entry $n for $host: $why"
			continue
		fi
		end=$(openssl x509 -in "$tmp/$n.cert" -noout -enddate -dateopt iso_8601 | cut -d= -f2)
		# Main name before SAN, then the later end.
		if [ -z "$best" ] || [ "$main" -gt "$bestmain" ] ||
			{ [ "$main" = "$bestmain" ] && expr "$end" \> "$bestend" >/dev/null; }; then
			best=$n bestmain=$main bestend=$end
		fi
	done < "$tmp/list"
	if [ -z "$best" ]; then
		if [ "$n" = 0 ]; then
			log "Traefik has no certificate for $host yet"
		else
			log "Traefik has no usable certificate for $host; the files stay as they are"
		fi
		return 1
	fi
	sum=$(cat "$tmp/$best.cert" "$tmp/$best.key" | sha256sum | cut -d' ' -f1)
	if [ "$sum" = "$last" ] && [ -s "$dir/cert.pem" ] && [ -s "$dir/key.pem" ]; then
		return 0
	fi
	# chmod before chown: once OwnMail's user owns them, root without
	# CAP_FOWNER may no longer change the mode.
	if ! { chmod 0600 "$tmp/$best.key" && chmod 0644 "$tmp/$best.cert" &&
		chown "$owner" "$tmp/$best.cert" "$tmp/$best.key"; }; then
		log "cannot hand the files over to $owner"
		return 1
	fi
	# The two renames are not one step: OwnMail may read the new key with
	# the old certificate. It then refuses the pair, keeps what it has
	# loaded and reads the files again a minute later.
	if ! { mv -f "$tmp/$best.key" "$dir/key.pem" && mv -f "$tmp/$best.cert" "$dir/cert.pem"; }; then
		log "cannot write to $dir"
		return 1
	fi
	last=$sum
	log "certificate for $host (valid until $bestend) written to $dir"
	return 0
}

# copy: one look in a fresh temporary directory next to the files, removed
# afterwards whatever happened.
copy() {
	tmp=$(mktemp -d "$dir/.new.XXXXXX") || { log "cannot write to $dir"; return 1; }
	look "$tmp"
	rc=$?
	rm -rf "$tmp"
	return $rc
}

if [ "$interval" = 0 ]; then
	copy
	exit $?
fi
trap 'exit 0' TERM INT
while :; do
	copy
	sleep "$interval" &
	wait $!
done
