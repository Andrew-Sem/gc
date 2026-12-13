package specs

import (
	"net/http"
	"strings"
	"testing"

	"github.com/Andrew-Sem/gc/framework/spec"
	"github.com/Andrew-Sem/gc/specs/contract"
	"github.com/Andrew-Sem/gc/specs/extensions"
	"github.com/Andrew-Sem/gc/ui"
)

const (
	codeForm   = `form#setup-code[method="post"][action="/setup/code"]`
	loginForm  = `form#setup-login[method="post"][action="/setup/login"]`
	appForm    = `form#github-app[method="post"][action="/setup/github"]`
	keyForm    = `form#openai-key[method="post"][action="/setup/openai"]`
	setupAlert = `[role="alert"]`
)

func TestSetup(t *testing.T) {
	t.Parallel()
	f := extensions.NewFeature(t, "setup.md")
	at := extensions.At("2000-01-01 00:00")
	connected := contract.RepositoryConnected{FullName: "acme/api"}
	login := func(code, user, password string) spec.Request {
		return spec.Post("/setup/login").WithForm("code", code).WithForm("user", user).WithForm("password", password)
	}
	startApp := func(publicURL, organization string) spec.Request {
		return spec.Post("/setup/github").WithForm("public_url", publicURL).WithForm("organization", organization)
	}
	comeBack := func(code, state string) spec.Request {
		return spec.Get("/setup/github/callback?code=" + code + "&state=" + state)
	}
	checkCode := func(code string) spec.Request {
		return spec.Post("/setup/code").WithForm("code", code)
	}
	saveKey := func(key string) spec.Request {
		return spec.Post("/setup/openai").WithForm("openai_api_key", key)
	}
	expectFieldError := func(s *extensions.Scenario, name, hint string) {
		description := strings.TrimSpace("form-error " + hint)
		s.ExpectElement(setupAlert+` #form-error`).
			ExpectElement(`input[name="`+name+`"][autofocus][aria-invalid="true"][aria-describedby="`+description+`"], textarea[name="`+name+`"][autofocus][aria-invalid="true"][aria-describedby="`+description+`"]`).
			ExpectElementCount(`input[aria-invalid="true"], textarea[aria-invalid="true"]`, 1).
			ExpectElementCount(`input[autofocus], textarea[autofocus]`, 1)
		if hint != "" {
			s.ExpectElement("#" + hint)
		}
	}
	expectOpenStep := func(s *extensions.Scenario, step string) {
		s.ExpectElement(`#setup-progress > [data-progress="`+step+`"][aria-current="step"]`).
			ExpectElementCount(`#setup-progress [aria-current]`, 1)
	}

	// SETUP-1.1. The setup code

	f.RunLaunch("a first start prints the setup code", func(s *extensions.Launch) {
		s.GivenFirstStart().
			Covers("SETUP-1.1.1").
			WhenStarted().
			Then("the output says where to go and which code to enter").
			ExpectServing().
			ExpectOutput("Setup: open http://" + s.Address() + "/setup and enter the code ")
	})

	f.RunLaunch("a start with a saved login prints no setup code", func(s *extensions.Launch) {
		s.Covers("SETUP-1.1.2", "SETUP-1.1.4").
			WhenStarted().
			Then("there is nothing to set up for the login").
			ExpectServing().
			ExpectOutputWithout("Setup:")
	})

	f.RunLaunch("a start with setup half done says where to finish it", func(s *extensions.Launch) {
		s.GivenNoOpenAIKey().
			Covers("SETUP-1.1.4").
			WhenStarted().
			Then("the output leads back to setup, with no code").
			ExpectServing().
			ExpectOutput("Setup: open http://" + s.Address() + "/setup to finish it").
			ExpectOutputWithout("enter the code")
	})

	for _, tt := range []struct {
		name    string
		request spec.Request
	}{
		{"the bare address", spec.Get("/")},
		{"the repositories page", spec.Get("/repositories")},
		{"the runs page", spec.Get("/runs")},
		{"the instance settings page", spec.Get("/settings")},
		{"the sign-in page", spec.Get("/login")},
		{"a sign-in", spec.Post("/login").WithForm("user", "operator").WithForm("password", "correct horse battery")},
		{"a connect", spec.Post("/repositories").WithForm("repo", "acme/api")},
		{"a key save", saveKey("sk-early")},
		{"an app start", startApp("https://gc.example.com", "")},
		{"a return from GitHub", comeBack("spec-code", extensions.SetupState())},
	} {
		f.Run("before the login is saved, send "+tt.name+" to setup", func(s *extensions.Scenario) {
			s.GivenFirstStart().
				Covers("SETUP-1.1.3").
				When(extensions.Anonymously(tt.request)).
				Then("the request goes to the setup page and nothing happens").
				ExpectStatus(http.StatusSeeOther).
				ExpectHeader("Location", "/setup").
				ExpectFacts().
				Expect(s.NothingSaved()).
				Expect(s.GitHubAskedForApps()).
				Expect(s.GitHubNotAsked())
		})
	}

	f.Run("before the login is saved, static files are served", func(s *extensions.Scenario) {
		s.GivenFirstStart().
			Covers("SETUP-1.1.3").
			When(extensions.Anonymously(spec.Get(ui.HTMXPath))).
			Then("the setup page can load its scripts").
			ExpectStatus(http.StatusOK).
			ExpectFacts()
	})

	// SETUP-1.2. Saving the login

	f.Run("the setup page before the login is saved", func(s *extensions.Scenario) {
		s.GivenFirstStart().
			Covers("SETUP-1.2.1", "SETUP-1.2.11").
			When(extensions.Anonymously(spec.Get("/setup"))).
			Then("it asks for the code alone").
			ExpectStatus(http.StatusOK).
			ExpectFacts().
			ExpectText(`h1`, "Setup").
			ExpectElement(codeForm+` input[name="code"][autofocus][autocomplete="one-time-code"][inputmode="text"][aria-describedby="setup-code-hint"]`).
			ExpectText(`#setup-code-hint`, "Find the 8-character code in the startup logs for gc. Enter or paste it to continue automatically.").
			ExpectElement(codeForm+` ui-otp-input[name="code"][max-length="8"]`).
			ExpectElementCount(codeForm+` ui-otp-input-slot`, 8).
			ExpectText(codeForm+` ui-button button[type="submit"]`, "Continue").
			ExpectNoElement(`input[name="user"], input[name="password"]`).
			ExpectNoElement(`[data-step="github"], [data-step="openai"]`)
	})

	f.Run("save the login with the setup code", func(s *extensions.Scenario) {
		s.GivenFirstStart().
			Covers("SETUP-1.2.2").
			When(extensions.Anonymously(login(extensions.SetupCode(), "operator", "correct horse battery"))).
			Then("the login is saved and the operator goes on with setup").
			ExpectStatus(http.StatusSeeOther).
			ExpectHeader("Location", "/setup").
			ExpectFacts(contract.LoginSaved{At: at}).
			Expect(s.LoginSaved("operator", "correct horse battery"))
	})

	f.RunOverlap("two overlapping login saves", func(s *extensions.Overlap) {
		s.Covers("SETUP-1.2.10").
			WhenFirstLoginsOverlap(login(extensions.SetupCode(), "first", "first password"), login(extensions.SetupCode(), "other", "second password")).
			Then("only the first completed save sets the login and starts a session").
			ExpectOnlyOneLoginAndSession().
			ExpectOneFact(contract.LoginSaved{})
	})

	f.Run("the saved login signs the operator in", func(s *extensions.Scenario) {
		s.GivenFirstStart().
			Covers("SETUP-1.2.9").
			GivenRequest(extensions.Anonymously(login(extensions.SetupCode(), "operator", "correct horse battery"))).
			When(extensions.Anonymously(spec.Get("/setup"))).
			Then("the next step opens with no sign-in").
			ExpectStatus(http.StatusOK).
			ExpectFacts().
			ExpectElement(appForm)
	})

	f.Run("a login save starts a session", func(s *extensions.Scenario) {
		s.GivenFirstStart().
			Covers("SETUP-1.2.9").
			When(extensions.Anonymously(login(extensions.SetupCode(), "operator", "correct horse battery"))).
			Then("the browser gets the session cookie").
			ExpectStatus(http.StatusSeeOther).
			ExpectFacts(contract.LoginSaved{At: at}).
			Expect(s.SessionStarted())
	})

	f.Run("the setup code in another form", func(s *extensions.Scenario) {
		s.GivenFirstStart().
			Covers("SETUP-1.2.3").
			When(extensions.Anonymously(login(" "+strings.ToLower(strings.Replace(extensions.SetupCode(), "-", " ", 1))+" ", "operator", "correct horse battery"))).
			Then("spaces, case, and the dash do not matter").
			ExpectStatus(http.StatusSeeOther).
			ExpectFacts(contract.LoginSaved{At: at}).
			Expect(s.LoginSaved("operator", "correct horse battery"))
	})

	for _, tt := range []struct{ name, code string }{
		{"a wrong setup code", "AAAA-BBBB"},
		{"no setup code", ""},
	} {
		f.Run("refuse a login with "+tt.name, func(s *extensions.Scenario) {
			s.GivenFirstStart().
				Covers("SETUP-1.2.4", "SETUP-1.2.12").
				When(extensions.Anonymously(login(tt.code, "operator", "correct horse battery"))).
				Then("nothing is saved, and the operator is back at an empty code").
				ExpectStatus(http.StatusForbidden).
				ExpectFacts().
				Expect(s.NothingSaved()).
				ExpectText(setupAlert, "The setup code does not match. Find it in gc's output.").
				ExpectElement(codeForm).
				ExpectNoElement(codeForm + ` input[name="code"][value]`).
				ExpectNoElement(`input[name="user"], input[name="password"]`)
			expectFieldError(s, "code", "setup-code-hint")
		})
	}

	for _, tt := range []struct{ name, user, password, field, hint string }{
		{"an empty user", "  ", "correct horse battery", "user", ""},
		{"a password of 11 characters", "operator", "short-pass1", "password", "password-hint"},
	} {
		f.Run("refuse a login with "+tt.name, func(s *extensions.Scenario) {
			s.GivenFirstStart().
				Covers("SETUP-1.2.5", "SETUP-1.2.14").
				When(extensions.Anonymously(login(extensions.SetupCode(), tt.user, tt.password))).
				Then("nothing is saved, and the code stays accepted").
				ExpectStatus(http.StatusUnprocessableEntity).
				ExpectFacts().
				Expect(s.NothingSaved()).
				ExpectText(setupAlert, "Enter a user and a password of at least 12 characters").
				ExpectElement(`#setup-code-accepted ui-otp-input[disabled]`).
				ExpectElement(loginForm + ` input[type="hidden"][name="code"][value="` + extensions.SetupCode() + `"]`).
				ExpectElement(loginForm + ` input[name="user"][value="` + strings.TrimSpace(tt.user) + `"]`).
				ExpectNoElement(loginForm + ` input[name="password"][value]`)
			expectFieldError(s, tt.field, tt.hint)
		})
	}

	f.Run("a password of 12 characters is enough", func(s *extensions.Scenario) {
		s.GivenFirstStart().
			Covers("SETUP-1.2.5").
			When(extensions.Anonymously(login(extensions.SetupCode(), "operator", "twelve-chars"))).
			Then("the login is saved").
			ExpectStatus(http.StatusSeeOther).
			ExpectFacts(contract.LoginSaved{At: at}).
			Expect(s.LoginSaved("operator", "twelve-chars"))
	})

	f.Run("a right code unlocks the login fields", func(s *extensions.Scenario) {
		s.GivenFirstStart().
			Covers("SETUP-1.2.8", "SETUP-1.2.3", "SETUP-1.2.13").
			When(extensions.Anonymously(checkCode(strings.ToLower(extensions.SetupCode())))).
			Then("the code is shown accepted and locked, the login fields follow, and nothing is saved").
			ExpectStatus(http.StatusOK).
			ExpectFacts().
			Expect(s.NothingSaved()).
			ExpectElement(`#setup-code-accepted ui-otp-input[disabled]:not([name])`).
			ExpectText(`#setup-code-accepted [data-accepted]`, "Code accepted").
			ExpectNoElement(codeForm).
			ExpectElement(loginForm+` input[type="hidden"][name="code"][value="`+extensions.SetupCode()+`"]`).
			ExpectText(loginForm+` p`, "Create the login you’ll use to manage gc.").
			ExpectText(loginForm+` label[for="user"]`, "User").
			ExpectElement(loginForm+` ui-input input#user[name="user"][required][autofocus][autocomplete="username"][autocapitalize="none"][spellcheck="false"]`).
			ExpectText(loginForm+` label[for="password"]`, "Password").
			ExpectElement(loginForm+` ui-password-input input#password[name="password"][type="password"][required][minlength="12"][autocomplete="new-password"][aria-describedby="password-hint"]`).
			ExpectText(`#password-hint`, "Use at least 12 characters.").
			ExpectText(loginForm+` ui-button button[type="submit"]`, "Save login")
	})

	for _, tt := range []struct{ name, code string }{
		{"a wrong code", "AAAA-BBBB"},
		{"no code", ""},
	} {
		f.Run("a code check with "+tt.name, func(s *extensions.Scenario) {
			s.GivenFirstStart().
				Covers("SETUP-1.2.8", "SETUP-1.2.4", "SETUP-1.2.12").
				When(extensions.Anonymously(checkCode(tt.code))).
				Then("the login fields stay locked away").
				ExpectStatus(http.StatusForbidden).
				ExpectFacts().
				ExpectText(setupAlert, "The setup code does not match. Find it in gc's output.").
				ExpectElement(codeForm).
				ExpectNoElement(`input[name="user"], #setup-code-accepted`)
			expectFieldError(s, "code", "setup-code-hint")
		})
	}

	f.Run("a code check once the login is saved", func(s *extensions.Scenario) {
		s.Covers("SETUP-1.2.8", "SETUP-1.2.6").
			When(checkCode(extensions.SetupCode())).
			Then("there is no login to unlock").
			ExpectStatus(http.StatusConflict).
			ExpectFacts().
			ExpectText(setupAlert, "The login is already saved")
	})

	f.Run("a code check without credentials once the login is saved", func(s *extensions.Scenario) {
		s.Covers("SETUP-1.2.6").
			When(extensions.Anonymously(checkCode(extensions.SetupCode()))).
			Then("it is an admin request and is refused").
			ExpectStatus(http.StatusUnauthorized).
			ExpectFacts()
	})

	f.Run("a login save once the login is saved", func(s *extensions.Scenario) {
		s.Covers("SETUP-1.2.6").
			When(login(extensions.SetupCode(), "intruder", "correct horse battery")).
			Then("the saved login stays").
			ExpectStatus(http.StatusConflict).
			ExpectFacts().
			Expect(s.NothingSaved()).
			ExpectText(setupAlert, "The login is already saved")
	})

	f.Run("a login save without credentials once the login is saved", func(s *extensions.Scenario) {
		s.Covers("SETUP-1.2.6").
			When(extensions.Anonymously(login(extensions.SetupCode(), "intruder", "correct horse battery"))).
			Then("it is an admin request and is refused").
			ExpectStatus(http.StatusUnauthorized).
			ExpectFacts().
			Expect(s.NothingSaved())
	})

	f.Run("the password stays out of the answer and the facts", func(s *extensions.Scenario) {
		s.GivenFirstStart().
			Covers("SETUP-1.2.7").
			When(extensions.Anonymously(login(extensions.SetupCode(), "operator", "correct horse battery"))).
			Then("only a hash of it is kept").
			ExpectStatus(http.StatusSeeOther).
			ExpectFacts(contract.LoginSaved{At: at}).
			ExpectBodyWithout("correct horse battery").
			Expect(s.LoginSaved("operator", "correct horse battery"))
	})

	f.RunLaunch("the password stays out of the journal file and the output", func(s *extensions.Launch) {
		s.GivenFirstStart().
			Covers("SETUP-1.2.7").
			WhenLoginSavedWithTheCode("spec-operator", extensions.AdminPassword()).
			Then("the login is saved, and neither the file nor the output has the password").
			ExpectStatus(http.StatusOK).
			ExpectJournalKinds("LoginSaved").
			ExpectJournalFileWithout(extensions.AdminPassword()).
			ExpectOutputWithout(extensions.AdminPassword())
	})

	// SETUP-2. The setup page

	f.Run("the setup page once everything is set up", func(s *extensions.Scenario) {
		s.Covers("SETUP-2.2.4").
			When(spec.Get("/setup")).
			Then("the operator goes to the repositories, and nothing happens").
			ExpectStatus(http.StatusSeeOther).
			ExpectHeader("Location", "/repositories").
			ExpectFacts().
			Expect(s.NothingSaved())
	})

	f.Run("the wizard before the GitHub App and the key", func(s *extensions.Scenario) {
		s.GivenNoGitHubApp().
			GivenNoOpenAIKey().
			Covers("SETUP-2.1.1", "SETUP-2.1.2", "SETUP-2.1.3", "SETUP-2.2.1", "SETUP-2.2.2").
			When(spec.Get("/setup")).
			Then("only the GitHub step is on screen, and the progress bar says where the operator is").
			ExpectStatus(http.StatusOK).
			ExpectFacts().
			ExpectNoElement(`aside, nav`).
			ExpectElement(`#setup-progress > [data-progress="login"]:nth-child(1)[data-state="done"]`).
			ExpectElement(`#setup-progress > [data-progress="github"]:nth-child(2)[data-state="current"]`).
			ExpectElement(`#setup-progress > [data-progress="openai"]:nth-child(3)[data-state="todo"]`).
			ExpectText(`#setup-progress`, "Login GitHub App OpenAI key").
			ExpectElementCount(`#setup [data-step]`, 1).
			ExpectElement(`#setup > [data-step="github"][data-current]:not([data-done]) ` + appForm).
			ExpectNoElement(keyForm).
			ExpectNoElement(`[data-step="login"]`)
	})

	f.Run("the wizard with the app and without the key", func(s *extensions.Scenario) {
		s.GivenNoOpenAIKey().
			Covers("SETUP-2.2.1", "SETUP-2.2.2", "SETUP-2.2.3", "SETUP-2.2.6").
			When(spec.Get("/setup")).
			Then("only the key step is on screen").
			ExpectStatus(http.StatusOK).
			ExpectFacts().
			ExpectNoElement(`aside, nav`).
			ExpectElement(`#setup-progress > [data-progress="github"][data-state="done"]`).
			ExpectElement(`#setup-progress > [data-progress="openai"][data-state="current"]`).
			ExpectElementCount(`#setup [data-step]`, 1).
			ExpectElement(`#setup > [data-step="openai"][data-current] ` + keyForm).
			ExpectNoElement(appForm).
			ExpectNoElement(`[data-step="openai"] a[href*="/installations/new"]`)
		expectOpenStep(s, "openai")
	})

	f.Run("the wizard on the first start", func(s *extensions.Scenario) {
		s.GivenFirstStart().
			Covers("SETUP-2.2.1", "SETUP-2.2.6").
			When(extensions.Anonymously(spec.Get("/setup"))).
			Then("the login is the current step, and there is no sidebar to wander off to").
			ExpectStatus(http.StatusOK).
			ExpectFacts().
			ExpectNoElement(`aside, nav`).
			ExpectElement(`#setup-progress > [data-progress="login"][data-state="current"]`).
			ExpectElement(`#setup-progress > [data-progress="github"][data-state="todo"]`).
			ExpectElement(`#setup-progress > [data-progress="openai"][data-state="todo"]`)
		expectOpenStep(s, "login")
	})

	f.Run("the key step leads back to the GitHub step", func(s *extensions.Scenario) {
		s.GivenNoOpenAIKey().
			Covers("SETUP-2.2.5").
			When(spec.Get("/setup")).
			Then("there is a way back").
			ExpectStatus(http.StatusOK).
			ExpectFacts().
			ExpectText(`[data-step="openai"] #setup-back[href="/setup?step=github"]`, "Back")
	})

	f.Run("go back to the GitHub step", func(s *extensions.Scenario) {
		s.GivenNoOpenAIKey().
			Covers("SETUP-2.2.5", "SETUP-2.2.6").
			When(spec.Get("/setup?step=github")).
			Then("the saved app is on screen with a way on, and the progress bar has not moved").
			ExpectStatus(http.StatusOK).
			ExpectFacts().
			ExpectElementCount(`#setup [data-step]`, 1).
			ExpectElement(`#setup > [data-step="github"][data-done]:not([data-current])`).
			ExpectText(`[data-step="github"] #app-installed a[href="`+extensions.FakeGitHubSite+`/apps/gc-spec/installations/new"]`, "Repositories").
			ExpectElement(`[data-step="github"] details `+appForm).
			ExpectText(`#setup-next[href="/setup"]`, "Next").
			ExpectNoElement(keyForm).
			ExpectElement(`#setup-progress > [data-progress="openai"][data-state="current"]`)
		expectOpenStep(s, "github")
	})

	for _, tt := range []struct{ name, path string }{
		{"the login", "/setup?step=login"},
		{"a step that is not done", "/setup?step=openai"},
		{"an unknown step", "/setup?step=elsewhere"},
	} {
		f.Run("going back to "+tt.name+" is ignored", func(s *extensions.Scenario) {
			s.GivenNoOpenAIKey().
				Covers("SETUP-2.2.5").
				When(spec.Get(tt.path)).
				Then("the current step stays on screen").
				ExpectStatus(http.StatusOK).
				ExpectFacts().
				ExpectElement(`#setup > [data-step="openai"][data-current] ` + keyForm)
		})
	}

	f.Run("going back once setup is done is ignored", func(s *extensions.Scenario) {
		s.Covers("SETUP-2.2.4", "SETUP-2.2.5").
			When(spec.Get("/setup?step=github")).
			Then("the operator goes to the repositories").
			ExpectStatus(http.StatusSeeOther).
			ExpectHeader("Location", "/repositories").
			ExpectFacts()
	})

	f.Run("a wrong address after going back keeps the GitHub step on screen", func(s *extensions.Scenario) {
		s.GivenNoOpenAIKey().
			Covers("SETUP-2.2.5", "SETUP-3.1.4", "SETUP-3.1.10").
			When(startApp("gc.example.com", "")).
			Then("the operator fixes the address where they typed it").
			ExpectStatus(http.StatusUnprocessableEntity).
			ExpectFacts().
			ExpectElement(`details[open] ` + appForm).
			ExpectElement(appForm + ` input[name="public_url"][value="gc.example.com"]`).
			ExpectNoElement(keyForm)
		expectFieldError(s, "public_url", "public-url-hint")
	})

	// SETUP-3.1. Starting the GitHub App

	f.Run("the GitHub step offers the address the browser used", func(s *extensions.Scenario) {
		s.GivenNoGitHubApp().
			Covers("SETUP-3.1.1", "SETUP-3.1.7").
			When(spec.Get("/setup")).
			Then("the form is filled with an http address").
			ExpectStatus(http.StatusOK).
			ExpectFacts().
			ExpectText(appForm+` label[for="public-url"]`, "Public address").
			ExpectElement(appForm+` input#public-url[name="public_url"][value="http://example.com"][type="url"][required][aria-describedby="public-url-hint"]`).
			ExpectText(`#public-url-hint`, "Use the address where GitHub can reach gc to deliver webhooks.").
			ExpectText(appForm+` label[for="organization"]`, "Organization").
			ExpectElement(appForm+` input#organization[name="organization"][aria-describedby="organization-hint"]`).
			ExpectText(`#organization-hint`, "Leave empty to create the app on your own account.").
			ExpectText(appForm+` ui-button button[type="submit"]`, "Create GitHub App").
			ExpectNoElement(`[data-step="github"] [role="status"]`)
	})

	f.Run("the GitHub step behind a proxy that says https", func(s *extensions.Scenario) {
		s.GivenNoGitHubApp().
			Covers("SETUP-3.1.1").
			When(spec.Get("/setup").WithHeader("X-Forwarded-Proto", "https")).
			Then("the address keeps the scheme the browser used").
			ExpectStatus(http.StatusOK).
			ExpectFacts().
			ExpectElement(appForm + ` input[name="public_url"][value="https://example.com"]`)
	})

	f.Run("the GitHub step ignores a scheme that is not http or https", func(s *extensions.Scenario) {
		s.GivenNoGitHubApp().
			Covers("SETUP-3.1.1").
			When(spec.Get("/setup").WithHeader("X-Forwarded-Proto", "javascript")).
			Then("the address falls back to http").
			ExpectStatus(http.StatusOK).
			ExpectFacts().
			ExpectElement(appForm + ` input[name="public_url"][value="http://example.com"]`)
	})

	f.Run("the GitHub step on a local address warns about webhooks", func(s *extensions.Scenario) {
		s.GivenNoGitHubApp().
			Covers("SETUP-3.1.2").
			When(spec.Get("http://localhost:8080/setup")).
			Then("the operator learns that webhooks will not arrive, and can go on").
			ExpectStatus(http.StatusOK).
			ExpectFacts().
			ExpectElement(appForm+` input[name="public_url"][value="http://localhost:8080"]`).
			ExpectText(`[data-step="github"] [role="status"]`, "GitHub cannot reach a local address, so webhooks will not arrive. Use a tunnel, such as cloudflared or ngrok.").
			ExpectText(appForm+` ui-button button[type="submit"]`, "Create GitHub App")
	})

	f.Run("the GitHub step on a loopback IP address warns too", func(s *extensions.Scenario) {
		s.GivenNoGitHubApp().
			Covers("SETUP-3.1.2").
			When(spec.Get("http://127.0.0.1:8080/setup")).
			Then("the warning is there").
			ExpectStatus(http.StatusOK).
			ExpectFacts().
			ExpectElement(`[data-step="github"] [role="status"]`)
	})

	manifest := `{"default_events":["pull_request","check_run"],` +
		`"default_permissions":{"administration":"read","checks":"read","contents":"write","metadata":"read","pull_requests":"write"},` +
		`"hook_attributes":{"url":"https://gc.example.com/webhooks/github"},"public":false,` +
		`"redirect_url":"https://gc.example.com/setup/github/callback","setup_url":"https://gc.example.com/setup",` +
		`"url":"https://gc.example.com"}`

	f.Run("start the GitHub App on the operator's account", func(s *extensions.Scenario) {
		s.GivenNoGitHubApp().
			Covers("SETUP-3.1.3", "SETUP-3.1.11", "SETUP-2.2.6").
			When(startApp(" HTTPS://GC.Example.com/ ", "")).
			Then("the page sends the manifest to GitHub, and nothing is saved yet").
			ExpectStatus(http.StatusOK).
			ExpectFacts().
			Expect(s.NothingSaved()).
			ExpectElement(`form#github-manifest[method="post"][action="`+extensions.FakeGitHubSite+`/settings/apps/new?state=`+extensions.SetupState()+`"]`).
			ExpectElement(`form#github-manifest input[type="hidden"][name="manifest"][value='`+manifest+`']`).
			ExpectText(`main h2`, "Review GitHub App access").
			ExpectText(`main h2 + p`, "On GitHub, choose a name for the app and confirm these permissions and events.").
			ExpectText(`form#github-manifest ui-button button[type="submit"]`, "Continue to GitHub").
			ExpectElementCount(`#app-permissions > li`, 5).
			ExpectText(`#app-permissions > [data-permission="contents"]`, "contents: write To push the branches the agent makes.").
			ExpectText(`#app-permissions > [data-permission="pull_requests"]`, "pull_requests: write To open pull requests and merge them.").
			ExpectText(`#app-permissions > [data-permission="checks"]`, "checks: read To see whether the checks of a pull request passed.").
			ExpectText(`#app-permissions > [data-permission="administration"]`, "administration: read To read which checks branch protection requires.").
			ExpectText(`#app-permissions > [data-permission="metadata"]`, "metadata: read GitHub gives it to every app.").
			ExpectElementCount(`#app-events > li`, 2).
			ExpectText(`#app-events > [data-event="pull_request"]`, "pull_request events So gc learns when its pull requests change.").
			ExpectText(`#app-events > [data-event="check_run"]`, "check_run events So gc learns when their checks finish.").
			ExpectElement(`#setup-progress > [data-progress="github"][data-state="current"]`).
			ExpectText(`#setup-back[href="/setup?step=github"]`, "Back")
		expectOpenStep(s, "github")
	})

	f.Run("start the GitHub App on an organization", func(s *extensions.Scenario) {
		s.GivenNoGitHubApp().
			Covers("SETUP-3.1.3").
			When(startApp("https://gc.example.com", "acme-corp")).
			Then("the manifest goes to the organization's settings").
			ExpectStatus(http.StatusOK).
			ExpectFacts().
			ExpectElement(`form#github-manifest[action="` + extensions.FakeGitHubSite + `/organizations/acme-corp/settings/apps/new?state=` + extensions.SetupState() + `"]`)
	})

	for _, value := range []string{"", "gc.example.com", "ftp://gc.example.com", "https://user:secret@gc.example.com", "https://gc.example.com/?x"} {
		f.Run("refuse the public address "+quoted(value), func(s *extensions.Scenario) {
			s.GivenNoGitHubApp().
				Covers("SETUP-3.1.4", "SETUP-3.1.8").
				When(startApp(value, "")).
				Then("nothing goes to GitHub, and the form keeps the value").
				ExpectStatus(http.StatusUnprocessableEntity).
				ExpectFacts().
				ExpectText(setupAlert, "Enter the address where GitHub reaches gc, such as https://gc.example.com").
				ExpectElement(appForm + ` input[name="public_url"][value="` + value + `"]`).
				ExpectNoElement(`form#github-manifest`)
			expectFieldError(s, "public_url", "public-url-hint")
		})
	}

	for _, value := range []string{"-acme", "acme-", "acme--corp", "acme corp", strings.Repeat("a", 40)} {
		f.Run("refuse the organization "+quoted(value), func(s *extensions.Scenario) {
			s.GivenNoGitHubApp().
				Covers("SETUP-3.1.5", "SETUP-3.1.9").
				When(startApp("https://gc.example.com", value)).
				Then("nothing goes to GitHub").
				ExpectStatus(http.StatusUnprocessableEntity).
				ExpectFacts().
				ExpectText(setupAlert, "Enter the organization as it appears in its GitHub address").
				ExpectNoElement(`form#github-manifest`)
			expectFieldError(s, "organization", "organization-hint")
		})
	}

	f.Run("an organization of 39 characters is fine", func(s *extensions.Scenario) {
		s.GivenNoGitHubApp().
			Covers("SETUP-3.1.5").
			When(startApp("https://gc.example.com", strings.Repeat("a", 39))).
			Then("the manifest goes to that organization").
			ExpectStatus(http.StatusOK).
			ExpectFacts().
			ExpectElement(`form#github-manifest`)
	})

	f.Run("refuse an app start from another site", func(s *extensions.Scenario) {
		s.GivenNoGitHubApp().
			Covers("SETUP-3.1.6").
			When(startApp("https://evil.example", "").WithHeader("Sec-Fetch-Site", "cross-site")).
			Then("the request is rejected").
			ExpectStatus(http.StatusForbidden).
			ExpectFacts()
	})

	// SETUP-3.2. Coming back from GitHub

	f.Run("come back from GitHub with the app", func(s *extensions.Scenario) {
		s.GivenNoGitHubApp().
			GivenNoOpenAIKey().
			GivenRequest(startApp("https://gc.example.com", "")).
			Covers("SETUP-3.2.1").
			When(comeBack("spec-code", extensions.SetupState())).
			Then("gc saves the app GitHub created and goes back to setup for the key").
			ExpectStatus(http.StatusSeeOther).
			ExpectHeader("Location", "/setup").
			ExpectFacts(contract.GitHubAppCreated{AppID: extensions.CreatedAppID, Slug: extensions.CreatedAppSlug, At: at}).
			Expect(s.GitHubAskedForApps("spec-code")).
			Expect(s.CreatedAppSaved())
	})

	f.Run("a new app replaces the saved one", func(s *extensions.Scenario) {
		s.GivenRequest(startApp("https://gc.example.com", "")).
			Covers("SETUP-3.2.1", "SETUP-5.1.3").
			When(comeBack("spec-code", extensions.SetupState())).
			Then("the created app is the one gc uses, and setup was done before, so it goes back to setup").
			ExpectStatus(http.StatusSeeOther).
			ExpectHeader("Location", "/setup").
			ExpectFacts(contract.GitHubAppCreated{AppID: extensions.CreatedAppID, Slug: extensions.CreatedAppSlug, At: at}).
			Expect(s.CreatedAppSaved())
	})

	f.Run("the state of a start is used up", func(s *extensions.Scenario) {
		s.GivenNoGitHubApp().
			GivenRequest(startApp("https://gc.example.com", "")).
			GivenRequest(comeBack("spec-code", extensions.SetupState())).
			Covers("SETUP-3.2.1", "SETUP-3.2.2").
			When(comeBack("other-code", extensions.SetupState())).
			Then("the second return is refused, and GitHub is asked once").
			ExpectStatus(http.StatusBadRequest).
			ExpectFacts().
			ExpectText(setupAlert, "This link is not from the latest GitHub App setup. Start again.").
			Expect(s.GitHubAskedForApps("spec-code"))
	})

	for _, tt := range []struct {
		name    string
		request spec.Request
	}{
		{"without a start", comeBack("spec-code", extensions.SetupState())},
		{"without a state", spec.Get("/setup/github/callback?code=spec-code")},
	} {
		f.Run("come back from GitHub "+tt.name, func(s *extensions.Scenario) {
			s.GivenNoGitHubApp().
				Covers("SETUP-3.2.2").
				When(tt.request).
				Then("GitHub is not asked and nothing is saved").
				ExpectStatus(http.StatusBadRequest).
				ExpectFacts().
				Expect(s.NothingSaved()).
				Expect(s.GitHubAskedForApps()).
				ExpectText(setupAlert, "This link is not from the latest GitHub App setup. Start again.")
		})
	}

	f.Run("come back from GitHub with another state", func(s *extensions.Scenario) {
		s.GivenNoGitHubApp().
			GivenRequest(startApp("https://gc.example.com", "")).
			Covers("SETUP-3.2.2").
			When(comeBack("spec-code", "attacker-state")).
			Then("a return that gc did not start is refused").
			ExpectStatus(http.StatusBadRequest).
			ExpectFacts().
			Expect(s.NothingSaved()).
			Expect(s.GitHubAskedForApps())
	})

	f.Run("GitHub refuses to create the app", func(s *extensions.Scenario) {
		s.GivenNoGitHubApp().
			GivenGitHubRefusesApp(http.StatusUnprocessableEntity).
			GivenRequest(startApp("https://gc.example.com", "")).
			Covers("SETUP-3.2.3").
			When(comeBack("spec-code", extensions.SetupState())).
			Then("nothing is saved").
			ExpectStatus(http.StatusBadGateway).
			ExpectFacts().
			Expect(s.NothingSaved()).
			ExpectText(setupAlert, "GitHub did not create the app. Start again.")
	})

	f.Run("GitHub leaves out the key", func(s *extensions.Scenario) {
		s.GivenNoGitHubApp().
			GivenGitHubCreatesPartialApp().
			GivenRequest(startApp("https://gc.example.com", "")).
			Covers("SETUP-3.2.3").
			When(comeBack("spec-code", extensions.SetupState())).
			Then("an app gc cannot act as is not saved").
			ExpectStatus(http.StatusBadGateway).
			ExpectFacts().
			Expect(s.NothingSaved())
	})

	f.Run("GitHub drops the connection", func(s *extensions.Scenario) {
		s.GivenNoGitHubApp().
			GivenGitHubDoesNotAnswer().
			GivenRequest(startApp("https://gc.example.com", "")).
			Covers("SETUP-3.2.3").
			When(comeBack("spec-code", extensions.SetupState())).
			Then("nothing is saved").
			ExpectStatus(http.StatusBadGateway).
			ExpectFacts().
			Expect(s.NothingSaved())
	})

	f.Run("a failed return uses up the state", func(s *extensions.Scenario) {
		s.GivenNoGitHubApp().
			GivenGitHubRefusesApp(http.StatusUnprocessableEntity).
			GivenRequest(startApp("https://gc.example.com", "")).
			GivenRequest(comeBack("spec-code", extensions.SetupState())).
			Covers("SETUP-3.2.3").
			When(comeBack("spec-code", extensions.SetupState())).
			Then("the operator has to start again").
			ExpectStatus(http.StatusBadRequest).
			ExpectFacts().
			Expect(s.GitHubAskedForApps("spec-code"))
	})

	f.Run("the GitHub step with an app saved", func(s *extensions.Scenario) {
		s.GivenNoOpenAIKey().
			Covers("SETUP-3.2.4", "SETUP-3.4.1").
			When(spec.Get("/setup?step=github")).
			Then("it shows the app and where to change its repositories, and still lets the operator replace it").
			ExpectStatus(http.StatusOK).
			ExpectFacts().
			ExpectElement(`[data-step="github"][data-done]`).
			ExpectText(`#app-installed .font-mono`, "gc-spec").
			ExpectText(`[data-step="github"] #app-installed a[href="`+extensions.FakeGitHubSite+`/apps/gc-spec/installations/new"]`, "Repositories").
			ExpectText(`[data-step="github"] details summary`, "Replace the app").
			ExpectElement(`[data-step="github"] details ` + appForm).
			ExpectElement(`[data-step="github"] details form#github-existing-app[method="post"][action="/setup/github/existing"]`)
	})

	// SETUP-3.4. Connecting an existing app

	existingAppForm := `form#github-existing-app[method="post"][action="/setup/github/existing"]`
	connectExisting := func(id, key, webhook string) spec.Request {
		return spec.Post("/setup/github/existing").
			WithForm("app_id", id).
			WithForm("private_key", key).
			WithForm("webhook_secret", webhook)
	}

	f.Run("the GitHub step also offers connecting an existing app", func(s *extensions.Scenario) {
		s.GivenNoGitHubApp().
			Covers("SETUP-3.4.1").
			When(spec.Get("/setup")).
			Then("the existing-app form has App ID, private key, webhook secret, and a connect button").
			ExpectStatus(http.StatusOK).
			ExpectFacts().
			ExpectElement(existingAppForm+` input#app-id[name="app_id"]`).
			ExpectElement(existingAppForm+` textarea#private-key[name="private_key"]`).
			ExpectElement(existingAppForm+` input#webhook-secret[name="webhook_secret"][type="password"]:not([value])`).
			ExpectText(existingAppForm+` ui-button button[type="submit"]`, "Connect GitHub App").
			ExpectBodyWithout("BEGIN RSA PRIVATE KEY").
			ExpectBodyWithout("spec-webhook-secret")
	})

	f.Run("connect an existing GitHub App", func(s *extensions.Scenario) {
		s.GivenNoGitHubApp().
			Covers("SETUP-3.4.2").
			When(connectExisting(" "+extensions.ExistingAppID+" ", " "+extensions.ExistingAppKeyPEM()+" ", " my-webhook-secret ")).
			Then("GitHub confirms the app, its credentials are saved without marking installed yet, and setup goes on").
			ExpectStatus(http.StatusSeeOther).
			ExpectHeader("Location", "/setup").
			ExpectFacts(contract.GitHubAppCreated{AppID: extensions.ExistingAppID, Slug: extensions.ExistingAppSlug, At: at}).
			Expect(s.ExistingAppSaved(extensions.ExistingAppID, extensions.ExistingAppSlug, extensions.ExistingAppKeyPEM(), "my-webhook-secret")).
			Expect(s.AppInstalledSaved(false))
	})

	f.Run("replacing an installed app with an existing app clears its installation flag until checked", func(s *extensions.Scenario) {
		s.Covers("SETUP-3.4.2").
			When(connectExisting(extensions.ExistingAppID, extensions.ExistingAppKeyPEM(), "rotated-secret")).
			Then("the replacement saves the new credentials and sends the operator through /setup to verify installation").
			ExpectStatus(http.StatusSeeOther).
			ExpectHeader("Location", "/setup").
			ExpectFacts(contract.GitHubAppCreated{AppID: extensions.ExistingAppID, Slug: extensions.ExistingAppSlug, At: at}).
			Expect(s.ExistingAppSaved(extensions.ExistingAppID, extensions.ExistingAppSlug, extensions.ExistingAppKeyPEM(), "rotated-secret")).
			Expect(s.AppInstalledSaved(false))
	})

	for _, tt := range []struct {
		name, id, key, webhook, field, hint, message string
	}{
		{"a non-numeric App ID", "abc", extensions.ExistingAppKeyPEM(), "whsec-1", "app_id", "app-id-hint", "Enter the numeric App ID from the GitHub App's settings"},
		{"an empty App ID", "  ", extensions.ExistingAppKeyPEM(), "whsec-1", "app_id", "app-id-hint", "Enter the numeric App ID from the GitHub App's settings"},
		{"an invalid private key", extensions.ExistingAppID, "not-a-pem-key", "whsec-1", "private_key", "private-key-hint", "Enter a valid RSA private key in PEM format"},
		{"an empty webhook secret", extensions.ExistingAppID, extensions.ExistingAppKeyPEM(), "  ", "webhook_secret", "webhook-secret-hint", "Enter the webhook secret configured on the GitHub App"},
	} {
		f.Run("reject connecting an existing app with "+tt.name, func(s *extensions.Scenario) {
			s.GivenNoGitHubApp().
				Covers("SETUP-3.4.3").
				When(connectExisting(tt.id, tt.key, tt.webhook)).
				Then("nothing is saved, secrets stay out of the page, and the field error is shown").
				ExpectStatus(http.StatusUnprocessableEntity).
				ExpectFacts().
				Expect(s.NothingSaved()).
				ExpectText(`[role="alert"]`, tt.message).
				ExpectElement(existingAppForm + ` input[name="app_id"][value="` + tt.id + `"]`).
				ExpectBodyWithout("BEGIN RSA PRIVATE KEY").
				ExpectBodyWithout("not-a-pem-key").
				ExpectBodyWithout("whsec-1")
			expectFieldError(s, tt.field, tt.hint)
		})
	}

	f.Run("reject an existing app GitHub does not accept", func(s *extensions.Scenario) {
		s.GivenNoGitHubApp().
			Covers("SETUP-3.4.4").
			When(connectExisting(extensions.ExistingAppID, extensions.OtherAppKeyPEM(), "whsec-bad")).
			Then("nothing is saved, secrets stay out of the page, and the operator sees the rejection").
			ExpectStatus(http.StatusUnprocessableEntity).
			ExpectFacts().
			Expect(s.NothingSaved()).
			ExpectText(`[role="alert"]`, "GitHub did not accept this App ID and private key. Check both and try again.").
			ExpectElement(existingAppForm + ` input[name="app_id"][value="` + extensions.ExistingAppID + `"]`).
			ExpectBodyWithout("BEGIN RSA PRIVATE KEY").
			ExpectBodyWithout("whsec-bad")
	})

	for _, tt := range []struct {
		name  string
		setup func(*extensions.Scenario)
	}{
		{"GitHub is unreachable", func(s *extensions.Scenario) { s.GivenGitHubUnreachable() }},
		{"GitHub answers 500", func(s *extensions.Scenario) { s.GivenGitHubAnswers(http.StatusInternalServerError) }},
		{"GitHub omits the app slug", func(s *extensions.Scenario) { s.GivenGitHubOmitsAppSlug() }},
		{"GitHub hangs", func(s *extensions.Scenario) { s.GivenGitHubHangs() }},
	} {
		f.Run("fail connecting an existing app when "+tt.name, func(s *extensions.Scenario) {
			tt.setup(s.GivenNoGitHubApp().Covers("SETUP-3.4.5"))
			s.When(connectExisting(extensions.ExistingAppID, extensions.ExistingAppKeyPEM(), "whsec-502")).
				Then("nothing is saved and the operator is asked to try again").
				ExpectStatus(http.StatusBadGateway).
				ExpectFacts().
				Expect(s.NothingSaved()).
				ExpectText(`[role="alert"]`, "Cannot reach GitHub to check the app. Try again.").
				ExpectElement(existingAppForm + ` input[name="app_id"][value="` + extensions.ExistingAppID + `"]`).
				ExpectBodyWithout("BEGIN RSA PRIVATE KEY").
				ExpectBodyWithout("whsec-502")
		})
	}

	f.Run("refuse connecting an existing app from another site", func(s *extensions.Scenario) {
		s.GivenNoGitHubApp().
			Covers("SETUP-3.4.6").
			When(connectExisting(extensions.ExistingAppID, extensions.ExistingAppKeyPEM(), "whsec-1").WithHeader("Sec-Fetch-Site", "cross-site")).
			Then("the request is refused and nothing is saved").
			ExpectStatus(http.StatusForbidden).
			ExpectFacts().
			Expect(s.NothingSaved())
	})

	// SETUP-4. The OpenAI key

	f.Run("the OpenAI step never shows the key", func(s *extensions.Scenario) {
		s.GivenAppNotInstalled().
			Covers("SETUP-4.1.1", "SETUP-4.1.4").
			When(spec.Get("/setup?step=openai")).
			Then("the step is done and the field is empty").
			ExpectStatus(http.StatusOK).
			ExpectFacts().
			ExpectElement(`[data-step="openai"][data-done]`).
			ExpectElement(keyForm+` input[name="openai_api_key"][type="password"]:not([value])`).
			ExpectText(keyForm+` ui-button button[type="submit"]`, "Save key").
			ExpectBodyContaining("A key is saved").
			ExpectBodyWithout("spec-openai-key")
	})

	f.Run("the OpenAI step without a key", func(s *extensions.Scenario) {
		s.GivenNoOpenAIKey().
			Covers("SETUP-4.1.1").
			When(spec.Get("/setup")).
			Then("the step waits for a key").
			ExpectStatus(http.StatusOK).
			ExpectFacts().
			ExpectElement(`[data-step="openai"]:not([data-done])`).
			ExpectElement(keyForm + ` input[name="openai_api_key"][type="password"]:not([value])`)
	})

	f.Run("save the OpenAI key", func(s *extensions.Scenario) {
		s.GivenNoOpenAIKey().
			GivenNoGitHubApp().
			Covers("SETUP-4.1.2").
			When(saveKey("  sk-spec-new  ")).
			Then("the trimmed key is saved, only the fact that it was saved is written, and setup goes on").
			ExpectStatus(http.StatusSeeOther).
			ExpectHeader("Location", "/setup").
			ExpectFacts(contract.OpenAIKeySaved{At: at}).
			Expect(s.OpenAIKeySaved("sk-spec-new")).
			ExpectBodyWithout("sk-spec-new")
	})

	f.Run("a new OpenAI key replaces the saved one", func(s *extensions.Scenario) {
		s.Covers("SETUP-4.1.2", "SETUP-5.1.3").
			When(saveKey("sk-spec-rotated")).
			Then("the new key is the one gc uses, and the operator stays in setup").
			ExpectStatus(http.StatusSeeOther).
			ExpectHeader("Location", "/setup").
			ExpectFacts(contract.OpenAIKeySaved{At: at}).
			Expect(s.OpenAIKeySaved("sk-spec-rotated"))
	})

	f.Run("save an empty OpenAI key", func(s *extensions.Scenario) {
		s.GivenNoOpenAIKey().
			Covers("SETUP-4.1.3", "SETUP-4.1.11").
			When(saveKey("   ")).
			Then("nothing is saved").
			ExpectStatus(http.StatusUnprocessableEntity).
			ExpectFacts().
			Expect(s.NothingSaved()).
			ExpectText(setupAlert, "Enter the OpenAI key")
		expectFieldError(s, "openai_api_key", "openai-key-hint")
	})

	f.Run("refuse a key save from another site", func(s *extensions.Scenario) {
		s.Covers("SETUP-4.1.5").
			When(saveKey("sk-attacker").WithHeader("Sec-Fetch-Site", "cross-site")).
			Then("the request is rejected and the key stays").
			ExpectStatus(http.StatusForbidden).
			ExpectFacts().
			Expect(s.NothingSaved())
	})

	f.Run("the key is checked with OpenAI before it is saved", func(s *extensions.Scenario) {
		s.GivenNoOpenAIKey().
			Covers("SETUP-4.1.6").
			When(saveKey("sk-spec-new")).
			Then("OpenAI is asked for its models once").
			ExpectStatus(http.StatusSeeOther).
			ExpectFacts(contract.OpenAIKeySaved{At: at}).
			Expect(s.OpenAIAsked("GET " + extensions.FakeOpenAIURL + "/models"))
	})

	f.Run("the key is checked at the base URL of the instance settings", func(s *extensions.Scenario) {
		s.GivenNoOpenAIKey().
			Given(contract.SettingsChanged{OpenAIBaseURL: "http://127.0.0.1:8317/v1", At: at}).
			Covers("SETUP-4.1.6").
			When(saveKey("sk-spec-new")).
			Then("the proxy is asked, not OpenAI").
			ExpectStatus(http.StatusSeeOther).
			ExpectFacts(contract.OpenAIKeySaved{At: at}).
			Expect(s.OpenAIAsked("GET http://127.0.0.1:8317/v1/models"))
	})

	f.Run("a key OpenAI does not accept", func(s *extensions.Scenario) {
		s.GivenNoOpenAIKey().
			Covers("SETUP-4.1.7", "SETUP-4.1.11").
			When(saveKey(extensions.RevokedOpenAIKey)).
			Then("nothing is saved and the operator stays on the OpenAI step").
			ExpectStatus(http.StatusUnprocessableEntity).
			ExpectFacts().
			Expect(s.NothingSaved()).
			ExpectText(setupAlert, "OpenAI did not accept this key. Check that you copied all of it.").
			ExpectElement(keyForm).
			ExpectBodyWithout(extensions.RevokedOpenAIKey)
		expectFieldError(s, "openai_api_key", "openai-key-hint")
	})

	for _, tt := range []struct {
		name  string
		given func(*extensions.Scenario) *extensions.Scenario
	}{
		{"OpenAI out of reach", (*extensions.Scenario).GivenOpenAIUnreachable},
		{"a protocol switch instead of a model list", func(s *extensions.Scenario) *extensions.Scenario {
			return s.GivenOpenAIAnswers(http.StatusSwitchingProtocols)
		}},
		{"OpenAI failing", func(s *extensions.Scenario) *extensions.Scenario {
			return s.GivenOpenAIAnswers(http.StatusInternalServerError)
		}},
		{"no model list at the address", func(s *extensions.Scenario) *extensions.Scenario { return s.GivenOpenAIAnswers(http.StatusNotFound) }},
	} {
		f.Run("a key that cannot be checked with "+tt.name, func(s *extensions.Scenario) {
			tt.given(s.GivenNoOpenAIKey()).
				Covers("SETUP-4.1.8", "SETUP-4.1.13").
				When(saveKey("sk-spec-new")).
				Then("nothing is saved and the operator can try again").
				ExpectStatus(http.StatusBadGateway).
				ExpectFacts().
				Expect(s.NothingSaved()).
				ExpectText(setupAlert, "Cannot reach OpenAI to check the key. Try again.").
				ExpectNoElement(keyForm + ` input[aria-invalid="true"]`).
				ExpectElement(keyForm)
		})
	}

	f.Run("a key check that redirects to a sign-in page", func(s *extensions.Scenario) {
		s.GivenNoOpenAIKey().
			GivenOpenAIAnswers(http.StatusFound).
			Covers("SETUP-4.1.8").
			When(saveKey("sk-spec-new")).
			Then("the key is not saved and the redirect is not followed").
			ExpectStatus(http.StatusBadGateway).
			ExpectFacts().
			Expect(s.NothingSaved()).
			Expect(s.OpenAIAsked("GET "+extensions.FakeOpenAIURL+"/models")).
			ExpectText(setupAlert, "Cannot reach OpenAI to check the key. Try again.").
			ExpectElement(keyForm)
	})

	// SETUP-5. Until setup is done

	for _, tt := range []struct {
		name    string
		request spec.Request
	}{
		{"the bare address", spec.Get("/")},
		{"the repositories page", spec.Get("/repositories")},
		{"the runs page", spec.Get("/runs")},
		{"the pull requests page", spec.Get("/pulls")},
		{"the instance settings page", spec.Get("/settings")},
		{"a repository's settings", spec.Get("/repositories/acme/api/settings")},
		{"a connect", spec.Post("/repositories").WithForm("repo", "acme/web")},
		{"a run request", spec.Post("/repositories/acme/api/run")},
	} {
		f.Run("until setup is done, send "+tt.name+" to setup", func(s *extensions.Scenario) {
			s.GivenNoOpenAIKey().
				Given(connected).
				GivenGitHubSees("acme/web").
				Covers("SETUP-5.1.1").
				When(tt.request).
				Then("the operator goes back to the wizard and nothing happens").
				ExpectStatus(http.StatusSeeOther).
				ExpectHeader("Location", "/setup").
				ExpectFacts().
				Expect(s.GitHubNotAsked())
		})
	}

	f.Run("until setup is done, a request without the login is refused first", func(s *extensions.Scenario) {
		s.GivenNoGitHubApp().
			Covers("SETUP-5.1.1").
			When(extensions.Anonymously(spec.Get("/repositories"))).
			Then("nobody learns how far setup got").
			ExpectStatus(http.StatusSeeOther).
			ExpectHeader("Location", "/login?next=%2Frepositories").
			ExpectFacts()
	})

	f.Run("until setup is done, static files are served", func(s *extensions.Scenario) {
		s.GivenNoGitHubApp().
			Covers("SETUP-5.1.1").
			When(spec.Get(ui.HTMXPath)).
			Then("the wizard can load its scripts").
			ExpectStatus(http.StatusOK).
			ExpectFacts()
	})

	for _, tt := range []struct {
		path, label string
	}{
		{"/repositories", "Repositories"},
		{"/runs", "Runs"},
		{"/pulls", "Pull requests"},
	} {
		f.Run("the sidebar on "+tt.path, func(s *extensions.Scenario) {
			s.Covers("SETUP-5.1.2", "SETUP-5.1.5").
				When(spec.Get(tt.path)).
				Then("every section is a link, and the current one is marked").
				ExpectStatus(http.StatusOK).
				ExpectFacts().
				ExpectText(`aside nav a[aria-current="page"]`, tt.label).
				ExpectElementCount(`aside nav a`, 3).
				ExpectText(`body > a[href="#content"]:first-child`, "Skip to content").
				ExpectElement(`main#content[tabindex="-1"]`).
				ExpectElement(`aside #account`).
				ExpectElementCount(`aside nav a[aria-current]`, 1)
		})
	}

	f.Run("the key that finishes setup", func(s *extensions.Scenario) {
		s.GivenNoOpenAIKey().
			Covers("SETUP-4.1.2", "SETUP-5.1.3").
			When(saveKey("sk-spec-last")).
			Then("the operator lands on the repositories").
			ExpectStatus(http.StatusSeeOther).
			ExpectHeader("Location", "/repositories?setup=done").
			ExpectFacts(contract.OpenAIKeySaved{At: at}).
			Expect(s.OpenAIKeySaved("sk-spec-last"))
	})

	f.Run("the installation that finishes setup", func(s *extensions.Scenario) {
		s.GivenAppNotInstalled().
			GivenGitHubListsInstallation().
			Covers("SETUP-3.3.2", "SETUP-5.1.3").
			When(spec.Get("/setup")).
			Then("with the key saved before, the operator lands on the repositories").
			ExpectStatus(http.StatusSeeOther).
			ExpectHeader("Location", "/repositories?setup=done").
			ExpectFacts(contract.GitHubAppInstalled{At: at}).
			Expect(s.AppInstalledSaved(true))
	})

	f.Run("a new app with the key saved before", func(s *extensions.Scenario) {
		s.GivenNoGitHubApp().
			GivenGitHubListsInstallation().
			GivenRequest(startApp("https://gc.example.com", "")).
			Covers("SETUP-3.2.1", "SETUP-3.3.3").
			When(comeBack("spec-code", extensions.SetupState())).
			Then("the app still has to be installed, so setup goes on").
			ExpectStatus(http.StatusSeeOther).
			ExpectHeader("Location", "/setup").
			ExpectFacts(contract.GitHubAppCreated{AppID: extensions.CreatedAppID, Slug: extensions.CreatedAppSlug, At: at}).
			Expect(s.CreatedAppSaved())
	})

	f.Run("a new app replaces one that was installed", func(s *extensions.Scenario) {
		s.GivenRequest(startApp("https://gc.example.com", "")).
			Covers("SETUP-3.3.3").
			When(comeBack("spec-code", extensions.SetupState())).
			Then("gc no longer takes the app as installed").
			ExpectStatus(http.StatusSeeOther).
			ExpectHeader("Location", "/setup").
			ExpectFacts(contract.GitHubAppCreated{AppID: extensions.CreatedAppID, Slug: extensions.CreatedAppSlug, At: at}).
			Expect(s.AppInstalledSaved(false))
	})

	f.Run("the GitHub step with the app to install", func(s *extensions.Scenario) {
		s.GivenAppNotInstalled().
			GivenNoOpenAIKey().
			Covers("SETUP-3.3.1", "SETUP-3.3.2").
			When(spec.Get("/setup")).
			Then("the step waits for the installation, asked GitHub, and wrote nothing").
			ExpectStatus(http.StatusOK).
			ExpectFacts().
			Expect(s.AppInstalledSaved(false)).
			ExpectElement(`#setup > [data-step="github"][data-current]:not([data-done]) #app-to-install`).
			ExpectElement(`#setup-progress > [data-progress="github"][data-state="current"]`).
			ExpectText(`#app-to-install .font-mono`, "gc-spec").
			ExpectText(`#app-to-install p`, "Install the app on the repositories gc should work on. GitHub brings you back here.").
			ExpectText(`#setup-install[href="`+extensions.FakeGitHubSite+`/apps/gc-spec/installations/new"]`, "Install on GitHub").
			ExpectText(`#setup-check-install[href="/setup"]`, "Check again").
			ExpectNoElement(appForm).
			ExpectNoElement(keyForm)
	})

	f.Run("the installation GitHub lists", func(s *extensions.Scenario) {
		s.GivenAppNotInstalled().
			GivenNoOpenAIKey().
			GivenGitHubListsInstallation().
			Covers("SETUP-3.3.2").
			When(spec.Get("/setup")).
			Then("the GitHub step is done and the key is next").
			ExpectStatus(http.StatusOK).
			ExpectFacts(contract.GitHubAppInstalled{At: at}).
			Expect(s.AppInstalledSaved(true)).
			ExpectElement(`#setup-progress > [data-progress="github"][data-state="done"]`).
			ExpectElement(`#setup > [data-step="openai"][data-current]`)
	})

	f.Run("the installation GitHub cannot tell about", func(s *extensions.Scenario) {
		s.GivenAppNotInstalled().
			GivenNoOpenAIKey().
			GivenGitHubAnswers(http.StatusInternalServerError).
			Covers("SETUP-3.3.2").
			When(spec.Get("/setup")).
			Then("the step keeps waiting and nothing is written").
			ExpectStatus(http.StatusOK).
			ExpectFacts().
			Expect(s.AppInstalledSaved(false)).
			ExpectElement(`#app-to-install`)
	})

	f.Run("the GitHub step hints at the organization", func(s *extensions.Scenario) {
		s.GivenNoGitHubApp().
			Covers("SETUP-3.1.1").
			When(spec.Get("/setup")).
			Then("the operator knows an empty organization is their own account").
			ExpectStatus(http.StatusOK).
			ExpectFacts().
			ExpectText(appForm+` #organization-hint`, "Leave empty to create the app on your own account.")
	})

	f.Run("the OpenAI step says where keys are made", func(s *extensions.Scenario) {
		s.GivenNoOpenAIKey().
			Covers("SETUP-4.1.1", "SETUP-4.1.10").
			When(spec.Get("/setup")).
			Then("the hint links to OpenAI's key page").
			ExpectStatus(http.StatusOK).
			ExpectFacts().
			ExpectText(keyForm+` label[for="openai-api-key"]`, "OpenAI key").
			ExpectElement(keyForm+` input#openai-api-key[name="openai_api_key"][required][autocomplete="off"][aria-describedby="openai-key-hint"]`).
			ExpectElement(keyForm+` #openai-key-hint a[href="https://platform.openai.com/api-keys"]`).
			ExpectText(`#openai-key-hint`, "Create an API key. gc checks the key at the Base URL below, or with OpenAI if you leave it blank.").
			ExpectText(keyForm+` label[for="openai-base-url"]`, "Base URL").
			ExpectElement(keyForm + ` input#openai-base-url[name="openai_base_url"][type="url"]:not([required])[aria-describedby="openai-base-url-hint"]`)
	})

	f.Run("the OpenAI step offers a base URL", func(s *extensions.Scenario) {
		s.GivenNoOpenAIKey().
			Covers("SETUP-4.1.1").
			When(spec.Get("/setup")).
			Then("the field is empty and says what it is for").
			ExpectStatus(http.StatusOK).
			ExpectFacts().
			ExpectElement(keyForm+` input[name="openai_base_url"][value=""][placeholder="https://api.openai.com/v1"]`).
			ExpectText(keyForm+` #openai-base-url-hint`, "Optional. Set it to use an OpenAI-compatible proxy, such as CLIProxyAPI.")
	})

	f.Run("the base URL field holds the value in effect", func(s *extensions.Scenario) {
		s.GivenNoOpenAIKey().
			Given(contract.SettingsChanged{OpenAIBaseURL: "http://127.0.0.1:8317/v1", At: at}).
			Covers("SETUP-4.1.1").
			When(spec.Get("/setup")).
			Then("the operator sees the proxy gc talks to").
			ExpectStatus(http.StatusOK).
			ExpectFacts().
			ExpectElement(keyForm + ` input[name="openai_base_url"][value="http://127.0.0.1:8317/v1"]`)
	})

	f.Run("save the key with a base URL", func(s *extensions.Scenario) {
		s.GivenNoOpenAIKey().
			Covers("SETUP-4.1.6", "SETUP-4.1.9").
			When(saveKey("sk-spec-new").WithForm("openai_base_url", " http://127.0.0.1:8317/v1/ ")).
			Then("the proxy checks the key, and the base URL is saved before the key").
			ExpectStatus(http.StatusSeeOther).
			ExpectFacts(contract.SettingsChanged{OpenAIBaseURL: "http://127.0.0.1:8317/v1", At: at}, contract.OpenAIKeySaved{At: at}).
			Expect(s.OpenAIAsked("GET http://127.0.0.1:8317/v1/models"))
	})

	f.Run("save the key with the base URL in effect", func(s *extensions.Scenario) {
		s.GivenNoOpenAIKey().
			Given(contract.SettingsChanged{OpenAIBaseURL: "http://127.0.0.1:8317/v1", At: at}).
			Covers("SETUP-4.1.9").
			When(saveKey("sk-spec-new").WithForm("openai_base_url", "http://127.0.0.1:8317/v1")).
			Then("only the key is saved").
			ExpectStatus(http.StatusSeeOther).
			ExpectFacts(contract.OpenAIKeySaved{At: at}).
			Expect(s.OpenAIAsked("GET http://127.0.0.1:8317/v1/models"))
	})

	f.Run("clear the base URL with the key", func(s *extensions.Scenario) {
		s.GivenNoOpenAIKey().
			Given(contract.SettingsChanged{OpenAIBaseURL: "http://127.0.0.1:8317/v1", At: at}).
			Covers("SETUP-4.1.6", "SETUP-4.1.9").
			When(saveKey("sk-spec-new").WithForm("openai_base_url", "")).
			Then("OpenAI checks the key and gc goes back to it").
			ExpectStatus(http.StatusSeeOther).
			ExpectFacts(contract.SettingsChanged{OpenAIBaseURL: "", At: at}, contract.OpenAIKeySaved{At: at}).
			Expect(s.OpenAIAsked("GET " + extensions.FakeOpenAIURL + "/models"))
	})

	f.Run("a base URL that is not a URL", func(s *extensions.Scenario) {
		s.GivenNoOpenAIKey().
			Covers("SETUP-4.1.9", "SETUP-4.1.12").
			When(saveKey("sk-spec-new").WithForm("openai_base_url", "localhost:8317")).
			Then("nothing is saved or asked, and the field keeps the entry").
			ExpectStatus(http.StatusUnprocessableEntity).
			ExpectFacts().
			Expect(s.NothingSaved()).
			Expect(s.OpenAIAsked()).
			ExpectText(setupAlert, "Enter an absolute http or https URL without credentials, query, or fragment").
			ExpectElement(keyForm + ` input[name="openai_base_url"][value="localhost:8317"]`)
		expectFieldError(s, "openai_base_url", "openai-base-url-hint")
	})

	f.Run("a proxy that does not accept the key", func(s *extensions.Scenario) {
		s.GivenNoOpenAIKey().
			Covers("SETUP-4.1.7").
			When(saveKey(extensions.RevokedOpenAIKey).WithForm("openai_base_url", "http://127.0.0.1:8317/v1")).
			Then("the error names the proxy").
			ExpectStatus(http.StatusUnprocessableEntity).
			ExpectFacts().
			Expect(s.NothingSaved()).
			ExpectText(setupAlert, "http://127.0.0.1:8317/v1 did not accept this key. Check that you copied all of it.")
	})

	f.Run("a proxy out of reach", func(s *extensions.Scenario) {
		s.GivenNoOpenAIKey().
			GivenOpenAIUnreachable().
			Covers("SETUP-4.1.8").
			When(saveKey("sk-spec-new").WithForm("openai_base_url", "http://127.0.0.1:8317/v1")).
			Then("the error names the proxy and the field keeps it").
			ExpectStatus(http.StatusBadGateway).
			ExpectFacts().
			Expect(s.NothingSaved()).
			ExpectText(setupAlert, "Cannot reach http://127.0.0.1:8317/v1 to check the key. Try again.").
			ExpectElement(keyForm + ` input[name="openai_base_url"][value="http://127.0.0.1:8317/v1"]`)
	})

	f.Run("the repositories page right after setup", func(s *extensions.Scenario) {
		s.Covers("SETUP-5.1.4").
			When(spec.Get("/repositories?setup=done")).
			Then("it says setup is done and what to do next").
			ExpectStatus(http.StatusOK).
			ExpectFacts().
			ExpectText(`[role="status"]`, "Setup is done. Connect a repository to start.")
	})

	f.Run("the repositories page any other time", func(s *extensions.Scenario) {
		s.Covers("SETUP-5.1.4").
			When(spec.Get("/repositories")).
			Then("there is no such status").
			ExpectStatus(http.StatusOK).
			ExpectFacts().
			ExpectNoElement(`[role="status"]`)
	})
}
