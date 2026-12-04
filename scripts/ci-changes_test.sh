#!/usr/bin/env bash
# Tests for scripts/ci-changes.sh. Run: scripts/ci-changes_test.sh
set -euo pipefail
cd "$(dirname "$0")/.."

fail=0
check() {
	local name=$1 want=$2 input=$3 got
	got=$(printf '%b' "$input" | scripts/ci-changes.sh | tr '\n' ' ')
	if [ "$got" != "$want" ]; then
		echo "FAIL $name: got '$got', want '$want'"
		fail=1
	fi
}

check "everything" "go=true web=true backup=true " 'all\n'
check "nothing" "go=false web=false backup=false " ''
check "docs only" "go=false web=false backup=false " 'docs/Usage.md\ndocs/images/a.png\n.okf/log.md\nREADME.md\n'
check "web only" "go=false web=true backup=false " 'web/src/App.tsx\nweb/package.json\n'
check "Go code" "go=true web=false backup=false " 'internal/control/auth.go\n'
check "Go next to docs" "go=true web=false backup=false " 'docs/Usage.md\ninternal/api/api.go\n'
check "embedded web interface" "go=true web=true backup=false " 'internal/webui/embed.go\n'
check "Go version" "go=true web=true backup=true " 'go.mod\n'
check "this workflow" "go=true web=true backup=true " '.github/workflows/ci.yml\n'
check "scripts" "go=true web=false backup=false " 'scripts/wiki.sh\n'
check "unknown file" "go=true web=false backup=false " 'Makefile\n'
check "backup code" "go=true web=false backup=true " 'internal/backup/target/s3.go\n'
check "other workflow" "go=true web=false backup=false " '.github/workflows/image.yml\n'

[ "$fail" = 0 ] && echo "ok"
exit "$fail"
