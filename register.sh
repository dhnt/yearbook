#!/usr/bin/env bash
# Register `bashy yearbook` (command + skill) in your bashy.
set -euo pipefail
export BASHY_HINTS=off
here=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
runner=${BASHY_BIN:-bashy}
guide=$("$runner" --bashsharp "$here/yearbook.bsh" --skill)
"$runner" commands add yearbook --force \
  --set "exec.0=$runner" --set exec.1=--bashsharp --set "exec.2=$here/yearbook.bsh" \
  --set synopsis='Year in review from local git history; every card private until you approve' \
  --set "long=$guide" --set group=knowledge \
  --set effects.0=read --set effects.1=write
tmp=$(mktemp -d)
trap 'rm -rf "${tmp:?}"' EXIT
printf '%s\n' "$guide" > "$tmp/SKILL.md"
"$runner" skill add "$tmp" --force
echo 'Registered yearbook: run `bashy yearbook --help`.'
