#!/usr/bin/env bash
# Tests for scripts/wiki.sh on the real docs/. Run: scripts/wiki_test.sh
set -uo pipefail
cd "$(dirname "$0")/.." || exit 1
fails=0
out=$(mktemp -d)
trap 'rm -rf "$out"' EXIT

mkdir -p "$out/.git" && touch "$out/.git/keep" "$out/Stale.md"
if ! scripts/wiki.sh "$out" ownlabs-dev/ownmail main; then
  echo "FAIL  scripts/wiki.sh exited with an error"
  exit 1
fi

check() { # check <description> <command...>
  local what=$1
  shift
  if "$@"; then echo "ok    $what"; else echo "FAIL  $what"; fails=$((fails + 1)); fi
}
has() { grep -qF -- "$2" "$out/$1"; }
lacks() { ! grep -qE -- "$2" "$out"/$1; } # $1 may be a glob

check "README.md becomes Home.md" test -f "$out/Home.md"
check "no README.md in the wiki" test ! -e "$out/README.md"
check "every page is copied" test "$(ls docs/*.md | wc -l)" -eq "$(ls "$out"/*.md | grep -vc '/_')"
check "images are copied" test -f "$out/images/dns.png"
check "old pages are removed" test ! -e "$out/Stale.md"
check "the wiki's .git stays" test -f "$out/.git/keep"
check "links between pages lose .md" has Home.md "[Docker](Docker)"
check "anchors stay" has Backups.md "](Usage#"
check "links out of docs/ go to the repository" has Home.md "](https://github.com/ownlabs-dev/ownmail/blob/main/CONTRIBUTING.md)"
check "folders go to the tree" has Home.md "](https://github.com/ownlabs-dev/ownmail/tree/main/docs/images/)"
check "no relative links out of docs/ remain" lacks "*.md" '\]\(\.\./'
check "no links to .md pages remain" lacks "*.md" '\]\([A-Za-z-]+\.md(#|\))'
check "the sidebar lists the pages" has _Sidebar.md "- [Backups](Backups)"
check "the sidebar links Home" has _Sidebar.md "[Home](Home)"
check "the footer says where to edit" has _Footer.md "/tree/main/docs"

# Every page link points at a page that exists.
missing=$(grep -ohE '\]\([A-Za-z][A-Za-z-]*(#[^)]*)?\)' "$out"/*.md | sed -E 's/^\]\(//; s/[#)].*//' | sort -u |
  while read -r p; do [ -f "$out/$p.md" ] || echo "$p"; done)
check "page links resolve${missing:+ (missing: $missing)}" test -z "$missing"

if [ "$fails" -gt 0 ]; then
  echo "$fails failed"
  exit 1
fi
echo "all passed"
