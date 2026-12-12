# Admin access

This contract closes the admin of `gc` to everyone but the operator. It belongs to scenarios 3–6
of the [PRD](prd.md), whose pages it guards.

## Why

The admin and the public webhook share one address. A request without browser headers passes the
cross-site check of REPO-5.1, so without a login anyone who reaches the address could turn
merging on, raise the limit, or start runs.

The operator signs in on a page of `gc`, and the browser keeps a session cookie. A login prompt of
the browser would ask again right after setup saved the login, and could not be signed out of.
A script sends the login in an `Authorization: Basic` header instead, with every request.

A session is its expiry signed with a key made from the saved login and a value that a sign-out
replaces, so `gc` keeps nothing per session, and a sign-out ends every session at once, including
a cookie someone copied.

`gc` compares the credentials in constant time, so how long a refusal takes says nothing about
them.

## Glossary

**Operator's credentials** — the user and the password saved in setup (SETUP-1.2 of the
[setup contract](setup.md)).

**Session** — the cookie `gc_session` that a sign-in or a login save sets: `HttpOnly`,
`SameSite=Lax`, `Path=/`, `Max-Age` of 30 days. It ends when it expires or on a sign-out.

**Signed-in request** — a request with a session that has not ended, or with the operator's
credentials in an `Authorization: Basic` header.

**Admin request** — any request except `POST /webhooks/github`, `GET /static/…`, and the
sign-in page and its form (`/login`).

**Sign-in page** — `GET /login`: a form `#sign-in-form` that posts to `/login` the fields `user`,
`password`, and a hidden `next`, which carries the `next` of the address.

**Refusal** — for a page, a `GET` without `HX-Request` that does not accept `text/event-stream`:
a redirect 303 to `/login?next=` and the requested address, escaped. For anything else, such as a
form send, a panel, or the event stream: response 401 with `HX-Redirect` to the sign-in page, and
an HTML page "Your session has ended. Sign in to continue." with a link `#sign-in` to the sign-in
page (with `next` for a `GET`, without for a form send). A refusal never has `WWW-Authenticate`,
so the browser shows no login prompt of its own. The request is not handled further: it writes no
fact and asks GitHub nothing.

## Clauses

### ACCESS-1. Logging in

#### ACCESS-1.1. Admin requests

ACCESS-1.1.1. A signed-in admin request is handled as usual, whether it is signed in with a
session or with an `Authorization: Basic` header.

ACCESS-1.1.2. An admin request with neither a session nor an `Authorization` header gets a
refusal.

ACCESS-1.1.3. An admin request with a wrong user, a wrong password, or both gets a refusal.

ACCESS-1.1.4. An admin request whose `Authorization` header is not `Basic`, or not valid Base64,
gets a refusal.

ACCESS-1.1.5. An admin request whose `gc_session` cookie `gc` did not set, or one that a sign-out
ended, gets a refusal.

#### ACCESS-1.2. Open requests

ACCESS-1.2.1. `POST /webhooks/github` needs no credentials: its signature decides (HOOK-1 of the
[webhook contract](receive-webhooks.md)).

ACCESS-1.2.2. `GET /static/…` needs no credentials: the files are the same for every instance and
hold no data.

#### ACCESS-1.3. Signing in and out

ACCESS-1.3.1. Once a login is saved, `GET /login` shows the sign-in page with the `next` of its
address in the hidden field.

ACCESS-1.3.2. A sign-in with the operator's credentials starts a session and redirects 303 to
`next` when it is a path of `gc` (it starts with one `/` and is not the sign-in page), and to
`/repositories` otherwise. It writes no fact.

ACCESS-1.3.3. A sign-in with wrong credentials gets 401, starts no session, and shows the
sign-in page again with the alert "The user or the password is wrong", the user kept, and the
password empty.

ACCESS-1.3.4. `GET /login` of a signed-in request redirects 303 where a sign-in would.

ACCESS-1.3.5. `POST /logout` of a signed-in request ends every session, removes the cookie, and
redirects 303 to `/login`. It writes no fact.

ACCESS-1.3.6. Once setup is done, the settings panel (INSTANCE-1.1.3) has a button `#sign-out`
"Sign out" that posts to `/logout`.

ACCESS-1.3.7. The sign-in page says "Use the login you created during setup." The required
fields are labeled "User" and "Password" and have `autocomplete="username"` and
`autocomplete="current-password"`. User has focus on first opening the page.

ACCESS-1.3.8. After a rejected sign-in both fields have `aria-invalid="true"` and refer to
`#form-error` in the alert with `aria-describedby`. Only the password has `autofocus` when a
user is kept, otherwise only the user does.

### ACCESS-2. Secrets

#### ACCESS-2.1. The credentials are never disclosed

ACCESS-2.1.1. The operator's password never reaches a response, including a refusal.

ACCESS-2.1.2. The operator's credentials never reach the journal file or the log.
