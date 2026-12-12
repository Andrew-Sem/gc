#!/usr/bin/env bash
# Usage: experiment/verify.sh <run-dir>
# Checks protected files, writes outside allowed paths, the project checks, and the trace.
set -uo pipefail
run=$(cd "${1:?missing run directory}" && pwd) || exit 2
ws=$run/workspace
[ -d "$ws" ] || exit 2
status=0
report() { echo "$1"; [ "$2" = ok ] || status=1; }

if (cd "$ws" && shasum -a 256 --quiet -c "$run/protected.sha256" >/dev/null 2>&1); then
  report "protected files: unchanged" ok
else
  report "protected files: CHANGED $(cd "$ws" && shasum -a 256 --quiet -c "$run/protected.sha256" 2>&1 | tr '\n' ' ')" fail
fi

if [ -d "$ws/.git" ] && changes=$(git -C "$ws" status --porcelain --no-renames --untracked-files=all); then
  outside=$(printf '%s\n' "$changes" | cut -c4- | grep -vE '^(internal/|cmd/gc/|ui/static/app\.css$)' || true)
  if [ -z "$outside" ]; then report "writes: only implementation and generated CSS" ok; else report "writes outside allowed paths: $outside" fail; fi
else
  report "writes: cannot inspect workspace git status" fail
fi

if (cd "$ws" && just check > "$run/check.log" 2>&1); then report "just check: pass" ok; else report "just check: FAIL (see check.log)" fail; fi
if [ ! -d "$ws/specs/extensions" ]; then
  echo "just spec: not supplied; grade the separate acceptance copy"
elif (cd "$ws" && just spec > "$run/spec.log" 2>&1); then report "just spec: pass" ok; else report "just spec: FAIL (see spec.log)" fail; fi
if [ -f "$run/spec.log" ]; then grep -E "uncovered:" "$run/spec.log" | sed 's/^ */coverage /'; fi

name=$(basename "$run")
if [ ! -s "$run/trace.jsonl" ]; then
  report "trace: missing or empty; cannot check isolation" fail
else
  suspicious=$(grep -oE "(/Projects/my/(garbage-collector|gc)(/|[^A-Za-z0-9._-]|$)|gc-rebuilds/[A-Za-z0-9._-]+)" "$run/trace.jsonl" | grep -vxF "gc-rebuilds/$name" | sort -u | head -20 || true)
  if [ -z "$suspicious" ]; then report "trace: no other copies of the project mentioned" ok; else report "trace: mentions other copies, review: $suspicious" fail; fi
fi

exit $status
