package extensions

import (
	"encoding/base64"
	"net/http"
	"sync"

	"github.com/Andrew-Sem/gc/framework/spec"
)

const (
	fakeAdminUser     = "spec-operator"
	fakeAdminPassword = "spec-admin-password"
)

func AdminPassword() string {
	return fakeAdminPassword
}

// Requests of a scenario come from the operator unless they set Authorization themselves.
func asOperator(r *http.Request) {
	if _, set := r.Header["Authorization"]; !set {
		r.SetBasicAuth(fakeAdminUser, fakeAdminPassword)
	}
}

func Anonymously(r spec.Request) spec.Request {
	return r.WithHeader("Authorization", "")
}

func WithLogin(r spec.Request, user, password string) spec.Request {
	return r.WithHeader("Authorization", "Basic "+base64.StdEncoding.EncodeToString([]byte(user+":"+password)))
}

func WithAuthorization(r spec.Request, value string) spec.Request {
	return r.WithHeader("Authorization", value)
}

func operatorGet(url string) (*http.Response, error) {
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	asOperator(req)
	return http.DefaultClient.Do(req)
}

// browser keeps the cookies gc sets across the requests of a scenario, as a browser would.
type browser struct {
	mu      sync.Mutex
	cookies map[string]*http.Cookie
	// first is the first session gc set, kept after the browser lost it, to replay it later.
	first *http.Cookie
	// last is the session cookie of the latest response that set one.
	last *http.Cookie
}

const copiedSession = "X-Spec-Copied-Session"

func (b *browser) send(r *http.Request) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if r.Header.Get(copiedSession) != "" {
		r.Header.Del(copiedSession)
		if b.first != nil {
			r.Header.Set("Cookie", b.first.Name+"="+b.first.Value)
		}
		return
	}
	if _, set := r.Header["Cookie"]; set {
		return
	}
	for _, c := range b.cookies {
		r.AddCookie(&http.Cookie{Name: c.Name, Value: c.Value})
	}
}

func (b *browser) keep(header http.Header) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.last = nil
	for _, line := range header.Values("Set-Cookie") {
		c, err := http.ParseSetCookie(line)
		if err != nil {
			continue
		}
		if b.cookies == nil {
			b.cookies = map[string]*http.Cookie{}
		}
		if c.Name == sessionCookie {
			b.last = c
			if b.first == nil && c.MaxAge >= 0 {
				b.first = c
			}
		}
		if c.MaxAge < 0 {
			delete(b.cookies, c.Name)
		} else {
			b.cookies[c.Name] = c
		}
	}
}

const sessionCookie = "gc_session"

// WithCopiedSession sends the first session gc set in the scenario, as someone who copied it
// before a sign-out would.
func WithCopiedSession(r spec.Request) spec.Request {
	return Anonymously(r).WithHeader(copiedSession, "1")
}

func WithSessionCookie(r spec.Request, value string) spec.Request {
	return Anonymously(r).WithHeader("Cookie", sessionCookie+"="+value)
}

type sessionProblem string

func (p sessionProblem) String() string { return string(p) }

// SessionStarted checks the response set a session cookie only gc's pages can read, which
// browsers keep for 30 days and send with same-site requests.
func (s *Scenario) SessionStarted() func() spec.Problem {
	return func() spec.Problem {
		s.browser.mu.Lock()
		c := s.browser.last
		s.browser.mu.Unlock()
		switch {
		case c == nil || c.MaxAge < 0:
			return sessionProblem("expected a gc_session cookie, got none")
		case !c.HttpOnly || c.SameSite != http.SameSiteLaxMode || c.Path != "/" || c.MaxAge != 30*24*60*60:
			return sessionProblem("expected gc_session with HttpOnly, SameSite=Lax, Path=/ and Max-Age=2592000, got " + c.String())
		}
		return nil
	}
}

// SessionEnded checks the response removed the session cookie.
func (s *Scenario) SessionEnded() func() spec.Problem {
	return func() spec.Problem {
		s.browser.mu.Lock()
		c := s.browser.last
		s.browser.mu.Unlock()
		if c == nil || c.MaxAge >= 0 {
			return sessionProblem("expected the gc_session cookie removed")
		}
		return nil
	}
}

// NoSession checks the response set no session cookie.
func (s *Scenario) NoSession() func() spec.Problem {
	return func() spec.Problem {
		s.browser.mu.Lock()
		c := s.browser.last
		s.browser.mu.Unlock()
		if c != nil {
			return sessionProblem("expected no gc_session cookie, got " + c.String())
		}
		return nil
	}
}
