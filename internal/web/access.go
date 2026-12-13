package web

import (
	"net/http"
	"strings"

	"github.com/Andrew-Sem/gc/ui"
)

// guard lets the webhook through on its signature and static files as they are. Before a login is
// saved, it lets through only the setup page, a code check, and a login save, and sends everything
// else to /setup. After, every request needs a session (or the login in a Basic header) except
// the sign-in page, and until setup is done only setup requests get through.
func (s *server) guard(webhook http.Handler, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost && r.URL.Path == "/webhooks/github" {
			webhook.ServeHTTP(w, r)
			return
		}
		if (r.Method == http.MethodGet || r.Method == http.MethodHead) && strings.HasPrefix(r.URL.Path, "/static/") {
			next.ServeHTTP(w, r)
			return
		}
		status := statusOf(s.deps.Vault)
		if !status.login {
			firstStartRequest := (r.Method == http.MethodGet && r.URL.Path == "/setup") ||
				(r.Method == http.MethodPost && r.URL.Path == "/setup/login") ||
				(r.Method == http.MethodPost && r.URL.Path == "/setup/code")
			if !firstStartRequest {
				http.Redirect(w, r, "/setup", http.StatusSeeOther)
				return
			}
			next.ServeHTTP(w, r)
			return
		}
		signedIn := s.signedIn(r, status)
		if r.URL.Path == "/login" {
			if signedIn && r.Method == http.MethodGet {
				http.Redirect(w, r, afterSignIn(r.URL.Query().Get("next")), http.StatusSeeOther)
				return
			}
			next.ServeHTTP(w, r)
			return
		}
		if !signedIn {
			refuse(w, r)
			return
		}
		setupRequest := r.URL.Path == "/setup" || strings.HasPrefix(r.URL.Path, "/setup/") || r.URL.Path == "/logout"
		if !status.done() && !setupRequest {
			http.Redirect(w, r, "/setup", http.StatusSeeOther)
			return
		}
		account := ""
		if status.done() {
			account = status.user
		}
		next.ServeHTTP(w, r.WithContext(ui.WithSidebar(r.Context(), account)))
	})
}
