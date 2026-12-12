# Method

Behavior is defined by contracts (`specs/*.md`) and executable specs (`specs/*_test.go`). The
application is replaceable: an agent can rebuild `internal/` and `cmd/gc` from them.

## What the rebuild experiments showed

The early series gave ten agents, five Codex and five Claude, the same inputs and asked them to build
`internal/` and `cmd/gc` from scratch (`experiment/`).

| Series | Agent got | Result |
|---|---|---|
| October | PRD and architecture | 4–7 of 78 hidden scenarios |
| October | plus text contracts | 10 of 78 |
| October | plus executable specs | 78 of 78, ten of ten builds |
| 3, November | contracts and specs | 10 of 10 green, yet hidden probes failed 2 to 12 of 16 per build |
| 4, November | contracts and specs, with the probes' behavior written into them | 10 of 10 green; 2 of 230 hidden probe checks failed |
| 5, November | the same contracts, no executable specs | 169–211 of 295 hidden scenarios as written, 212–229 with the builds' own names; 4 of 400 probe checks failed |

What this means:

- Detailed contracts carry behavior almost as well as executable specs. Most of what series 5
  failed was names the contracts leave open: form fields, routes, HTML hooks. The October gap
  was probably mostly names too.
- Executable specs fix those names, so independent parts fit together, and they leave fewer rare
  breakages: a panic on a `null` answer and a stop that hangs on an open stream appeared without
  them.
- The contracts in series 5 grew out of work with specs and probes. The series does not show that
  such contracts can be written without them.
- A green build is not proof: series 3 passed every scenario and still broke promises. Probe
  each promise the contract makes with hidden checks the builder did not see.
- Reviewer verdicts are unreliable: two reviewers often disagreed, and a build both called a
  success failed 12 probes. Reviewers are useful for finding cases to probe, not for judging.
- A build takes 10 to 33 minutes.

## Series 6: what green specs missed (2026-12-12)

Three independent runs of GPT-6.3 Astra (high, priority) started without the application at
`858c857`. C and C2 got the contracts, executable scenarios and shared files. D got the text
contracts, architecture, shared types and UI, in-memory journal and Go port signatures, but no
scenarios. D used the refreshed file list and signatures in `experiment/arms/`; the old list
predated six contract files. The agents worked in separate directories, not an access-controlled
sandbox. Protected input hashes matched; there was no CLI trace to audit external reads.

| Build | Original 796 scenarios | Follow-up 837 scenarios |
|---|---:|---:|
| C | 796 passed | 819 passed, 18 failed |
| C2 | 796 passed | 814 passed, 23 failed |
| D | 596 passed, 200 failed | 660 passed, 177 failed |

Each grading pass copied only `internal/` and `cmd/gc/` onto a clean set of inputs. The first
used the source commit's tests; the second used `experiment/acceptance.sh <run-dir> --current-specs`
with the expanded suite. No skipped scenarios. The second suite also strengthens existing checks
and changes fixtures; it is not just 41 new tests in isolation.

Both C builds missed the same 18 cases, including removal of branch protection during a retry,
disconnect during admission, cancellation while writing an approval, overlapping first-login saves,
an invalid UTF-8 fact, and an agent exiting while a child held its output open. All three builds
flagged ambiguity in the prose; the PRD now separates merge eligibility from display of checks.

Failures count scenarios, not distinct bugs. In D, 71 original failures were in repository
connection and 54 in agent runs. An unpinned form field or an equivalent Git invocation that the
fake did not model could break many scenarios at once. Five of D's failed agent scenarios passed
unchanged when run with local Git instead of the Git fake. In the follow-up suite, teaching the
fake equivalent Git commands and respecting the configured Git directory turned 49 failures into
passes (611 to 660) without editing D or changing any assertions. The original scores above
remain unchanged. The numbers are not a percentage of working product functionality.

## Series 7: two new builds from the expanded contracts (2026-12-12)

Two more GPT-6.3 Astra runs (high, priority) started without the application. This time the
frozen inputs were the 837-scenario working tree, not the 796-scenario source commit. C saw
those tests; D saw the text contracts and the same supporting files and Go ports as in series 6,
without tests. Both built successfully. Input hashes matched and no unexpected files remained.
Separate directories and instructions were the isolation boundary; neither a sandbox nor a trace
verified what the agents read.

| Build | Frozen 837 | Follow-up 876 |
|---|---:|---:|
| C | 837 passed | 777 passed, 99 failed |
| D | 648 passed, 187 failed, 2 unfinished | 650 passed, 224 failed, 2 unfinished |

Grading used only the submitted `internal/` and `cmd/gc/` on clean inputs. The follow-up
replaced both `specs/` and the shared `ui/`. It added 39 scenarios and strengthened existing
assertions. C passed 12 of the 39 new cases; 72 pre-existing cases now failed. Of the 99
failures, 88 were in UI-related suites. The other 11 were new merge cases, including older
PR reads, a retarget during check collection and a check page mixing different heads.

Three measurement problems surfaced in D:

- The fake required an explicit `--single-branch` even for `git clone --depth 1`. Five affected
  scenarios passed with local Git and a fake HTTP server. Accepting either spelling in the fake
  raised the follow-up score from 598 to 650, with no change to assertions or application code.
- A diagnostic overlay converting top-level time fields to UTC before comparing Go values moved
  83 more cases from failing to passing in each suite. This strips monotonic clock readings and
  normalizes location, not the instant. The table keeps the strict original comparison. Fact
  comparison in `framework/spec` now compares `time.Time` values by instant (`Time.Equal`).
- Two disconnect-during-approval cases stalled for three minutes: a handler blocked on a mutex
  while its holder slept on the virtual clock. This does not establish a production deadlock.
  A separate run excluding just those two cases confirmed the other counts. Grading now reads
  `go test -json` events so completed siblings survive a timeout, lists unfinished cases by name
  and returns failure. A 20-second repeat reproduced the counts. The default is three minutes;
  `GC_SPEC_TIMEOUT` overrides it for the grading command only. `WhenRunningWithSlowApproval` now
  pauses on a channel after the virtual sleep so handlers using `sync.Mutex` do not freeze
  `synctest` time.

## Running the specs

`just spec` runs all the scenarios every time. It keeps compiled test binaries under `bin/spec/`
so Go can reuse an unchanged executable, not an earlier result. `just spec 'TestRunAgent/a_refused'`
selects a scenario using Go's test filter. A filtered run only reports selected coverage.

Seven alternating pairs of full runs on an M2 Max (Go 1.27.1), after one warm-up per version,
took a median 4.129 s at `858c857` and 2.437 s in the expanded suite. Ranges were 3.606–8.372 s
and 2.329–2.693 s respectively. These are local wall times including generation and build, not a
CI budget or a cold-build claim. The first run after changing Go code still has to link.

Repeating the same seven-pair measurement from 837 to 876 scenarios gave 2.469 s and 2.531 s
respectively (ranges 2.381–2.788 s and 2.421–2.640 s). The second pass added coverage without
another measurable speedup. It also improved replay on large journals, a different workload.

## Practice

- Two model families read contracts differently; review every attempt with both.
- An ambiguity shows up as two families disagreeing; settle it in the contract.
- Decisions shared by all pages belong in `ui`, not in each feature.
- Fakes run in memory and time is virtual where possible, so specs stay fast.
- A probe that finds a real breakage becomes an ordinary scenario.

Run an experiment with `experiment/series.sh`; see the scripts for details.
