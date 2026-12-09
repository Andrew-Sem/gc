// A pressed submit button shows a spinner and takes no second press until the answer comes:
// the page that replaces it for a plain form, or the swap for an htmx one.
function busy(button, on) {
  button.toggleAttribute("data-loading", on)
  button.setAttribute("aria-busy", on ? "true" : "false")
  button.disabled = on
}

const htmxForm = "[hx-post], [hx-get], [hx-put], [hx-patch], [hx-delete]"

// Captured before htmx, which cancels the browser's own submit of its forms. The button changes
// a task later, once the form's data, the button's own name and value included, is taken.
document.addEventListener("submit", (event) => {
  const form = event.target
  const button = event.submitter ?? form.querySelector("button:not([type=button]), input[type=submit]")
  if (!button) return
  setTimeout(() => {
    const htmx = form.matches(htmxForm)
    if (event.defaultPrevented && !htmx) return
    busy(button, true)
    if (htmx) form.addEventListener("htmx:afterRequest", () => busy(button, false), { once: true })
  })
}, true)

// Back from the next page, the browser may show this one as it was left, spinner included.
window.addEventListener("pageshow", (event) => {
  if (!event.persisted) return
  for (const button of document.querySelectorAll("[data-loading]")) busy(button, false)
})
