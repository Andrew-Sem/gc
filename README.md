# Garbage Collector

`gc` keeps a steady flow of small pull requests that pay down technical debt. Once an hour it
may ask a coding agent (Codex) to fix one thing in a connected repository and opens the result as
a PR. Every 6 hours it refreshes open PRs. Automatic merging is off by default. If you enable it
for a repository, the sweep merges eligible PRs and records why others wait. It never closes a
PR: a stuck one waits for a person. See the [merge contract](specs/merge-pull-requests.md) for
the eligibility rules.

It is a single Go binary with an admin built on htmx, behind a sign-in page. Every fact
goes into a SQLite journal.

What it does and why: [specs/prd.md](specs/prd.md). Each feature has its own contract next to it
in [specs](specs), and the `*_test.go` files there are its executable specifications.

## Run

You need Go 1.26, [just](https://github.com/casey/just), and the `codex` CLI on `PATH`.

```sh
just run      # prints: Setup: open http://localhost:8080/setup and enter the code XXXX-XXXX
just check    # lint and specs
```

Open the address `gc` prints and enter the code. Setup then asks for an admin login, creates the
GitHub App on your account or organization, and takes the OpenAI key. Nothing to edit by hand.

GitHub sends webhooks only to an address it can reach. On your own machine, open `gc` through a
tunnel such as `cloudflared tunnel --url http://localhost:8080` before you create the app; without
one, `gc` still works, it just learns about PR changes at its next sweep.

Secrets are stored encrypted in the journal. The master key is in `gc.db.key` next to it, or in
`GC_MASTER_KEY` when you set it, which keeps it apart from the journal on a server.
`.env.example` lists the optional settings.

## License

[MIT](LICENSE)
