#!/bin/sh
# Tests ownmail-traefik-certs inside the image, run the way
# deploy/coolify/docker-compose.yml runs it (root, no capability but CHOWN, no network,
# read-only, no-new-privileges), against acme.json files with bad and good
# entries. Needs Docker.
#
#   docker build -t ownmail:test . && deploy/coolify/traefik-certs_test.sh ownmail:test
set -eu

image=${1:-ownmail:test}
work=$(mktemp -d)
vol=ownmail-certs-test-$$
fail=0
trap 'docker volume rm -f "$vol" >/dev/null 2>&1; rm -rf "$work"' EXIT

# Fixtures, made inside the image (it has openssl and jq): one acme.json
# per case in $work. Serials name the certificates.
docker run --rm -i --user "$(id -u):$(id -g)" --entrypoint sh -v "$work:/w" "$image" -s <<'EOF'
set -eu
cd /w
gen() { # name host serial [not_before not_after]
	if [ $# -ge 5 ]; then dates="-not_before $4 -not_after $5"; else dates="-days 90"; fi
	# shellcheck disable=SC2086
	openssl req -x509 -newkey ec -pkeyopt ec_paramgen_curve:P-256 -nodes -keyout "$1.key" -out "$1.crt" \
		-subj "/CN=$2" -addext "subjectAltName=DNS:$2" -set_serial "$3" $dates 2>/dev/null
	base64 -w 0 "$1.crt" > "$1.crt.b64"; base64 -w 0 "$1.key" > "$1.key.b64"
}
gen good mail.example.test 1001 20250101000000Z 20990101000000Z
gen later mail.example.test 1002 20250101000000Z 20991231000000Z
gen expired mail.example.test 1003 20200101000000Z 20200201000000Z
gen other other.example.test 1004
gen wild '*.example.test' 1005
openssl req -x509 -newkey ec -pkeyopt ec_paramgen_curve:P-256 -nodes -keyout san.key -out san.crt \
	-subj "/CN=www.example.test" -addext "subjectAltName=DNS:www.example.test,DNS:mail.example.test" \
	-set_serial 1006 -not_before 20250101000000Z -not_after 20991231235959Z 2>/dev/null
base64 -w 0 san.crt > san.crt.b64; base64 -w 0 san.key > san.key.b64

e() { # main cert-b64-file key-b64-file [sans]
	jq -n --arg m "$1" --rawfile c "$2" --rawfile k "$3" --arg s "${4:-}" \
		'{domain: {main: $m, sans: ($s | split(",") | map(select(. != "")))}, certificate: $c, key: $k, Store: "default"}'
}
store() { jq -s '{letsencrypt: {Account: {Email: "x"}, Certificates: .}}'; }
H=mail.example.test
e $H good.crt.b64 good.key.b64 | store > good.json
jq -n --rawfile c good.crt.b64 '{letsencrypt: {Certificates: [{domain: {main: "mail.example.test"}, certificate: $c}]}}' > nokey.json
jq -n --rawfile c good.crt.b64 '{letsencrypt: {Certificates: [{domain: {main: "mail.example.test"}, certificate: $c, key: null}]}}' > nullkey.json
jq -n --rawfile c good.crt.b64 '{letsencrypt: {Certificates: [{domain: {main: "mail.example.test"}, certificate: $c, key: "%%%not-base64%%%"}]}}' > notb64.json
jq -n --rawfile c good.crt.b64 '{letsencrypt: {Certificates: [{domain: {main: "mail.example.test"}, certificate: $c, key: "aGVsbG8K"}]}}' > notpem.json
e $H good.crt.b64 later.key.b64 | store > mismatch.json
e $H expired.crt.b64 expired.key.b64 | store > expired.json
e $H other.crt.b64 other.key.b64 | store > wronghost.json
e '*.example.test' wild.crt.b64 wild.key.b64 | store > wildcard.json
echo 'not json' > broken.json
{ e $H good.crt.b64 good.key.b64; e $H later.crt.b64 later.key.b64; e $H expired.crt.b64 expired.key.b64; } | store > newest.json
{ e www.example.test san.crt.b64 san.key.b64 "$H"; e $H good.crt.b64 good.key.b64; } | store > mainfirst.json
{ e $H good.crt.b64 later.key.b64; e www.example.test san.crt.b64 san.key.b64 "$H"; } | store > sanfallback.json
EOF

# run CASE: the helper once against $work/CASE.json; prints its exit code.
# HOST is OWNMAIL_HOSTNAME (default MAIL.example.test).
run() {
	set +e
	docker run --rm --user 0:0 --network none --read-only --cap-drop ALL --cap-add CHOWN \
		--security-opt no-new-privileges:true --entrypoint /usr/local/bin/ownmail-traefik-certs \
		-e OWNMAIL_HOSTNAME="${HOST:-MAIL.example.test}" -e INTERVAL=0 \
		-v "$work/$1.json:/traefik/acme.json:ro" -v "$vol:/certs" "$image" 2>"$work/log"
	rc=$?
	set -e
	sed 's/^/    /' "$work/log"
	echo "$rc"
}

# state: serial of /certs/cert.pem, owners and modes of the files.
state() {
	docker run --rm --user 0:0 --network none --entrypoint sh -v "$vol:/certs:ro" "$image" -c '
		[ -e /certs/cert.pem ] || { echo none; exit; }
		ser=$(openssl x509 -in /certs/cert.pem -noout -serial | cut -d= -f2)
		ok=no; [ "$(openssl x509 -in /certs/cert.pem -noout -pubkey)" = "$(openssl pkey -in /certs/key.pem -pubout)" ] && ok=yes
		echo "$ser $(stat -c "%u:%g %a" /certs/cert.pem) $(stat -c "%u:%g %a" /certs/key.pem) match=$ok left=$(ls -A /certs | grep -c "^\.new" || true)"'
}

check() { # name want-rc want-state
	echo "--- $1"
	got_rc=$(run "$1" | tee /dev/stderr | tail -n 1)
	got=$(state)
	if [ "$got_rc" = "$2" ] && [ "$got" = "$3" ]; then
		echo "ok   $1: exit $got_rc, $got"
	else
		echo "FAIL $1: exit $got_rc (want $2), state '$got' (want '$3')"
		fail=1
	fi
}

GOOD="03E9 10001:10001 644 10001:10001 600 match=yes left=0" # serial 1001
LATER="03EA 10001:10001 644 10001:10001 600 match=yes left=0" # serial 1002
SAN="03EE 10001:10001 644 10001:10001 600 match=yes left=0"   # serial 1006

# Bad stores on an empty volume: nothing is written, exit 1.
for c in nokey nullkey notb64 notpem mismatch expired wronghost wildcard broken; do
	check "$c" 1 none
done
check good 0 "$GOOD"
# Bad stores after a good one: the good pair stays.
for c in nokey nullkey notb64 notpem mismatch expired wronghost broken; do
	check "$c" 1 "$GOOD"
done
check newest 0 "$LATER"
# The name given as a URL, as Coolify shows it: the same certificate.
HOST=https://Mail.example.test/ check newest 0 "$LATER"
check mainfirst 0 "$GOOD"
check sanfallback 0 "$SAN"

if [ "$fail" = 0 ]; then echo "all passed"; else echo "some failed"; exit 1; fi
