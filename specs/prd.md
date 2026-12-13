# Garbage Collector — PRD

Event-driven control plane over the PR lifecycle: ingesting facts from GitHub, an event journal,
a decision layer, effects.

Six scenarios in two groups. The system runs two on its own; a human runs four in the admin.
Before any of them, the operator sets `gc` up in the browser: an admin login, a GitHub App that
`gc` creates on GitHub, and an OpenAI key. Details: the [setup contract](setup.md).
Human scenarios are carried out through admin pages: a form is submitted over HTTP, and the
server responds with HTML. Calling internal functions directly does not count as implementing a
scenario.

Each feature's contract details its scenario. Where the PRD and a contract differ, the contract
is right.

## The system works by two rules

1. **Hourly wake-up** — for each connected repository whose pace has come due, start one run
   if no run is working there and the number of open PRs is below the limit.
2. **Every 6 hours** — before those decisions, refresh each connected repository's open PRs.
   Where merging is on, merge eligible PRs and record why the others cannot merge.

**We do not fix or close PRs.** A PR that cannot be merged waits for a human: they fix it, merge
it, or close it, and the screen shows why it is stuck. We do not rerun CI: a flaky test will
sometimes eat good work, and reruns would bring attempt counters into the system.

A stuck PR keeps its place until it is merged or closed, so a repository full of stuck PRs
gets no new ones: the system becomes quieter, not noisier.

---

## 1. Start new work

**Trigger:** a wake-up when the repository is due, or the operator pressing "Run now". Saving a
new pace starts a new interval. A manual request does not move the schedule. A pace of zero means
manual requests only.

**Admission checks, in order:**

1. If this repository has an `AgentRunStarted` without its `AgentRunFinished`, write
   `AdmissionDeclined` with that run's number as `Running`, even if the repository is also full.
2. Otherwise, count this repository's open PRs in the journal. If the count is at or above the
   limit, write `AdmissionDeclined` with the count and limit.
3. Otherwise, write `AdmissionApproved` and start one run. The approval captures the OpenAI Base
   URL, model, reasoning effort, and where to put the report. Changes during the run apply only to
   later decisions.

**Approval does not reserve a slot.** We count PRs with `PrCreated` in the journal unless their
latest `PrStateChanged` says they are closed. Admission does not ask GitHub for this count.
If the 13:00 run is still working at 14:00, the 14:00 decision declines because of that run,
not because of a reserved slot. If the run finishes without a PR, the next decision can approve
again with the same open count.

Codex looks for a change; `gc` opens a PR if there is one. A run can also finish without a PR,
including when it fails. Details: the [open pull requests contract](open-pull-requests.md).

## 2. Bring a PR to merge

**Trigger:** a sweep every six hours, or "Sweep now" for one repository. Even with merging off
(the default), `gc` reads the PRs and observes their checks. A closed PR frees its place and
gets no merge decision.

**The merge gate** uses the current PR and its base branch on GitHub. With merging on, a missing
PR or base branch response means a decline. An open PR must not be a draft, its base must have
required checks, and GitHub must report `mergeable: true` and a `mergeable_state` of `clean`,
`unstable`, or `has_hooks`. If GitHub is still computing mergeability, `gc` retries as the
[merge contract](merge-pull-requests.md) specifies.

**The checks display is separate from the gate.** A full observation needs both the required
checks from branch protection and all check-run attempts for the head. If either read fails or
there are more than 100 runs, the lookup writes neither `CheckRunStateChanged` nor
`RequiredChecksObserved`.
A failed or partial check-run read does **not** prevent a merge when the PR and base branch pass
the gate. A missing base branch does: `gc` cannot establish that any checks are required.

**If approved:** `MergeApproved` records the head SHA. `gc` asks GitHub to squash-merge only
that SHA and rereads the PR on success. A failed merge writes `MergeFailed`.
**If declined:** `MergeDeclined` records the reason.

## 3. Connect a repository

garbage-collector acts on GitHub as a GitHub App, so its PRs and commits come from the app, not
from a person. `gc` creates the app on GitHub from the setup page, with the permissions and events
it needs, and keeps the app's ID, private key, and webhook secret; the operator installs it on the
repositories it may work on. The app writes contents and pull requests and reads metadata, checks,
and branch protection. It is not
given the workflows permission, so it cannot push workflow files even by mistake.

The operator chooses which of those repositories garbage-collector works with: a form checks that
the app is installed on the repository and writes `RepositoryConnected`; a button next to each
repository writes `RepositoryDisconnected`. Past facts stay in the journal; nobody touches or
closes open PRs. Details: the [connect contract](connect-repository.md) and the
[launch contract](launch.md).

The app's webhook, for `pull_request` and `check_run` events, points at one path and is signed
with the instance's webhook secret, so a repository needs no webhook of its own. Webhooks keep the "why is the PR stuck" screen fresh; a missing webhook does not break
merging, since the sweep requests evidence itself. Details: the
[webhook contract](receive-webhooks.md).

## 4. Configure the OpenAI key and Base URL

The operator enters the OpenAI key on the setup page; it is never shown again. Codex runs as a
process with the key in its own environment and its own `CODEX_HOME`.

Only the fact that the key was saved goes into the journal, never the key or the contents of
`auth.json` — the journal is forever. The key itself lives in the secret store, encrypted.

The OpenAI Base URL is an optional setting. A non-empty value is normalized as an absolute
HTTP(S) URL without credentials, query, or fragment. An empty value means the official OpenAI
endpoint. The value in effect at approval is saved in the task's immutable snapshot and passed
to Codex; a later change affects only future tasks.

## 5. Configure pace and thresholds

Settings live on two levels:

| Level | What is configured |
|---|---|
| Instance | optional OpenAI Base URL, model, reasoning effort |
| Repository | how often we open PRs, maximum open, whether we merge, where to put the report |

A settings change does not start a run or close a PR. Lower the limit from 12 to 5 while 9 are
open and no new run is approved until fewer than 5 are open.

There are no roles: the instance has one owner.

## 6. Understand why a PR is stuck

This scenario is the reason for having our own screen. It shows the chain:

```
what is known  →  what was decided  →  why exactly  →  what next
```

The screen shows the last merge decision (or that merging is off) separately from the live
checks. It recomputes the checks from the latest full observation for the **current head** and
the latest matching attempts, including webhook updates. An incomplete lookup does not erase that
observation. Without one for this head, the checks read "unknown". Details: the
[pull requests page](pull-requests-page.md).

The screen refreshes on its own, without reloading the page by hand: the list polls the server
and replaces its HTML fragment.

---

## Facts

The formal types in `specs/contract` are the source of truth. Here are meaning and boundaries.

### Observations from GitHub

| Fact | When it occurs |
|---|---|
| `PrStateChanged` | We saw a PR snapshot, not older than the known one, that differs from it. Carries head, target branch, draft, open, merged, mergeable, creation and update dates. |
| `CheckRunStateChanged` | We saw a newer check run state. Carries raw data: id, required identity, status, conclusion, and times. Whether it is required is not derived from the webhook. |
| `RequiredChecksObserved` | We obtained the required checks and all attempts for one PR and head. This fact lists the requirements; the attempts have their own facts. |

`PrStateChanged` and `CheckRunStateChanged` are emitted only for our PRs and only if the
observation is not older than the known one. The delivery ID drops an exact duplicate at intake,
`updatedAt` protects against late delivery of an old state, and comparing snapshots protects
against a duplicate in content.

Webhook observations update the checks display. Neither they nor `RequiredChecksObserved`
replace GitHub's merge state in the merge decision.

### Our decisions and work results

| Fact | When it occurs |
|---|---|
| `PrCreated` | `gc` opened a PR. Carries repository and number. Triggers reconciliation. |
| `AgentRunStarted` | Admission started an agent run. Carries the run number, repository, and start time. |
| `AgentRunFinished` | A run ended. Carries the run number, repository, end time, outcome, token usage, and the PR number, explanation, or failure reason as applicable. |
| `RunRequested` | The operator pressed "Run now" for a repository; its decision is made at once instead of at the wake-up. |
| `SweepRequested` | The operator pressed "Sweep now" for a repository; its sweep runs at once instead of at the 6-hour tick. |
| `AdmissionApproved` | A run was approved with the OpenAI Base URL, model, reasoning effort, and report placement in effect at the decision. |
| `MergeApproved` | The gate approved a specific head SHA. This is a decision, not an accomplished merge. |

A successful merge is not written as a separate fact: it will arrive as an observation. A human
closed our PR by hand — that is also `PrStateChanged` with `open: false`; `merged` tells a merge
from a close without merging, whoever did it.

### Failures and declines

| Fact | When it occurs |
|---|---|
| `MergeFailed` | GitHub did not merge the PR. Carries the reason. |
| `AdmissionDeclined` | No run started. Carries the working run number or the open count and limit. |
| `MergeDeclined` | The gate declined to merge the PR. Carries the reason. |

### Connections and settings

| Fact | When it occurs |
|---|---|
| `RepositoryConnected` | The operator added `owner/name` in the admin, and the token access check passed. |
| `RepositoryDisconnected` | The operator removed a repository. No new ticks run for it; past facts remain. |
| `SettingsChanged` | The optional OpenAI Base URL, model, and reasoning effort were saved. |
| `LoginSaved` | The operator saved the admin login during setup. Carries nothing of the login. |
| `GitHubAppCreated` | `gc` created its GitHub App through the manifest flow. Carries the app's ID and slug, never its key or webhook secret. |
| `GitHubAppInstalled` | GitHub listed an installation of the saved app. |
| `OpenAIKeySaved` | The operator saved the OpenAI key. Carries only the time. |
| `RepositorySettingsChanged` | Pace, maximum open, merging, and report placement were saved. |

<!-- FLAG: "There are no secrets in the journal" is fully covered by the next sentence ("never reach the journal, tasks, the interface, or logs"). Not cut: it may be a deliberate emphasis. -->

There are no secrets in the journal's facts. The admin password, the app's private key and the
tokens made from it, the OpenAI key, and the webhook secret belong to the operator, live only in
the encrypted secret store, and never reach facts, tasks, the interface, or logs. The OpenAI Base URL is not a secret: it goes into the task's immutable snapshot and into
`SettingsChanged`.

Connecting an already connected repository and disconnecting one that is not connected create no
facts. Disconnecting and reconnecting the same `owner/name` do not rewrite history: PRs opened
earlier stay in the journal and count again once the repository is connected.

---

## Delivery and recovery of observations

A single `check_run` webhook can relate to 0..N PRs and turns into as many commands as there are
unique associations. Lifecycle actions for PRs and `created`, `rerequested`, `completed` for check
runs are supported; other actions are ignored.

An early check webhook may arrive without a PR association or before `PrCreated`. That is why the
system reconciles a new PR right after `PrCreated`: it reads the PR and observes its checks as
in a sweep, without relying on the old association.
