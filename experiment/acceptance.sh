#!/usr/bin/env bash
# Usage: experiment/acceptance.sh <run-dir> [--current-specs]
# Grade only the submitted implementation. Keep the original and the follow-up probes separate.
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd)
repo=$(git -C "$here" rev-parse --show-toplevel)
run=$(cd "${1:?missing run directory}" && pwd)
source=$(git -C "$repo" rev-parse --verify "$(cat "$run/source-commit")^{commit}")
case ${2:-} in
  '') name=acceptance ;;
  --current-specs) name=probes ;;
  *) echo "unknown option: $2" >&2; exit 2 ;;
esac
acc=$run/$name
log=$acc.log
files=$(git -C "$repo" show "$source:experiment/retained.txt")
[ -d "$run/workspace" ] || exit 2
rm -rf "$acc"
mkdir -p "$acc/cmd"
if [ -d "$run/retained" ]; then
  # Series started between commits can freeze the full input set outside the build workspace.
  for file in $files; do cp -R "$run/retained/$file" "$acc/"; done
else
  git -C "$repo" archive "$source" $files | tar -x -C "$acc"
fi
if [ "$name" = probes ]; then
  rm -rf "$acc/specs" "$acc/ui"
  cp -R "$repo/specs" "$repo/ui" "$acc/"
fi
for part in internal cmd/gc; do
  if [ -d "$run/workspace/$part" ]; then cp -R "$run/workspace/$part" "$acc/$part"; fi
done
cd "$acc"
status=0
if ! go tool templ generate > "$log" 2>&1 || ! go build -o "$acc/gc" ./cmd/gc >> "$log" 2>&1; then
  { echo 'build: FAILED'; head -10 "$log"; } > "$acc.txt"
  status=1
else
  go test -count=1 -timeout="${GC_SPEC_TIMEOUT:-3m}" -json ./specs/ 2>> "$log" |
    python3 -I "$here/results.py" "$log" > "$acc.txt" || status=$?
fi
if [ "$status" -ne 0 ]; then echo 'acceptance: FAILED (see log)' >> "$acc.txt"; fi
cat "$acc.txt"
exit "$status"
