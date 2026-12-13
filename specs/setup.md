# Setup

This contract details how a new operator gets from a fresh `gc` to a working one without editing
any file. It comes before every scenario of the [PRD](prd.md): until setup is done, nothing else
can work.

## Why

`gc` needs an admin login, a GitHub App, and an OpenAI key. Asking for them in the environment
stops a newcomer before they ever see the admin, and leaves them to create the GitHub App by hand,
with the right permissions, events, and webhook, from a description they may misread. Instead,
`gc` starts with only an address and a journal path and asks for the rest in the browser. It
creates the GitHub App itself through GitHub's manifest flow, so the app always has the
permissions and events `gc` needs, and GitHub hands back the app's ID, private key, and webhook
secret with no copying.

Until the login is saved, anyone who reaches the address could take the instance. A setup code,
printed only in `gc`'s output, proves the person in the browser is the one who started `gc`.

## Glossary

**Setup page** — `/setup`. Before the login is saved it holds only the login step. Afterwards it
is an admin page until setup is done, then redirects to `/repositories`.

**Setup request** — the setup page, a login save, a GitHub App start, a return from GitHub, and an
OpenAI key save: every request whose path is `/setup` or starts with `/setup/`.

**Wizard** — the setup page until setup is done: one step at a time under a progress bar, with
no sidebar.

**Progress bar** — `#setup-progress`, one line per step in order: `[data-progress="login"]`
"Login", `[data-progress="github"]` "GitHub App", and `[data-progress="openai"]` "OpenAI key".
Each line has `data-state`: `done` for a step that is done, `current` for the first step that is
not, and `todo` for the rest; each state has its own color.

**Field error** — the rejected input alone has `autofocus` and `aria-invalid="true"`. Its
`aria-describedby` points to `#form-error` inside the alert, then to its usual hint, if any.

**Sidebar** — the navigation the admin pages share once setup is done: `aside nav` with the links
"Repositories", "Runs", and "Pull requests", then, at the bottom, the account button that opens
the settings dialog ([settings contract](instance-settings.md)). The link to the current section
has `aria-current="page"`.

**Setup code** — eight characters from `ABCDEFGHJKLMNPQRSTUVWXYZ23456789`, written as two groups
of four joined by a dash, such as `K7QX-M2PA`. `gc` makes a new one at every start while no login
is saved.

**Output** — everything `gc` writes to stdout and stderr, including its logs.

**Public address** — where GitHub and the operator's browser reach `gc`: an absolute `http` or
`https` URL with a host, without credentials, a query, or a fragment, normalized like the OpenAI
Base URL of the [instance settings contract](instance-settings.md).

**Local address** — a public address whose host is `localhost`, ends in `.localhost`, or is a
loopback IP address.

**GitHub** — the site at `GITHUB_URL`, or `https://github.com` when it is unset; its API is at
`GITHUB_API_URL` (see the [launch contract](launch.md)).

**Manifest** — the description of the GitHub App that `gc` sends to GitHub, as JSON:
`url` is the public address; `hook_attributes.url` is the public address followed by
`/webhooks/github`; `redirect_url` is the public address followed by `/setup/github/callback`;
`setup_url` is the public address followed by `/setup`; `public` is `false`;
`default_permissions` are `contents: write`, `pull_requests: write`, `checks: read`,
`administration: read`, and `metadata: read`; `default_events` are `pull_request` and
`check_run`. It has no `name`: the operator chooses one on GitHub, since app names are unique
across GitHub.

**GitHub App** — the app's ID, its slug, its private key, and its webhook secret, saved together.

**Setup done** — a login, a GitHub App, and an OpenAI key are saved, and the app is known to be
installed (SETUP-3.3).

**Secret** — a value `gc` keeps in its secret store (STORE-3 of the
[journal storage contract](journal-storage.md)): the password, the app's private key and webhook
secret, and the OpenAI key.

## Clauses

### SETUP-1. The first start

#### SETUP-1.1. The setup code

SETUP-1.1.1. When no login is saved, `gc` prints at start "Setup: open http://ADDR/setup and enter
the code CODE", with the address from `GC_ADDR` and the setup code.

SETUP-1.1.2. When a login is saved, `gc` prints no setup code.

SETUP-1.1.3. While no login is saved, every request other than the setup page, a code check, a
login save, a static file, and the webhook is answered with a redirect (303) to `/setup` and writes
nothing.

SETUP-1.1.4. When a login is saved and setup is not done, `gc` prints at start "Setup: open
http://ADDR/setup to finish it", with the address from `GC_ADDR`. Once setup is done, it prints
no "Setup:" line.

#### SETUP-1.2. Saving the login

SETUP-1.2.1. While no login is saved, the setup page answers 200 with "Setup" in `h1` and the form
`#setup-code`, which sends `POST /setup/code` with the field `code` and has a "Continue" button.
The code is typed into eight cells, four and four, of `ui-otp-input[name="code"]`, and the form is
sent by itself once all eight are filled. The page has no login fields yet. It needs no
credentials.

SETUP-1.2.2. A login save with the setup code, a user, and a password of at least 12 characters
saves the login and answers with a redirect (303) to `/setup`. From then on the login is the
operator's credentials of the [admin access contract](admin-access.md). It writes `LoginSaved`
with the time of saving, and nothing of the login itself.

SETUP-1.2.3. The code is compared after trimming spaces and ignoring case and the dash, so
`k7qx m2pa` matches `K7QX-M2PA`.

SETUP-1.2.4. A login save with a wrong or missing code saves nothing and answers 403 with the
setup page back at the code form `#setup-code`, empty, and the error "The setup code does not
match. Find it in gc's output." No login field is on the page.

SETUP-1.2.5. A login save with an empty user, or a password shorter than 12 characters, saves
nothing and answers 422 with the setup page and the error "Enter a user and a password of at least
12 characters". The code stays accepted and the user stays in the form; the password does not.

SETUP-1.2.6. Once a login is saved, a code check or a login save is an admin request: with the
operator's credentials it saves nothing and answers 409 with the setup page and the error "The
login is already saved".

SETUP-1.2.7. The password is kept only as a salted hash, in the secret store. It never reaches a
response, the journal's facts, or the output.

SETUP-1.2.8. A code check with the setup code answers 200 with the setup page showing the code
accepted: `#setup-code-accepted` holds the code in locked cells (`ui-otp-input[disabled]`) and the
text "Code accepted". Under it is the form `#setup-login`, which sends `POST /setup/login` with the
code in a hidden field `code` and the fields `user` and `password`, and has a "Save login" button.
The check saves nothing and writes nothing. A check with a wrong or missing code answers as
SETUP-1.2.4 says, and once a login is saved it answers as SETUP-1.2.6 says.

SETUP-1.2.9. A login save that saves the login also starts a session (ACCESS-1.3.2), so the
operator goes on with setup without signing in.

SETUP-1.2.10. If two valid first login saves without credentials overlap, only the first to save
answers 303, writes `LoginSaved`, and starts a session. The other answers 401 without changing the
login, writing a fact, or starting a session.

SETUP-1.2.11. The setup code input has focus, a text keyboard and `autocomplete="one-time-code"`.
Its hint `#setup-code-hint` says "Find the 8-character code in the startup logs for gc. Enter or
paste it to continue automatically."

SETUP-1.2.12. A wrong or missing setup code is a field error on `code`.

SETUP-1.2.13. After the code is accepted, the page says "Create the login you’ll use to manage gc."
The required fields are labeled "User" and "Password", with `autocomplete="username"` and
`autocomplete="new-password"`. User has focus. Password has `minlength="12"` and a visible hint
"Use at least 12 characters."

SETUP-1.2.14. A rejected login with the right code has a field error on `user` if it is empty
after trimming, otherwise on `password`.

### SETUP-2. The setup page

#### SETUP-2.1. The steps

SETUP-2.1.1. With a login saved and setup not done, the setup page answers 200 with "Setup" in
`h1`. The progress bar lists GitHub App before OpenAI key. Only the step on screen is in `#setup`:
`[data-step="github"]` or `[data-step="openai"]`. A completed step shown again has `data-done`.

SETUP-2.1.2. Once saved, the login is not a step on the setup page: there is nothing more to do
with it.

SETUP-2.1.3. Opening the setup page writes nothing unless it discovers an installation
(SETUP-3.3.2).

#### SETUP-2.2. The wizard

SETUP-2.2.1. Until setup is done, the setup page is the wizard: it has the progress bar and no
sidebar. Before the login is saved, the progress bar has the login as the current step.

SETUP-2.2.2. The wizard shows one step at a time: `#setup` holds the current step, with
`data-current` and its form, unless the operator went back (SETUP-2.2.5).

SETUP-2.2.3. The OpenAI step in the wizard shows the key form, not the GitHub App form or the
installation link. The app is installed in the GitHub step (SETUP-3.3).

SETUP-2.2.4. Once setup is done, the setup page answers with a redirect (303) to `/repositories`:
from then on, what setup saved is changed in the settings dialog.

SETUP-2.2.5. The operator can go back. In the wizard, the OpenAI step has the link `#setup-back`
"Back" to `/setup?step=github`. `/setup?step=STEP` shows that step instead of the current one when
it is done and is not the login; otherwise the parameter is ignored. The GitHub step shown this way
holds the saved app as SETUP-3.2.4 says and the link `#setup-next` "Next" to `/setup`. The progress
bar is the same either way.

SETUP-2.2.6. In the progress bar, `aria-current="step"` marks only the step on screen, even
when the operator went back.

### SETUP-3. The GitHub App

#### SETUP-3.1. Starting

SETUP-3.1.1. The GitHub step has the form `#github-app`, which sends `POST /setup/github` with the
fields `public_url` and `organization` and has a "Create GitHub App" button. `public_url` is
filled with the address the browser used: the scheme from `X-Forwarded-Proto` when it is `http`
or `https`, otherwise `http`, and the host from the request. Under `organization`,
`#organization-hint` says "Leave empty to create the app on your own account."

SETUP-3.1.2. When `public_url` holds a local address, the GitHub step warns "GitHub cannot reach a
local address, so webhooks will not arrive. Use a tunnel, such as cloudflared or ngrok." The form
still works.

SETUP-3.1.3. A start with a public address answers 200 with a page whose form `#github-manifest`
sends `POST` to GitHub at `/settings/apps/new?state=STATE`, or at
`/organizations/ORGANIZATION/settings/apps/new?state=STATE` when an organization is given, with
the field `manifest` (the manifest), and has a "Continue to GitHub" button. `STATE` is a new
random value of at least 128 bits. The page lists in `#app-permissions` and `#app-events` the
permissions and events the app will get, each with why `gc` needs it, has the progress bar until
setup is done, and has the link `#setup-back` "Back" to `/setup?step=github`. It writes nothing.

SETUP-3.1.4. A start whose `public_url` is not a public address answers 422 with the setup page
and the error "Enter the address where GitHub reaches gc, such as https://gc.example.com". The
form keeps what the operator entered.

SETUP-3.1.5. A start whose `organization` is neither empty nor a GitHub account name (letters,
digits, and single dashes inside, up to 39 characters) answers 422 with the setup page and the
error "Enter the organization as it appears in its GitHub address".

SETUP-3.1.6. A start sent from another site is refused like a connect request (REPO-5.1).

SETUP-3.1.7. Public address is a required URL field. Its hint says "Use the address where GitHub
can reach gc to deliver webhooks."

SETUP-3.1.8. A rejected address is a field error on `public_url`.

SETUP-3.1.9. A rejected organization is a field error on `organization`.

SETUP-3.1.10. On a field error in "Replace the app", that section stays open.

SETUP-3.1.11. The manifest page introduces the permissions with "Review GitHub App access" and
"On GitHub, choose a name for the app and confirm these permissions and events."

#### SETUP-3.2. Coming back from GitHub

SETUP-3.2.1. `GET /setup/github/callback` with the `state` of the latest start and a `code` asks
GitHub `POST /app-manifests/CODE/conversions`. When GitHub answers 201 with the app's `id`,
`slug`, `pem`, and `webhook_secret`, `gc` saves them as the GitHub App, replacing any saved one,
writes `GitHubAppCreated` with the ID, the slug, and the time, and answers with a redirect (303)
to `/setup`. The state is then used up. A new app is not installed anywhere yet, so this never
finishes setup (SETUP-3.3.3).

SETUP-3.2.2. A callback without the `state` of the latest start, or after it was used, asks GitHub
nothing, saves nothing, and answers 400 with the setup page and the error "This link is not from
the latest GitHub App setup. Start again."

SETUP-3.2.3. When GitHub answers anything else, does not answer within 10 seconds, or leaves out
one of the four values, `gc` saves nothing and answers 502 with the setup page and the error
"GitHub did not create the app. Start again." The state is used up all the same.

SETUP-3.2.4. With a GitHub App saved and installed (SETUP-3.3), the GitHub step is done and shows
`#app-installed` with the slug and the link "Repositories" to GitHub's
`/apps/SLUG/installations/new`, where the operator changes which repositories the app reaches.
The GitHub step and the settings dialog keep the form under "Replace the app".

#### SETUP-3.3. Installing the app

SETUP-3.3.1. With a GitHub App saved that is not known to be installed, the GitHub step is not
done. It shows `#app-to-install` with the slug, the text "Install the app on the repositories gc
should work on. GitHub brings you back here.", the link `#setup-install` "Install on GitHub" to
GitHub's `/apps/SLUG/installations/new`, and the link `#setup-check-install` "Check again" to
`/setup`. The manifest sends GitHub back to `/setup` after an installation (`setup_url`).

SETUP-3.3.2. With a saved app not yet known to be installed, opening the setup page asks GitHub
`GET /app/installations` as the app. When GitHub lists an installation, `gc` saves that the app
is installed and writes `GitHubAppInstalled` with the time; the progress bar then marks GitHub
done and the wizard shows the OpenAI step, or redirects 303 as SETUP-5.1.3 says when this
finishes setup. When GitHub lists none or fails, the page shows the step as SETUP-3.3.1 says
and writes nothing.

SETUP-3.3.3. A new app from GitHub (SETUP-3.2.1) replaces what is known about the installation:
it is not installed until GitHub lists an installation of it.

#### SETUP-3.4. Connecting an existing app

SETUP-3.4.1. Alongside `#github-app`, the GitHub step and "Replace the app" have the form
`#github-existing-app`, which sends `POST /setup/github/existing` with the fields `app_id`,
`private_key` (`textarea`), and `webhook_secret` (`password`), and has a "Connect GitHub App"
button. `private_key` and `webhook_secret` never reach a page.

SETUP-3.4.2. A save with a numeric `app_id`, a valid PEM RSA `private_key`, and a non-empty
`webhook_secret` (each with surrounding spaces trimmed) checks the app with GitHub (`GET /app`
signed as the app, up to 10 seconds, without following redirects). When GitHub answers 200 with
the app's `slug`, `gc` saves `app_id`, `slug`, `private_key`, and `webhook_secret` as the GitHub
App, clears any earlier installation flag, writes `GitHubAppCreated` with the ID, the slug, and
the time, and answers with a redirect (303) to `/setup` (where SETUP-3.3.2 discovers an existing
installation at once).

SETUP-3.4.3. A save whose `app_id` is not digits, whose `private_key` is not a valid PEM RSA
private key, or whose `webhook_secret` is empty asks GitHub nothing, saves nothing, keeps `app_id`
in the form (never `private_key` or `webhook_secret`), marks the rejected field invalid, and
answers 422 with the setup page and the field's error ("Enter the numeric App ID from the GitHub
App's settings", "Enter a valid RSA private key in PEM format", or "Enter the webhook secret
configured on the GitHub App").

SETUP-3.4.4. When GitHub answers 401 or 403 to `GET /app`, `gc` saves nothing, keeps `app_id`
(never `private_key` or `webhook_secret`), and answers 422 with the setup page and the error
"GitHub did not accept this App ID and private key. Check both and try again."

SETUP-3.4.5. When GitHub answers anything else, leaves out `slug`, or cannot be reached within 10
seconds, `gc` saves nothing, keeps `app_id` (never `private_key` or `webhook_secret`), and answers
502 with the setup page and the error "Cannot reach GitHub to check the app. Try again."

SETUP-3.4.6. A connect request sent from another site is refused like a connect request (REPO-5.1).

### SETUP-4. The OpenAI key

#### SETUP-4.1. Saving it

SETUP-4.1.1. The OpenAI step has the form `#openai-key`, which sends `POST /setup/openai` with
the field `openai_api_key` of type `password` and has a "Save key" button. The field is always
empty. Under it, `#openai-key-hint` links to `https://platform.openai.com/api-keys`, where keys
are made. The form also has the optional field `openai_base_url`, filled with the OpenAI Base URL
in effect (INSTANCE), with the placeholder `https://api.openai.com/v1` and the hint
`#openai-base-url-hint` "Optional. Set it to use an OpenAI-compatible proxy, such as CLIProxyAPI."

SETUP-4.1.2. Saving a key, with spaces around it trimmed, keeps it in the secret store, writes
`OpenAIKeySaved` with the time, and answers with a redirect (303) to `/setup`, or to
`/repositories?setup=done` when this finishes setup (SETUP-5.1.3). A later save replaces it.

SETUP-4.1.3. Saving an empty key saves nothing and answers 422 with the setup page and the error
"Enter the OpenAI key".

SETUP-4.1.4. With a key saved, the OpenAI step is done and says "A key is saved". The key never
reaches a page.

SETUP-4.1.5. A save sent from another site is refused like a connect request (REPO-5.1).

SETUP-4.1.6. Before saving, `gc` checks the key: it asks `GET /models` with the key as a bearer
token, at the base URL sent in `openai_base_url` when it is not empty, at the OpenAI Base URL in
effect when the request has no such field and one is set, and at the OpenAI API otherwise
(RUN-1.10 of the [launch contract](launch.md)). The check sends nothing else.

SETUP-4.1.7. When the address answers 401 or 403, the save saves nothing and answers 422 with the
setup page on the OpenAI step and the error "OpenAI did not accept this key. Check that you copied
all of it." With a base URL, the error names it instead of OpenAI.

SETUP-4.1.8. When the address cannot be reached, or answers anything else that is not 2xx, the
save saves nothing and answers 502 with the setup page on the OpenAI step and the error "Cannot
reach OpenAI to check the key. Try again." With a base URL, the error names it instead of OpenAI.

SETUP-4.1.9. The base URL is normalized like the instance setting (INSTANCE-1.2). When it is not a
valid URL, the save saves nothing, asks nothing, and answers 422 with the setup page on the
OpenAI step, the error "Enter an absolute http or https URL without credentials, query, or
fragment", and the field keeping what the operator entered. When the key is saved and the
normalized base URL differs from the value in effect, the save also writes `SettingsChanged` with
it, before `OpenAIKeySaved`; an empty field so goes back to OpenAI's own endpoint.

SETUP-4.1.10. The key field is required with `autocomplete="off"`. Its hint explains where the key
goes: "gc checks the key at the Base URL below, or with OpenAI if you leave it blank." Base URL
is an optional URL field.

SETUP-4.1.11. An empty or rejected key is a field error on `openai_api_key`.

SETUP-4.1.12. An invalid base URL is a field error on `openai_base_url`.

SETUP-4.1.13. A failure to reach the service marks neither field invalid.

### SETUP-5. Until setup is done

#### SETUP-5.1. Only setup

SETUP-5.1.1. With a login saved and setup not done, an admin request other than a setup request
or a static file is answered with a redirect (303) to `/setup`. It writes nothing and asks GitHub
nothing. An admin request without the operator's credentials is refused first, as the
[admin access contract](admin-access.md) says.

SETUP-5.1.2. Once setup is done, the admin pages have the sidebar, and the link of their section
has `aria-current="page"`.

SETUP-5.1.3. A save that finishes setup — one after which setup is done and before which it was
not — answers with a redirect (303) to `/repositories?setup=done` instead of `/setup`, so the
operator lands where the work starts. So does the setup page when it learns of the installation
that finishes setup (SETUP-3.3.2).

SETUP-5.1.4. The repositories page with `setup=done` says in `[role="status"]` "Setup is done.
Connect a repository to start." Without it, the page has no such status.

SETUP-5.1.5. Pages with the sidebar have a "Skip to content" link before the navigation targeting
`main#content[tabindex="-1"]` so keyboard users can reach the page directly.
