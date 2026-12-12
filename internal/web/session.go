package web

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"mime"
	"net/http"
	"net/url"
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/Andrew-Sem/gc/specs/contract"
)

const (
	sessionCookie   = "gc_session"
	sessionLifetime = 30 * 24 * time.Hour
)

// A session is its expiry signed with a key made from the saved login and the sessions secret, so
// saving another login or signing out ends every session, and gc keeps nothing per session.
func sessionValue(user, signing string, expires int64) string {
	key := sha256.Sum256([]byte("gc session\x00" + user + "\x00" + signing))
	mac := hmac.New(sha256.New, key[:])
	mac.Write([]byte(strconv.FormatInt(expires, 10)))
	return strconv.FormatInt(expires, 10) + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

// sessionSigning is what a session is signed with besides the user.
func sessionSigning(vault contract.Vault) string {
	return vault.Secret(contract.SecretAdminPassword) + "\x00" + vault.Secret(contract.SecretSessions)
}

func validSession(value, user, signing string, now time.Time) bool {
	expires, _, found := strings.Cut(value, ".")
	unix, err := strconv.ParseInt(expires, 10, 64)
	if !found || err != nil || now.Unix() >= unix || user == "" {
		return false
	}
	return hmac.Equal([]byte(value), []byte(sessionValue(user, signing, unix)))
}

func startSession(w http.ResponseWriter, r *http.Request, user string, vault contract.Vault) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookie,
		Value:    sessionValue(user, sessionSigning(vault), time.Now().Add(sessionLifetime).Unix()),
		Path:     "/",
		MaxAge:   int(sessionLifetime.Seconds()),
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https",
	})
}

func endSession(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: "", Path: "/", MaxAge: -1, HttpOnly: true, SameSite: http.SameSiteLaxMode})
}

// signedIn is a request with a live session, or with the login in an Authorization: Basic header,
// as a script sends it.
func (s *server) signedIn(r *http.Request, status setupStatus) bool {
	if cookie, err := r.Cookie(sessionCookie); err == nil && validSession(cookie.Value, status.user, sessionSigning(s.deps.Vault), time.Now()) {
		return true
	}
	user, password, ok := r.BasicAuth()
	return ok && s.logins.check(user, password, status.user, s.deps.Vault.Secret(contract.SecretAdminPassword))
}

// afterSignIn is where a sign-in leads: back to the page that asked for it, when that is a page
// of gc.
func afterSignIn(next string) string {
	destination, err := url.Parse(next)
	if err != nil || !strings.HasPrefix(next, "/") || strings.HasPrefix(next, "//") ||
		strings.HasPrefix(next, `/\`) || path.Clean(destination.Path) == "/login" {
		return "/repositories"
	}
	return next
}

func acceptsEventStream(r *http.Request) bool {
	for _, header := range r.Header.Values("Accept") {
		for item := range strings.SplitSeq(header, ",") {
			mediaType, params, err := mime.ParseMediaType(item)
			if err != nil || mediaType != "text/event-stream" {
				continue
			}
			quality, err := strconv.ParseFloat(params["q"], 64)
			if params["q"] == "" || err == nil && quality > 0 {
				return true
			}
		}
	}
	return false
}

// refuse answers a request without a session. A page goes to the sign-in page and comes back
// after it; anything else, such as a form send, a panel, or the event stream, gets a 401, and
// htmx is told to open the sign-in page.
func refuse(w http.ResponseWriter, r *http.Request) {
	signIn := "/login?next=" + url.QueryEscape(r.URL.RequestURI())
	page := r.Method == http.MethodGet && r.Header.Get("HX-Request") == "" && !acceptsEventStream(r)
	if page {
		http.Redirect(w, r, signIn, http.StatusSeeOther)
		return
	}
	if r.Method != http.MethodGet {
		signIn = "/login"
	}
	w.Header().Set("HX-Redirect", signIn)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusUnauthorized)
	_ = refusalView(signIn).Render(r.Context(), w)
}

type signInForm struct {
	user, next, problem string
}

func (s *server) signInPage(w http.ResponseWriter, r *http.Request) {
	s.renderSignIn(w, r, http.StatusOK, signInForm{next: r.URL.Query().Get("next")})
}

func (s *server) signIn(w http.ResponseWriter, r *http.Request) {
	status := statusOf(s.deps.Vault)
	form := signInForm{user: strings.TrimSpace(r.FormValue("user")), next: r.FormValue("next")}
	hash := s.deps.Vault.Secret(contract.SecretAdminPassword)
	if !s.logins.check(form.user, r.FormValue("password"), status.user, hash) {
		form.problem = "The user or the password is wrong"
		s.renderSignIn(w, r, http.StatusUnauthorized, form)
		return
	}
	startSession(w, r, status.user, s.deps.Vault)
	http.Redirect(w, r, afterSignIn(form.next), http.StatusSeeOther)
}

// signOut ends every session, on every browser, not only this one.
func (s *server) signOut(w http.ResponseWriter, r *http.Request) {
	s.deps.Vault.SetSecrets(map[string]string{contract.SecretSessions: s.newToken() + time.Now().UTC().Format(time.RFC3339Nano)})
	endSession(w)
	http.Redirect(w, r, "/login", http.StatusSeeOther)
}

func (s *server) renderSignIn(w http.ResponseWriter, r *http.Request, status int, form signInForm) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_ = signInView(form).Render(r.Context(), w)
}
