#!/bin/sh
# Proves an update: the previous release gets data through its real
# interfaces, the new build runs on the same data directory and checks it,
# and a backup the previous release made is restored with the new build and
# checked (internal/upgradetest, build tag upgrade). Needs Docker and Go.
#
#   docker build -t ownmail:test .
#   scripts/upgrade-test.sh ghcr.io/ownlabs-dev/ownmail:0.5.1 ownmail:test
#
# The containers run with a self-signed certificate, without update checks,
# and publish their ports on 127.0.0.1 only. Everything is removed at the
# end; the containers' logs are printed when something fails.
set -eu

old=${1:?usage: scripts/upgrade-test.sh OLD_IMAGE NEW_IMAGE}
new=${2:?usage: scripts/upgrade-test.sh OLD_IMAGE NEW_IMAGE}
cd "$(dirname "$0")/.."

run=$$
name=ownmail-upgrade-$run
data=ownmail-upgrade-data-$run
restored=ownmail-upgrade-restored-$run
backups=ownmail-upgrade-backups-$run
work=$(mktemp -d)
export UPGRADE_STATE="$work/state.json" UPGRADE_BACKUP_DIR=/backups/place

cleanup() {
	docker rm -f "$name" >/dev/null 2>&1 || true
	docker volume rm -f "$data" "$restored" "$backups" >/dev/null 2>&1 || true
	rm -rf "$work"
}
trap cleanup EXIT

fail() {
	echo "upgrade test: $*" >&2
	echo "--- log of the running container" >&2
	docker logs "$name" 2>&1 | tail -n 80 >&2 || true
	exit 1
}

# start IMAGE VOLUME: runs the server on VOLUME and sets the addresses the
# test uses.
start() {
	docker rm -f "$name" >/dev/null 2>&1 || true
	docker run -d --name "$name" \
		-v "$2:/data" -v "$backups:/backups" \
		-e OWNMAIL_HOSTNAME=mail.upgrade.test -e OWNMAIL_TLS=internal \
		-e OWNMAIL_UPDATE_CHECK=false \
		-e OWNMAIL_TRUSTED_PROXIES=10.0.0.0/8,172.16.0.0/12,192.168.0.0/16,127.0.0.0/8 \
		-p 127.0.0.1::8080 -p 127.0.0.1::25 -p 127.0.0.1::993 \
		"$1" >/dev/null
	UPGRADE_HTTP=http://$(docker port "$name" 8080/tcp | head -n 1)
	UPGRADE_SMTP=$(docker port "$name" 25/tcp | head -n 1)
	UPGRADE_IMAPS=$(docker port "$name" 993/tcp | head -n 1)
	export UPGRADE_HTTP UPGRADE_SMTP UPGRADE_IMAPS
}

# stop: stops the server the way docker compose down does.
stop() {
	docker stop -t 60 "$name" >/dev/null
	docker rm "$name" >/dev/null
}

# phase NAME: runs one phase of internal/upgradetest.
phase() {
	echo "--- $1"
	go test -tags upgrade -count=1 -timeout 15m -run "^Test$1\$" -v ./internal/upgradetest || fail "$1 failed"
}

for v in "$data" "$restored" "$backups"; do docker volume create "$v" >/dev/null; done
# The place for backups, writable by the server's user.
docker run --rm --user 0:0 --entrypoint sh -v "$backups:/backups" "$new" \
	-c 'mkdir -p /backups/place && chown 10001:10001 /backups/place'

echo "--- previous release: $old"
start "$old" "$data"
i=0
until UPGRADE_SETUP_CODE=$(docker logs "$name" 2>&1 | sed -n 's/.*setup_code=\([^ ]*\).*/\1/p' | tr -d '"' | head -n 1) && [ -n "$UPGRADE_SETUP_CODE" ]; do
	i=$((i + 1))
	[ "$i" -lt 60 ] || fail "the previous release printed no setup code"
	sleep 1
done
export UPGRADE_SETUP_CODE
phase Before
stop

echo "--- new build: $new"
start "$new" "$data"
phase After
stop

echo "--- restoring the previous release's backup with the new build"
# shellcheck disable=SC1091
. "$UPGRADE_STATE.env"
docker run --rm --entrypoint sh -v "$backups:/backups" -v "$restored:/data" \
	-e OWNMAIL_BACKUP_RECOVERY_KEY="$OWNMAIL_BACKUP_RECOVERY_KEY" -e SNAPSHOT="$SNAPSHOT" "$new" -c '
		umask 077
		printf "{\"type\": \"local\", \"dir\": \"/backups/place\"}\n" > /tmp/target.json
		ownmail restore -list -data /data -target /tmp/target.json
		ownmail restore -data /data -target /tmp/target.json -snapshot "$SNAPSHOT"' ||
	fail "the restore failed"
start "$new" "$restored"
phase Restored
stop

echo "upgrade test passed: $old -> $new"
