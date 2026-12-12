# Launch

This contract details how the operator starts garbage-collector for the scenarios of the
[PRD](prd.md).

## Why

garbage-collector is a single binary, `gc`. The environment holds only what `gc` needs before it
can show a page: where to listen and where the journal lives. Everything else, the admin login,
the GitHub App, and the OpenAI key, is set up in the browser (see the
[setup contract](setup.md)). The operator should learn about a wrong environment when starting
`gc`, not later from a failing page.

## Glossary

**Environment** — the variables `gc` reads at start: `GC_ADDR`, `GC_DB`, `GC_MASTER_KEY`,
`GITHUB_API_URL`, `GITHUB_URL`, `OPENAI_API_URL`, and the standard proxy variables `HTTPS_PROXY`,
`HTTP_PROXY`, and `NO_PROXY`.

**Former variables** — `GITHUB_APP_ID`, `GITHUB_APP_PRIVATE_KEY_FILE`, `GC_WEBHOOK_SECRET`,
`OPENAI_API_KEY`, `OPENAI_BASE_URL`, `GC_ADMIN_USER`, and `GC_ADMIN_PASSWORD`: earlier versions
of `gc` read them; this one does not.

**Output** — everything `gc` writes to stdout and stderr, including its logs.

## Clauses

### RUN-1. Starting

#### RUN-1.2. Address

RUN-1.2.1. `gc` serves the repositories page at the address in `GC_ADDR`.

RUN-1.2.3. If `gc` cannot listen on the address, because it is malformed or the port is taken,
it exits with a non-zero status and prints "cannot listen on" followed by the address.

RUN-1.2.4. Without `GC_ADDR`, `gc` does not start: it exits with a non-zero status and prints
"GC_ADDR is not set". There is no default address.

#### RUN-1.3. GitHub

RUN-1.3.1. `gc` checks repository access through the GitHub API at `GITHUB_API_URL`.

RUN-1.3.2. Without `GITHUB_API_URL`, `gc` uses `https://api.github.com`.

RUN-1.3.3. When `HTTPS_PROXY` is set, `gc` reaches an `https` GitHub API through that proxy.

RUN-1.3.4. `gc` sends the operator to GitHub at `GITHUB_URL` to create and install the GitHub
App; without `GITHUB_URL`, at `https://github.com`.

#### RUN-1.10. OpenAI key check

RUN-1.10.1. When the key check has no OpenAI Base URL to use (SETUP-4.1.6 of the
[setup contract](setup.md)), `gc` asks `GET /models` at `OPENAI_API_URL`.

RUN-1.10.2. Without `OPENAI_API_URL`, the default address for the key check is
`https://api.openai.com/v1`.

RUN-1.10.3. Saving a key checked at `OPENAI_API_URL` does not save that address as the
instance's OpenAI Base URL: only `OpenAIKeySaved` is written when no Base URL was set or sent.

#### RUN-1.6. Journal file

RUN-1.6.1. Without `GC_DB`, `gc` does not start: it exits with a non-zero status and prints
"GC_DB is not set". There is no default path. The
[journal storage contract](journal-storage.md) decides what happens to the file and to the master
key.

#### RUN-1.7. Admin login

RUN-1.7.3. A running `gc` refuses an admin request without the operator's credentials (ACCESS-1.1
of the [admin access contract](admin-access.md)) and handles one with them.

#### RUN-1.9. Former variables

RUN-1.9.1. When a former variable is set, `gc` starts all the same, ignores it, and prints
"NAME is no longer read: set it up at /setup" with the variable's name. The output has nothing of
its value.
