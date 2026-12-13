const pending = new Map()
const restoreFocus = new WeakSet()

function busy(button, on) {
  button.toggleAttribute("data-loading", on)
  button.setAttribute("aria-busy", on ? "true" : "false")
  button.disabled = on
}

function submitButton(form, event) {
  return event?.submitter ?? Array.from(form.elements).find((control) =>
    control.type === "submit" && control.matches(":enabled")
  )
}

function track(source, button) {
  function finish() {
    if (pending.get(source) !== finish) return
    pending.delete(source)
    if (button.hasAttribute("data-loading")) busy(button, false)
  }
  pending.set(source, finish)
  return finish
}

// htmx queues repeated triggers before it fires beforeRequest.
document.addEventListener("htmx:confirm", (event) => {
  if (pending.has(event.target)) event.preventDefault()
})

function clearNetworkError(scope) {
  scope?.querySelector("[data-network-error]")?.remove()
}

function showNetworkError(elt, message) {
  const host = elt.closest("#repositories-panel, #settings-panel, form")
  if (!host) return
  clearNetworkError(host)
  const alert = document.createElement("div")
  alert.setAttribute("role", "alert")
  alert.setAttribute("data-network-error", "")
  alert.className = "rounded-lg border border-destructive/30 bg-destructive/5 px-4 py-3 text-sm text-destructive"
  alert.textContent = message
  host.prepend(alert)
  alert.scrollIntoView({ block: "nearest" })
}

document.addEventListener("htmx:beforeSend", (event) => {
  const { elt, requestConfig, xhr } = event.detail
  if (!elt.matches("form, button[hx-post]")) return
  clearNetworkError(elt.closest("#repositories-panel, #settings-panel, form"))
  const button = elt.matches("form") ? submitButton(elt, requestConfig.triggeringEvent) : elt
  if (!button || button.disabled) return
  if (document.activeElement === button) restoreFocus.add(xhr)
  xhr.addEventListener("loadend", track(elt, button), { once: true })
  busy(button, true)
})

document.addEventListener("htmx:sendError", (event) => {
  const elt = event.detail.elt
  if (!elt?.matches("form, button[hx-post]")) return
  showNetworkError(elt, "Could not reach Garbage Collector. Check your connection and try again.")
})

document.addEventListener("htmx:responseError", (event) => {
  const { elt, xhr } = event.detail
  if (!elt?.matches("form, button[hx-post]")) return
  if (xhr.status === 422 || xhr.status === 502) return
  showNetworkError(elt, "The request failed. Try again.")
})

document.addEventListener("submit", (event) => {
  if (event.defaultPrevented) return
  const form = event.target
  if (pending.has(form)) {
    event.preventDefault()
    return
  }
  const button = submitButton(form, event)
  if (!button || button.disabled) return
  const finish = track(form, button)
  // Native submission still needs the enabled submitter's name and value.
  setTimeout(() => {
    if (event.defaultPrevented) finish()
    else if (pending.get(form) === finish) busy(button, true)
  })
})

window.addEventListener("pageshow", (event) => {
  if (event.persisted) {
    for (const finish of pending.values()) finish()
  } else if (document.activeElement === document.body && !location.hash) {
    document.querySelector("main :is(input, textarea, select)[autofocus]:enabled")?.focus()
  }
})

function clearFormFeedback(event) {
  const form = event.target.closest("form")
  form?.querySelector("[data-saved]")?.remove()
  clearNetworkError(form?.closest("#repositories-panel, #settings-panel") ?? form)
}

document.addEventListener("input", clearFormFeedback)
document.addEventListener("change", clearFormFeedback)

document.addEventListener("htmx:afterSettle", (event) => {
  const panel = event.target
  if (!panel.matches("#settings-panel, #repositories-panel")) return
  if (document.activeElement !== document.body && !panel.contains(document.activeElement)) return
  const invalid = panel.querySelector('input[aria-invalid="true"], select[aria-invalid="true"], textarea[aria-invalid="true"]')
  if (invalid) return invalid.focus()
  const { xhr, requestConfig } = event.detail
  if (document.activeElement !== document.body || !restoreFocus.has(xhr)) return
  const path = CSS.escape(requestConfig.path)
  const action = panel.querySelector(`button[hx-post="${path}"], form[hx-post="${path}"] button[type="submit"]`)
  const next = action ?? panel.querySelector('#repo, button[type="submit"]')
  next?.focus()
})

const settingsDialog = document.getElementById("settings")
if (settingsDialog) {
  const account = document.getElementById("account")
  const body = document.getElementById("settings-body")
  const loading = body.firstElementChild.cloneNode(true)
  let pendingOpen = false
  account.addEventListener("click", () => {
    if (customElements.get("ui-dialog")) return
    pendingOpen = true
    customElements.whenDefined("ui-dialog").then(() => {
      if (!pendingOpen) return
      pendingOpen = false
      if (!settingsDialog.open) settingsDialog.open = true
    })
  })
  document.addEventListener("click", (event) => {
    if (event.target.closest("[data-open-settings]")) account.click()
  })
  settingsDialog.addEventListener("openchangecomplete", (event) => {
    if (event.detail.value || settingsDialog.open) return
    pendingOpen = false
    htmx.trigger(account, "htmx:abort")
    body.replaceChildren(loading.cloneNode(true))
    body.scrollTop = 0
  })
  account.addEventListener("htmx:afterRequest", (event) => {
    if ((!settingsDialog.open && !pendingOpen) || !event.detail.failed) return
    body.firstElementChild.textContent = "Could not load settings. Close and reopen to try again."
  })
}

// ui-otp-input resets the native input on upgrade; keep characters entered before it loads.
const pendingOtp = document.querySelector("ui-otp-input:not([disabled])")
if (pendingOtp && !customElements.get("ui-otp-input")) {
  const input = pendingOtp.querySelector("input")
  let typed = input?.value ?? ""
  const capture = () => { typed = input.value }
  input?.addEventListener("input", capture)
  customElements.whenDefined("ui-otp-input").then(() => {
    input?.removeEventListener("input", capture)
    if (typed && !pendingOtp.value) pendingOtp.value = typed
  })
}
