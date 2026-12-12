# Settings

This contract details the instance level of scenarios 4 and 5 of the [PRD](prd.md): the settings
dialog, where the operator sees and changes what setup saved. For now it holds the GitHub App, the
OpenAI key, and the OpenAI Base URL. Model, reasoning, and prompt come later.

## Why

Once setup is done, the operator changes the same things in one place, without walking the wizard
again. A local proxy can stand in for OpenAI: the operator points `gc` at it without a restart,
and a run keeps the address it started with even if the operator changes it meanwhile.

## Glossary

**OpenAI Base URL** — the address Codex talks to instead of OpenAI's own. Empty means OpenAI's
official endpoint. It is not a secret.

**Normalized URL** — a submitted value with surrounding whitespace removed, its scheme and host
lowercased, and the slashes at the end of its path removed: ` HTTPS://Proxy.Example:8317/v1/ `
becomes `https://proxy.example:8317/v1`. An empty value stays empty.

**Valid URL** — empty, or an absolute `http` or `https` URL with a host and without credentials,
a query, or a fragment. A `?` or a `#` with nothing after it counts as a query or a fragment.

**Value in effect** — the OpenAI Base URL in the latest `SettingsChanged`, or empty when the
journal has none.

**Account button** — `#account` at the bottom of the sidebar: the first letter of the login,
uppercased, in `[data-avatar]`, then the login.

**Settings panel** — `#settings-panel`: everything the dialog shows. Its forms submit through
htmx; the response is the updated `#settings-panel` with, if something went wrong, an error.

## Clauses

### INSTANCE-1. The dialog

#### INSTANCE-1.1. Opening it

INSTANCE-1.1.1. Once setup is done, every page with the sidebar has the dialog `ui-dialog#settings`,
titled "Settings", whose trigger is the account button. The button loads the settings panel from
`GET /settings` through htmx into `#settings-body` inside the dialog. The dialog has a close button
named "Close".

INSTANCE-1.1.2. `GET /settings` from htmx (`HX-Request`) answers 200 with the settings panel alone.
The settings have no page of their own: without htmx, it answers with a redirect (303) to
`/repositories`.

INSTANCE-1.1.3. The settings panel holds, in order: `#settings-login` with the avatar, the label
"Login", and the login; the section "GitHub App" with the saved app as SETUP-3.2.4 shows it and,
under "Replace the app", the GitHub App form (SETUP-3.1.1); the section "OpenAI" with the form
`#openai-settings`; and the sign-out button (ACCESS-1.3.6).

INSTANCE-1.1.4. `#openai-settings` sends `POST /settings` with the field `openai_api_key` of type
`password`, always empty, with the placeholder "Saved. Enter a new key to replace it.", and the
field `openai_base_url`, filled with the value in effect, with the placeholder
`https://api.openai.com/v1`. It has a "Save" button. The key never reaches a page.

INSTANCE-1.1.5. Opening the dialog writes no facts and asks nothing.

INSTANCE-1.1.6. The "API key" and "Base URL" fields reference persistent hints with
`aria-describedby`: "Leave blank to keep the saved key." and "Use a trusted OpenAI-compatible
proxy, or leave blank to use OpenAI."

INSTANCE-1.1.7. `#openai-settings` posts to `/settings` even without htmx.

INSTANCE-1.1.8. The `hx-target` of `#openai-settings` is `closest #settings-panel` so saving
cannot replace the repository settings behind the dialog.

INSTANCE-1.1.9. The account button has the accessible name "Settings for <login>", including
when only the avatar is visible.

INSTANCE-1.1.10. Before its settings arrive, `#settings-body` has an `aria-live="polite"` message
"Loading settings…".

#### INSTANCE-1.2. Saving

INSTANCE-1.2.1. Saving a valid base URL without a key writes `SettingsChanged` with the normalized
value and the time of saving, and checks nothing. The answer is 200 with the updated settings
panel, the normalized value in the form, and "Saved" in `#openai-settings [role="status"]`.

INSTANCE-1.2.2. Saving a base URL whose normalized form is the value in effect writes no fact and
answers like INSTANCE-1.2.1.

INSTANCE-1.2.3. Saving an empty base URL when the value in effect is not empty writes
`SettingsChanged` with an empty value: Codex then uses OpenAI's official endpoint.

INSTANCE-1.2.4. Saving a base URL that is not a valid URL saves nothing, asks nothing, and the
panel shows in `#openai-settings [role="alert"]` the error "Enter an absolute http or https URL
without credentials, query, or fragment" (response 422). The form keeps the base URL the operator
entered.

INSTANCE-1.2.5. A save from another site is refused like a connect request (REPO-5.1).

INSTANCE-1.2.6. Saving with a key, its surrounding spaces trimmed, checks it at the submitted base
URL as SETUP-4.1.6 says. When the check fails, nothing is saved, and the panel shows the error of
SETUP-4.1.7 (response 422) or SETUP-4.1.8 (response 502), keeping the base URL entered. When it
passes, the key replaces the saved one, `OpenAIKeySaved` is written with the time after any
`SettingsChanged`, and the answer is as INSTANCE-1.2.1 says.

INSTANCE-1.2.7. A 422 marks only the rejected field `aria-invalid="true"` and its
`aria-describedby` names both the hint and the error.

INSTANCE-1.2.9. A 502 marks neither field invalid.

INSTANCE-1.2.8. After a failed save with a new key, the key field is empty and its hint says
"Re-enter the new key to replace the saved key."

### INSTANCE-2. Using the setting

#### INSTANCE-2.1. The snapshot

INSTANCE-2.1.1. `AdmissionApproved` carries the value in effect at that decision, at a wake-up and
on a run request alike.

INSTANCE-2.1.2. The run that an approval starts gives the agent the value from that approval.
A setting saved while the run works changes nothing for it; the next decision carries the new
value.
