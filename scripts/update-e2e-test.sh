#!/usr/bin/env bash
# Proves the update an admin starts from the administration, end to end,
# with Docker: OwnMail runs from docker-compose.yml (its data volume, the
# update container with the Docker socket), learns of a newer release, an
# admin starts the update with a password session over the API, and the
# update container pulls the release's image by digest, replaces the
# container, waits for its health check and goes back when it fails.
#
#   scripts/update-e2e-test.sh
#
# Needs Docker with Compose 2.24 or newer, curl and jq. Images are built
# from this checkout with the build tag e2etest (Dockerfile build argument
# GO_TAGS), which lets the update check and the updater read the release
# list and the image repository from the environment
# (internal/updates/source_e2e.go); every check on what they find stays.
# Three versions:
#
#   1.0.0  the running version (tagged <registry>/ownmail:latest, as in
#          docker-compose.yml)
#   1.0.1  a release whose image never becomes healthy (1.0.2 with a health
#          check that always fails): the update goes back to 1.0.0
#   1.0.2  a good release: the update ends with 1.0.2 running
#
# 1.0.1 and 1.0.2 are pushed to a local registry (registry:2 on a loopback
# port) and removed from this machine, so the update pulls them by digest
# from there. A fake release list (busybox httpd) names them with the line
# "Image: <registry>/ownmail@sha256:…" the release workflow writes.
#
# Nothing is published anywhere;
# containers, volumes and the registry are removed at the end, and the
# logs are printed when something fails.
set -euo pipefail
cd "$(dirname "$0")/.."

registry_image=registry:2@sha256:a3d8aaa63ed8681a604f1dea0aa03f100d5895b6a58ace528858a7b332415373
busybox_image=busybox:1.37@sha256:a7dbc319b1438115a207e11930dc4bb3e643dcb3ec0bdd694bb36cd8fad289ec

old=1.0.0 broken=1.0.1 new=1.0.2
run=$$
export COMPOSE_PROJECT_NAME=ownmail-e2e-$run
registry=ownmail-e2e-registry-$run
container=$COMPOSE_PROJECT_NAME-ownmail-1
work=$(mktemp -d)
jar=$work/cookies
repo='' broken_ref='' new_ref=''
compose_up=

compose() { docker compose -f docker-compose.yml -f "$work/override.yml" "$@"; }

cleanup() {
	if [ -n "$compose_up" ]; then compose down -v --remove-orphans >/dev/null 2>&1 || true; fi
	# Containers the updater renamed keep Compose's labels; this catches any
	# it left over.
	docker ps -aq --filter "label=com.docker.compose.project=$COMPOSE_PROJECT_NAME" | xargs -r docker rm -f >/dev/null 2>&1 || true
	docker rm -f "$registry" >/dev/null 2>&1 || true
	for ref in "$repo:latest" "$repo:$broken" "$repo:$new" "$broken_ref" "$new_ref"; do
		[ -n "$repo" ] && [ -n "$ref" ] && docker rmi "$ref" >/dev/null 2>&1 || true
	done
	rm -rf "$work"
}
trap cleanup EXIT

fail() {
	echo "update e2e test: $*" >&2
	if [ -n "$compose_up" ]; then
		echo "--- containers" >&2
		docker ps -a --filter "label=com.docker.compose.project=$COMPOSE_PROJECT_NAME" >&2 || true
		for s in ownmail updater; do
			echo "--- log of $s" >&2
			compose logs --no-color --tail 80 "$s" >&2 || true
		done
		echo "--- log of the OwnMail container" >&2
		docker logs --tail 80 "$container" >&2 || true
	fi
	exit 1
}

step() { echo "--- $*"; }

# base: the web interface's address on this machine. The port changes
# whenever the container is replaced or restarted.
base() {
	local p
	p=$(docker port "$container" 8080/tcp 2>/dev/null | head -n 1) || return 1
	[ -n "$p" ] || return 1
	echo "http://$p"
}

# api METHOD PATH [BODY]: one request to the administration API with the
# session; prints the answer and fails on a status other than 2xx.
api() {
	local b
	b=$(base) || { echo "no address for $container" >&2; return 1; }
	curl -sS --fail-with-body --max-time 30 -b "$jar" -c "$jar" -X "$1" \
		-H 'Content-Type: application/json' -H 'X-Ownmail-Request: 1' \
		${3:+--data "$3"} "$b$2"
}

# wait_healthy: waits until the OwnMail container is healthy and answers.
wait_healthy() {
	local i
	for i in $(seq 1 90); do
		if [ "$(docker inspect -f '{{.State.Health.Status}}' "$container" 2>/dev/null)" = healthy ] &&
			b=$(base) && curl -sf --max-time 5 "$b/api/setup" >/dev/null; then
			return 0
		fi
		sleep 2
	done
	fail "$container did not become healthy"
}

# wait_update VERSION: waits until the update to VERSION has ended and
# prints its result (the "last" of GET /api/updates).
wait_update() {
	local i out
	for i in $(seq 1 150); do
		if out=$(api GET /api/updates 2>/dev/null) &&
			jq -e --arg v "$1" '.last.version == $v and (.in_progress | not) and (.last.state | IN("done", "failed", "rolled_back"))' <<<"$out" >/dev/null; then
			jq -c .last <<<"$out"
			return 0
		fi
		sleep 2
	done
	fail "the update to $1 did not end"
}

# expect WHAT ACTUAL WANTED
expect() {
	[ "$2" = "$3" ] || fail "$1: got '$2', want '$3'"
	echo "ok: $1 = $3"
}

image_version() { docker image inspect -f '{{index .Config.Labels "org.opencontainers.image.version"}}' "$1"; }

# check_running VERSION: the one OwnMail container runs VERSION, healthy,
# says so over the API, and nothing else of the update is left.
check_running() {
	wait_healthy
	expect "version of the running image" "$(image_version "$(docker inspect -f '{{.Image}}' "$container")")" "$1"
	expect "version the server reports" "$(api GET /api/updates | jq -r .version)" "$1"
	expect "health" "$(docker inspect -f '{{.State.Health.Status}}' "$container")" healthy
	expect "OwnMail containers" "$(docker ps -aq --filter "label=com.docker.compose.project=$COMPOSE_PROJECT_NAME" --filter label=com.docker.compose.service=ownmail | wc -l | tr -d ' ')" 1
	expect "containers left by the update" "$(docker ps -aq --filter "name=$container-before-" | wc -l | tr -d ' ')" 0
}

# check_data: what was made before the update is still there.
check_data() {
	expect "domain" "$(api GET /api/mail/domains | jq -r --arg d "$domain" '[.. | objects | select(.domain? == $d)] | length > 0')" true
	expect "mailbox" "$(api GET "/api/mail/domains/$domain/mailboxes" | jq -r --arg id "$mailbox_id" '[.. | objects | select(.id? == $id)] | length')" 1
}

for tool in docker curl jq; do command -v "$tool" >/dev/null || fail "$tool is needed"; done
docker compose version >/dev/null || fail "Docker Compose is needed"

for v in "$old" "$new"; do
	step "building $v (build tag e2etest)"
	docker build -q --build-arg GO_TAGS=e2etest --build-arg VERSION="$v" -t "ownmail-e2e:$v" . >/dev/null
	expect "version of ownmail-e2e:$v" "$(image_version "ownmail-e2e:$v")" "$v"
done

step "local registry"
docker run -d --name "$registry" -p 127.0.0.1::5000 "$registry_image" >/dev/null
repo=localhost:$(docker port "$registry" 5000/tcp | head -n 1 | sed 's/.*://')/ownmail
for i in $(seq 1 30); do
	curl -sf "http://${repo%/ownmail}/v2/" >/dev/null && break
	[ "$i" -lt 30 ] || fail "the registry did not start"
	sleep 1
done

docker tag "ownmail-e2e:$old" "$repo:latest"
docker tag "ownmail-e2e:$new" "$repo:$new"
docker rmi "ownmail-e2e:$old" "ownmail-e2e:$new" >/dev/null
# The broken release: the new build with a health check that always fails.
docker build -q -t "$repo:$broken" - >/dev/null <<EOF
FROM $repo:$new
LABEL org.opencontainers.image.version="$broken"
HEALTHCHECK --interval=2s --timeout=2s --start-period=0s --retries=1 CMD false
EOF

# push VERSION: pushes the release's image and prints its digest reference.
push() {
	docker push -q "$repo:$1" >/dev/null
	local ref
	ref=$(docker image inspect -f '{{range .RepoDigests}}{{println .}}{{end}}' "$repo:$1" | grep "^$repo@sha256:" | head -n 1)
	[ -n "$ref" ] || fail "no digest for $repo:$1"
	echo "$ref"
}
broken_ref=$(push "$broken")
new_ref=$(push "$new")
# Gone from this machine: only the update's pull by digest brings them
# back (layers they share with 1.0.0 stay).
docker rmi "$repo:$broken" "$repo:$new" >/dev/null
for ref in "$broken_ref" "$new_ref"; do
	docker image inspect "$ref" >/dev/null 2>&1 && fail "$ref is still on this machine"
done
echo "releases: $broken_ref $new_ref"

# release VERSION IMAGE: the releases API's answer for a release.
release() {
	jq -n --arg v "$1" --arg img "$2" '{tag_name: ("v" + $v), draft: false, prerelease: false,
		published_at: "2026-12-01T12:00:00Z",
		body: ("## What changed\n\n- an end-to-end test release\n\nImage: " + $img + "\n")}'
}
indent() { sed 's/^/      /'; }

cat >"$work/override.yml" <<EOF
# The end-to-end test's additions to docker-compose.yml (scripts/update-e2e-test.sh).
services:
  ownmail:
    environment:
      OWNMAIL_E2E_RELEASES_API: http://releases:8080/releases
      OWNMAIL_E2E_IMAGE_REPO: $repo
    # Only the web interface, on a free port of this machine.
    ports: !override
      - "127.0.0.1::8080"
  updater:
    environment:
      OWNMAIL_E2E_RELEASES_API: http://releases:8080/releases
      OWNMAIL_E2E_IMAGE_REPO: $repo
  releases:
    image: $busybox_image
    command: ["httpd", "-f", "-p", "8080", "-h", "/srv"]
    networks: [ownmail, updater]
    configs:
      - { source: latest, target: /srv/releases/latest }
      - { source: broken, target: /srv/releases/tags/v$broken }
      - { source: new, target: /srv/releases/tags/v$new }
configs:
  latest:
    content: |
$(release "$new" "$new_ref" | indent)
  broken:
    content: |
$(release "$broken" "$broken_ref" | indent)
  new:
    content: |
$(release "$new" "$new_ref" | indent)
EOF

step "OwnMail $old with the update container (docker-compose.yml)"
export OWNMAIL_IMAGE=$repo:latest OWNMAIL_HOSTNAME=mail.e2e.test OWNMAIL_TLS=internal
compose_up=1
compose up -d --quiet-pull releases ownmail updater || fail "docker compose up failed"
wait_healthy

code=
for i in $(seq 1 60); do
	code=$(docker logs "$container" 2>&1 | sed -n 's/.*setup_code=\([^ ]*\).*/\1/p' | tr -d '"' | head -n 1)
	[ -n "$code" ] && break
	sleep 1
done
[ -n "$code" ] || fail "no setup code in the log"

step "first admin, a domain and a mailbox"
domain=example.test
password=pw-$(head -c 12 /dev/urandom | od -An -tx1 | tr -d ' \n')
api POST /api/setup "$(jq -nc --arg c "$code" --arg p "$password" '{code: $c, email: "admin@example.test", password: $p}')" >/dev/null
api POST /api/mail/domains "{\"domain\": \"$domain\"}" >/dev/null
api POST "/api/mail/domains/$domain/activate" >/dev/null
mailbox_id=$(api POST "/api/mail/domains/$domain/mailboxes" "{\"local_part\": \"anna\", \"password\": \"$password\"}" | jq -r .id)
[ -n "$mailbox_id" ] && [ "$mailbox_id" != null ] || fail "no mailbox id"
check_data

step "the server learns of $new"
for i in $(seq 1 30); do
	info=$(api POST /api/updates/check)
	jq -e '.updater_running' <<<"$info" >/dev/null && break
	[ "$i" -lt 30 ] || fail "the update container is not seen: $info"
	sleep 2
done
expect "newest release" "$(jq -r .latest.version <<<"$info")" "$new"
expect "update available" "$(jq -r .available <<<"$info")" true
expect "how it updates" "$(jq -r .method <<<"$info")" container

old_id=$(docker inspect -f '{{.Id}}' "$container")
old_image=$(docker inspect -f '{{.Image}}' "$container")

step "update to $broken, which never becomes healthy"
api POST /api/updates "{\"version\": \"$broken\"}" >/dev/null
last=$(wait_update "$broken")
echo "$last"
expect "result" "$(jq -r .state <<<"$last")" rolled_back
check_running "$old"
expect "container after going back" "$(docker inspect -f '{{.Id}}' "$container")" "$old_id"
expect "$repo:latest after going back" "$(docker image inspect -f '{{.Id}}' "$repo:latest")" "$old_image"
check_data

step "update to $new"
api POST /api/updates "{\"version\": \"$new\"}" >/dev/null
last=$(wait_update "$new")
echo "$last"
expect "result" "$(jq -r .state <<<"$last")" "done"
expect "updated from" "$(jq -r .from <<<"$last")" "$old"
check_running "$new"
new_id=$(docker inspect -f '{{.Id}}' "$container")
[ "$new_id" != "$old_id" ] || fail "the container was not replaced"
docker inspect "$old_id" >/dev/null 2>&1 && fail "the old container $old_id is still there"
echo "ok: the old container is gone"
expect "image of the new container" "$(docker inspect -f '{{.Config.Image}}' "$container")" "$repo:latest"
expect "$repo:latest" "$(docker image inspect -f '{{.Id}}' "$repo:latest")" "$(docker inspect -f '{{.Image}}' "$container")"
expect "digest of the new image" "$(docker image inspect -f '{{range .RepoDigests}}{{println .}}{{end}}' "$repo:latest" | grep -c "^$new_ref\$")" 1
expect "update available" "$(api GET /api/updates | jq -r .available)" false
check_data

step "docker compose up keeps the updated container"
compose up -d releases ownmail updater || fail "docker compose up failed"
expect "container after docker compose up" "$(docker inspect -f '{{.Id}}' "$container")" "$new_id"
check_running "$new"

echo "update e2e test passed: $old -> $broken (went back) -> $new"
