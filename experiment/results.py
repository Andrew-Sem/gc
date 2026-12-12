"""Keep completed subtests even when a sibling hangs and Go never prints the parent report."""

import collections
import json
import re
import sys

results = {}
reports = []
failed_packages = set()
with open(sys.argv[1], "a", encoding="utf-8") as log:
    for line in sys.stdin:
        event = json.loads(line)
        output = event.get("Output", "")
        log.write(output)
        match = re.match(r"\s*feature.go:\d+: ((?:failing|uncovered): .*)", output)
        if match:
            reports.append(match[1])
        name = event.get("Test", "")
        action = event["Action"]
        if action == "fail" and not name:
            failed_packages.add(event["Package"])
        if "/" in name and action in ("run", "pass", "fail", "skip"):
            results[name] = action

for package in sorted(failed_packages):
    print(f"package failed: {package}")
if not results:
    print("No scenarios ran; see build and test output in the log")
    sys.exit(1)
counts = collections.Counter(results.values())
print("build: ok")
print(f"scenarios: {counts['pass']} passed, {counts['fail']} failed, {counts['skip']} skipped")
for name, action in sorted(results.items()):
    if action == "run":
        print(f"unfinished: {name}")
for report in reports:
    print(report)
sys.exit(int(bool(failed_packages) or counts["pass"] != len(results)))
