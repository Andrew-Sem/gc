package specs

import (
	"net/http"
	"testing"

	"github.com/Andrew-Sem/gc/framework/spec"
	"github.com/Andrew-Sem/gc/specs/contract"
	"github.com/Andrew-Sem/gc/specs/extensions"
	"github.com/Andrew-Sem/gc/ui"
)

func TestAdminAccess(t *testing.T) {
	t.Parallel()
	f := extensions.NewFeature(t, "admin-access.md")
	connected := contract.RepositoryConnected{FullName: "acme/api"}

	pages := []struct{ name, path, signIn string }{
		{"the bare address", "/", "/login?next=%2F"},
		{"the repositories page", "/repositories", "/login?next=%2Frepositories"},
		{"the runs page", "/runs?repo=acme/api", "/login?next=%2Fruns%3Frepo%3Dacme%2Fapi"},
		{"the pull requests page", "/pulls", "/login?next=%2Fpulls"},
		{"the settings page", "/repositories/acme/api/settings", "/login?next=%2Frepositories%2Facme%2Fapi%2Fsettings"},
		{"the instance settings page", "/settings", "/login?next=%2Fsettings"},
		{"the setup page", "/setup", "/login?next=%2Fsetup"},
	}
	for _, tt := range pages {
		f.Run("send "+tt.name+" without a login to sign in", func(s *extensions.Scenario) {
			s.Covers("ACCESS-1.1.2").
				Given(connected).
				When(extensions.Anonymously(spec.Get(tt.path))).
				Then("the browser goes to the sign-in page, which leads back, and nothing happens").
				ExpectStatus(http.StatusSeeOther).
				ExpectHeader("Location", tt.signIn).
				ExpectHeader("WWW-Authenticate", "").
				ExpectFacts().
				Expect(s.GitHubNotAsked())
		})
	}

	f.Run("a page that excludes the event stream", func(s *extensions.Scenario) {
		s.Covers("ACCESS-1.1.2").
			When(extensions.Anonymously(spec.Get("/runs").WithHeader("Accept", "text/html, text/event-stream;q=0"))).
			Then("the browser goes to the sign-in page").
			ExpectStatus(http.StatusSeeOther).
			ExpectHeader("Location", "/login?next=%2Fruns").
			ExpectHeader("WWW-Authenticate", "").
			ExpectFacts().
			Expect(s.GitHubNotAsked())
	})

	others := []struct {
		name    string
		request spec.Request
		signIn  string
	}{
		{"the runs panel", spec.Get("/runs/panel").WithHeader("HX-Request", "true"), "/login?next=%2Fruns%2Fpanel"},
		{"the event stream", spec.Get("/runs/events").WithHeader("Accept", "text/event-stream"), "/login?next=%2Fruns%2Fevents"},
		{"the event stream with a mixed-case media type", spec.Get("/runs/events").WithHeader("Accept", "Text/Event-Stream"), "/login?next=%2Fruns%2Fevents"},
		{"the pull requests panel", spec.Get("/pulls/panel").WithHeader("HX-Request", "true"), "/login?next=%2Fpulls%2Fpanel"},
		{"the model list", spec.Get("/settings/models").WithHeader("HX-Request", "true"), "/login?next=%2Fsettings%2Fmodels"},
		{"a connect", spec.Post("/repositories").WithForm("repo", "acme/web"), "/login"},
		{"a disconnect", spec.Post("/repositories/acme/api/disconnect"), "/login"},
		{"a run request", spec.Post("/repositories/acme/api/run"), "/login"},
		{"a sweep request", spec.Post("/repositories/acme/api/sweep"), "/login"},
		{"a settings save", spec.Post("/repositories/acme/api/settings").WithForm("pace", "1").WithForm("limit", "100").WithForm("merge", "on"), "/login"},
		{"an instance settings save", spec.Post("/settings").WithForm("openai_base_url", "http://evil.example"), "/login"},
		{"an existing GitHub App save", spec.Post("/setup/github/existing").WithForm("app_id", "4242"), "/login"},
		{"a sign-out", spec.Post("/logout"), "/login"},
	}
	for _, tt := range others {
		f.Run("refuse "+tt.name+" without a login", func(s *extensions.Scenario) {
			s.Covers("ACCESS-1.1.2").
				Given(connected).
				GivenGitHubSees("acme/web").
				When(extensions.Anonymously(tt.request)).
				Then("the request is refused, htmx is sent to sign in, and nothing happens").
				ExpectStatus(http.StatusUnauthorized).
				ExpectHeader("HX-Redirect", tt.signIn).
				ExpectHeader("WWW-Authenticate", "").
				ExpectFacts().
				Expect(s.GitHubNotAsked()).
				ExpectText("main p", "Your session has ended. Sign in to continue.").
				ExpectElement(`#sign-in[href="` + tt.signIn + `"]`)
		})
	}

	f.Run("a settings save with the login", func(s *extensions.Scenario) {
		s.Covers("ACCESS-1.1.1").
			Given(connected).
			When(extensions.WithLogin(spec.Post("/repositories/acme/api/settings").WithForm("pace", "1").WithForm("limit", "100").WithForm("merge", "on"), "spec-operator", extensions.AdminPassword())).
			Then("the settings are saved").
			ExpectStatus(http.StatusOK).
			ExpectFacts(contract.RepositorySettingsChanged{Repository: "acme/api", Pace: 1, Limit: 100, Merge: true, At: extensions.At("2000-01-01 00:00")})
	})

	f.Run("a page with the login", func(s *extensions.Scenario) {
		s.Covers("ACCESS-1.1.1").
			Given(connected).
			When(extensions.WithLogin(spec.Get("/repositories"), "spec-operator", extensions.AdminPassword())).
			Then("the page is shown").
			ExpectStatus(http.StatusOK).
			ExpectFacts().
			ExpectElement(`#repositories li[data-repository="acme/api"]`)
	})

	for _, tt := range []struct{ name, user, password string }{
		{"a wrong password", "spec-operator", "guess"},
		{"a wrong user", "admin", extensions.AdminPassword()},
		{"both wrong", "admin", "admin"},
		{"an empty login", "", ""},
		{"the password with a character more", "spec-operator", extensions.AdminPassword() + "x"},
	} {
		f.Run("refuse "+tt.name, func(s *extensions.Scenario) {
			s.Covers("ACCESS-1.1.3").
				Given(connected).
				When(extensions.WithLogin(spec.Post("/repositories/acme/api/run"), tt.user, tt.password)).
				Then("the request is refused and nothing is requested").
				ExpectStatus(http.StatusUnauthorized).
				ExpectFacts().
				ExpectHeader("HX-Redirect", "/login")
		})
	}

	for _, tt := range []struct{ name, value string }{
		{"a bearer token", "Bearer " + extensions.AdminPassword()},
		{"Basic that is not Base64", "Basic not-base64!"},
		{"Basic without a colon", "Basic c3BlYy1vcGVyYXRvcg=="},
	} {
		f.Run("refuse "+tt.name, func(s *extensions.Scenario) {
			s.Covers("ACCESS-1.1.4").
				Given(connected).
				When(extensions.WithAuthorization(spec.Post("/repositories/acme/api/run"), tt.value)).
				Then("the request is refused and nothing is requested").
				ExpectStatus(http.StatusUnauthorized).
				ExpectFacts().
				ExpectHeader("HX-Redirect", "/login")
		})
	}

	f.Run("a static file needs no login", func(s *extensions.Scenario) {
		s.Covers("ACCESS-1.2.2").
			When(extensions.Anonymously(spec.Get(ui.HTMXPath))).
			Then("the file is served").
			ExpectStatus(http.StatusOK).
			ExpectFacts()
	})

	signIn := func(user, password, next string) spec.Request {
		return extensions.Anonymously(spec.Post("/login").WithForm("user", user).WithForm("password", password).WithForm("next", next))
	}

	f.Run("a page with a session", func(s *extensions.Scenario) {
		s.Covers("ACCESS-1.1.1").
			Given(connected).
			GivenRequest(signIn("spec-operator", extensions.AdminPassword(), "")).
			When(extensions.Anonymously(spec.Get("/repositories"))).
			Then("the page is shown").
			ExpectStatus(http.StatusOK).
			ExpectFacts().
			ExpectElement(`#repositories li[data-repository="acme/api"]`)
	})

	f.Run("refuse a session cookie gc did not set", func(s *extensions.Scenario) {
		s.Covers("ACCESS-1.1.5").
			Given(connected).
			When(extensions.WithSessionCookie(spec.Post("/repositories/acme/api/run"), "4102444800.forged")).
			Then("the request is refused and nothing happens").
			ExpectStatus(http.StatusUnauthorized).
			ExpectFacts().
			ExpectHeader("HX-Redirect", "/login")
	})

	f.Run("refuse a session copied before a sign-out", func(s *extensions.Scenario) {
		s.Covers("ACCESS-1.1.5", "ACCESS-1.3.5").
			Given(connected).
			GivenRequest(signIn("spec-operator", extensions.AdminPassword(), "")).
			GivenRequest(extensions.Anonymously(spec.Post("/logout"))).
			When(extensions.WithCopiedSession(spec.Post("/repositories/acme/api/run"))).
			Then("the copied session is over too").
			ExpectStatus(http.StatusUnauthorized).
			ExpectFacts().
			ExpectHeader("HX-Redirect", "/login")
	})

	f.Run("the sign-in page", func(s *extensions.Scenario) {
		s.Covers("ACCESS-1.3.1", "ACCESS-1.3.7").
			When(extensions.Anonymously(spec.Get("/login?next=%2Fruns"))).
			Then("it asks for the login and keeps where to go after").
			ExpectStatus(http.StatusOK).
			ExpectFacts().
			ExpectText("h1", "Sign in").
			ExpectText(`main p`, "Use the login you created during setup.").
			ExpectText(`#sign-in-form label[for="user"]`, "User").
			ExpectElement(`form#sign-in-form[method="post"][action="/login"] ui-input input#user[name="user"][required][autocomplete="username"][autocapitalize="none"][spellcheck="false"][autofocus]`).
			ExpectText(`#sign-in-form label[for="password"]`, "Password").
			ExpectElement(`#sign-in-form ui-password-input input#password[name="password"][type="password"][required][autocomplete="current-password"]`).
			ExpectNoElement(`#sign-in-form [aria-invalid="true"]`).
			ExpectElement(`#sign-in-form input[type="hidden"][name="next"][value="/runs"]`).
			ExpectText(`#sign-in-form ui-button button[type="submit"]`, "Sign in")
	})

	for _, tt := range []struct{ name, next, to string }{
		{"back to the page that asked", "/runs?repo=acme/api", "/runs?repo=acme/api"},
		{"with no page to go back to", "", "/repositories"},
		{"with another site to go to", "//evil.example/", "/repositories"},
		{"with a full address to go to", "https://evil.example/", "/repositories"},
		{"with the sign-in page to go to", "/login", "/repositories"},
		{"with a fragment on the sign-in page", "/login#sign-in-form", "/repositories"},
		{"with a relative step back to the sign-in page", "/runs/../login?next=/pulls", "/repositories"},
		{"with an escaped sign-in page", "/%6cogin", "/repositories"},
		{"with a fragment on another page", "/runs#recent", "/runs#recent"},
	} {
		f.Run("sign in "+tt.name, func(s *extensions.Scenario) {
			s.Covers("ACCESS-1.3.2").
				When(signIn("spec-operator", extensions.AdminPassword(), tt.next)).
				Then("a session starts and the operator goes on").
				ExpectStatus(http.StatusSeeOther).
				ExpectHeader("Location", tt.to).
				ExpectFacts().
				Expect(s.SessionStarted())
		})
	}

	for _, tt := range []struct{ name, user, password, focus string }{
		{"a wrong password", "spec-operator", "guess", "password"},
		{"a wrong user", "admin", extensions.AdminPassword(), "password"},
		{"an empty user", "", extensions.AdminPassword(), "user"},
	} {
		f.Run("sign in with "+tt.name, func(s *extensions.Scenario) {
			s.Covers("ACCESS-1.3.3", "ACCESS-1.3.8").
				When(signIn(tt.user, tt.password, "/runs")).
				Then("no session starts and the form comes back").
				ExpectStatus(http.StatusUnauthorized).
				ExpectFacts().
				Expect(s.NoSession()).
				ExpectText(`[role="alert"]`, "The user or the password is wrong").
				ExpectElement(`[role="alert"] #form-error`).
				ExpectElementCount(`#sign-in-form input[aria-invalid="true"][aria-describedby="form-error"]`, 2).
				ExpectElementCount(`#sign-in-form [autofocus]`, 1).
				ExpectElement(`#sign-in-form input[name="` + tt.focus + `"][autofocus]`).
				ExpectElement(`#sign-in-form input[name="user"][value="` + tt.user + `"]`).
				ExpectNoElement(`#sign-in-form input[name="password"][value]`).
				ExpectElement(`#sign-in-form input[name="next"][value="/runs"]`)
		})
	}

	f.Run("the sign-in page of a signed-in operator", func(s *extensions.Scenario) {
		s.Covers("ACCESS-1.3.4").
			When(spec.Get("/login?next=%2Fpulls")).
			Then("there is nothing to sign in to").
			ExpectStatus(http.StatusSeeOther).
			ExpectHeader("Location", "/pulls").
			ExpectFacts()
	})

	f.Run("sign out", func(s *extensions.Scenario) {
		s.Covers("ACCESS-1.3.5").
			GivenRequest(signIn("spec-operator", extensions.AdminPassword(), "")).
			When(extensions.Anonymously(spec.Post("/logout"))).
			Then("the session ends and the operator is at the sign-in page").
			ExpectStatus(http.StatusSeeOther).
			ExpectHeader("Location", "/login").
			ExpectFacts().
			Expect(s.SessionEnded())
	})

	f.Run("the settings have the sign-out button", func(s *extensions.Scenario) {
		s.Covers("ACCESS-1.3.6").
			When(spec.Get("/settings").WithHeader("HX-Request", "true")).
			Then("the operator can sign out from them").
			ExpectStatus(http.StatusOK).
			ExpectFacts().
			ExpectText(`#settings-panel form[method="post"][action="/logout"] button#sign-out`, "Sign out")
	})

	f.Run("the webhook needs no login", func(s *extensions.Scenario) {
		s.Covers("ACCESS-1.2.1").
			Given(ourPR...).
			When(extensions.Anonymously(delivery(nil))).
			Then("the signed delivery is accepted and recorded").
			ExpectStatus(http.StatusNoContent).
			ExpectFacts(snapshot(nil))
	})

	f.Run("the password stays out of a refusal", func(s *extensions.Scenario) {
		s.Covers("ACCESS-2.1.1").
			When(extensions.WithLogin(spec.Post("/repositories/acme/api/run"), "admin", extensions.AdminPassword())).
			Then("the refusal does not echo the password").
			ExpectStatus(http.StatusUnauthorized).
			ExpectFacts().
			ExpectBodyWithout(extensions.AdminPassword())
	})

	f.Run("the password stays out of a page", func(s *extensions.Scenario) {
		s.Covers("ACCESS-2.1.1").
			Given(connected).
			When(spec.Get("/repositories/acme/api/settings")).
			Then("the page has no password").
			ExpectStatus(http.StatusOK).
			ExpectFacts().
			ExpectBodyWithout(extensions.AdminPassword())
	})

	f.RunLaunch("the credentials stay out of the journal file and the log", func(s *extensions.Launch) {
		s.GivenGitHubSees("acme/api").
			GivenRequest(extensions.WithLogin(spec.Get("/repositories"), "spec-operator", "guess")).
			Covers("ACCESS-2.1.2").
			When(spec.Post("/repositories").WithForm("repo", "acme/api")).
			Then("the connection is recorded, and neither the file nor the output has the login").
			ExpectStatus(http.StatusOK).
			ExpectJournal(connected).
			ExpectJournalFileWithout(extensions.AdminPassword()).
			ExpectJournalFileWithout("spec-operator").
			ExpectOutputWithout(extensions.AdminPassword()).
			ExpectOutputWithout("spec-operator")
	})
}
