# Settings

This contract details the instance level of scenarios 4 and 5 of the [PRD](prd.md): the settings
dialog, where the operator sees and changes what setup saved. It holds the GitHub App, the
OpenAI key, the OpenAI Base URL, the model, and the reasoning effort. Prompt comes later.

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

**Value in effect** — the OpenAI Base URL, model, and reasoning effort in the latest
`SettingsChanged`, or empty when the journal has none.

**Model** — an optional model ID for Codex. Empty means `gc`'s default (`gpt-6.2-sol`). Surrounding
whitespace is removed on save; a non-empty value has no whitespace, no control characters, and no
leading `-`.

**Reasoning effort** — an optional reasoning effort for Codex: empty (Codex's default), `none`,
`minimal`, `low`, `medium`, `high`, `xhigh`, or `max`. Surrounding whitespace is removed and case is
lowered on save.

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

INSTANCE-1.1.11. `#openai-settings` has the field `model` (`#settings-model`), filled with the
model in effect, with the placeholder "gpt-6.2-sol", linked to `datalist#model-options`, and
referencing the hint `#settings-model-hint` ("Choose a suggestion or enter a model ID, or leave
blank to use gpt-6.2-sol.") with `aria-describedby`.

INSTANCE-1.1.12. `datalist#model-options` loads `GET /settings/models` through htmx. That route
asks the OpenAI endpoint in effect (`<base>/models` with the saved key as a Bearer token, without
following redirects) and answers 200 with `datalist#model-options` holding one `option` per unique
non-empty model `id` in `data`, sorted by ID. When OpenAI fails or returns unreadable JSON, the
list is empty and the field still takes any ID. Loading it writes no facts.

INSTANCE-1.1.13. `#openai-settings` has the select `reasoning` (`#settings-reasoning`) with
options `""` ("Default"), `none` ("None"), `minimal` ("Minimal"), `low` ("Low"), `medium`
("Medium"), `high` ("High"), `xhigh` ("Extra high"), and `max` ("Max"), with the reasoning effort
in effect selected, referencing the hint `#settings-reasoning-hint` ("How hard the model reasons,
or Default to let Codex choose.") with `aria-describedby`.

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

INSTANCE-1.2.10. Saving a valid model or reasoning effort writes `SettingsChanged` carrying the
normalized OpenAI Base URL, model, and reasoning effort and the time of saving, without checking
OpenAI when no key is given. If none of the three values changed, no `SettingsChanged` is written.
Fields omitted from `POST /settings` keep their values in effect.

INSTANCE-1.2.11. Saving an empty model or reasoning effort when one is in effect writes
`SettingsChanged` with that field empty: Codex then uses `gc`'s default model (`gpt-6.2-sol`) or
Codex's default reasoning effort.

INSTANCE-1.2.12. Saving a model with whitespace, control characters, or a leading `-` saves
nothing, asks nothing, and shows in `#openai-settings [role="alert"]` and `#settings-model-error`
the error "Enter a model ID without spaces or a leading hyphen" (response 422), keeping the
submitted values and marking only `#settings-model` invalid.

INSTANCE-1.2.13. Saving a reasoning effort outside the allowed values saves nothing, asks nothing,
and shows in `#openai-settings [role="alert"]` and `#settings-reasoning-error` the error "Choose
one of: none, minimal, low, medium, high, xhigh, max, or leave default" (response 422), keeping the
submitted values and marking only `#settings-reasoning` invalid.

### INSTANCE-2. Using the setting

#### INSTANCE-2.1. The snapshot

INSTANCE-2.1.1. `AdmissionApproved` carries the value in effect at that decision, at a wake-up and
on a run request alike.

INSTANCE-2.1.2. The run that an approval starts gives the agent the value from that approval.
A setting saved while the run works changes nothing for it; the next decision carries the new
value.

INSTANCE-2.1.3. `AdmissionApproved` and the agent's task carry the model and reasoning effort in
effect at the decision the same way as the OpenAI Base URL, at a wake-up and on a run request
alike; a change saved while a run works applies only to later decisions.
