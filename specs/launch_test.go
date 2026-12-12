package specs

import (
	"net/http"
	"testing"

	"github.com/Andrew-Sem/gc/framework/spec"
	"github.com/Andrew-Sem/gc/specs/extensions"
)

func TestLaunch(t *testing.T) {
	t.Parallel()
	f := extensions.NewFeature(t, "launch.md")
	f.RunLaunch("start on the address in GC_ADDR", func(s *extensions.Launch) {
		s.Covers("RUN-1.2.1").
			WhenStarted().
			Then("the repositories page is served at GC_ADDR").
			ExpectServing()
	})

	f.RunLaunch("start without an address", func(s *extensions.Launch) {
		s.GivenUnset("GC_ADDR").
			Covers("RUN-1.2.4").
			WhenStarted().
			Then("gc refuses to start").
			ExpectExit().
			ExpectOutput("GC_ADDR is not set")
	})

	f.RunLaunch("start on a malformed address", func(s *extensions.Launch) {
		s.GivenEnv("GC_ADDR", "no-port").
			Covers("RUN-1.2.3").
			WhenStarted().
			Then("gc refuses to start").
			ExpectExit().
			ExpectOutput("cannot listen on no-port")
	})

	f.RunLaunch("start on a taken port", func(s *extensions.Launch) {
		s.GivenAddressTaken().
			Covers("RUN-1.2.3").
			WhenStarted().
			Then("gc refuses to start").
			ExpectExit().
			ExpectOutput("cannot listen on " + s.Address())
	})

	f.RunLaunch("connect through api.github.com without GITHUB_API_URL", func(s *extensions.Launch) {
		s.GivenUnset("GITHUB_API_URL").
			Covers("RUN-1.3.2", "RUN-1.3.3").
			When(spec.Post("/repositories").WithForm("repo", "acme/api")).
			Then("gc asks api.github.com through the proxy, which refuses").
			ExpectStatus(http.StatusBadGateway).
			ExpectProxyAsked("api.github.com:443")
	})

	f.RunLaunch("connect through the proxy in HTTPS_PROXY", func(s *extensions.Launch) {
		s.GivenEnv("GITHUB_API_URL", "https://github.example.test").
			Covers("RUN-1.3.3").
			When(spec.Post("/repositories").WithForm("repo", "acme/api")).
			Then("gc asks the configured API through the proxy, which refuses").
			ExpectStatus(http.StatusBadGateway).
			ExpectProxyAsked("github.example.test:443")
	})

	f.RunLaunch("connect through the GitHub API in GITHUB_API_URL", func(s *extensions.Launch) {
		s.GivenGitHubSees("acme/api").
			Covers("RUN-1.3.1").
			When(spec.Post("/repositories").WithForm("repo", "acme/api")).
			Then("the repository is connected after asking the configured API").
			ExpectStatus(http.StatusOK)
	})

	f.RunLaunch("save a key accepted by the API in OPENAI_API_URL", func(s *extensions.Launch) {
		s.GivenNoOpenAIKey().
			Covers("RUN-1.10.1", "RUN-1.10.3").
			When(spec.Post("/setup/openai").WithForm("openai_api_key", "sk-spec-new")).
			Then("the configured API accepts the key and only the key save is recorded").
			ExpectStatus(http.StatusOK).
			ExpectJournalKinds("OpenAIKeySaved")
	})

	f.RunLaunch("check a key with OPENAI_API_URL", func(s *extensions.Launch) {
		s.GivenNoOpenAIKey().
			GivenEnv("OPENAI_API_URL", extensions.FakeOpenAIURL).
			Covers("RUN-1.10.1").
			When(spec.Post("/setup/openai").WithForm("openai_api_key", "sk-spec-new")).
			Then("gc asks the configured API through the proxy, which refuses, and no key save is recorded").
			ExpectStatus(http.StatusBadGateway).
			ExpectProxyAsked("openai.spec.test:443").
			ExpectJournalRows(0)
	})

	f.RunLaunch("check a key without OPENAI_API_URL", func(s *extensions.Launch) {
		s.GivenNoOpenAIKey().
			GivenUnset("OPENAI_API_URL").
			Covers("RUN-1.10.2").
			When(spec.Post("/setup/openai").WithForm("openai_api_key", "sk-spec-new")).
			Then("gc asks api.openai.com through the proxy, which refuses, and no key save is recorded").
			ExpectStatus(http.StatusBadGateway).
			ExpectProxyAsked("api.openai.com:443").
			ExpectJournalRows(0)
	})

	f.RunLaunch("a running gc refuses the admin without a login", func(s *extensions.Launch) {
		s.Covers("RUN-1.7.3").
			When(extensions.Anonymously(spec.Post("/repositories/acme/api/run"))).
			Then("the request is refused").
			ExpectStatus(http.StatusUnauthorized)
	})

	f.RunLaunch("a running gc opens the admin with the login", func(s *extensions.Launch) {
		s.Covers("RUN-1.7.3").
			When(extensions.WithLogin(spec.Get("/repositories"), "spec-operator", extensions.AdminPassword())).
			Then("the page is shown").
			ExpectStatus(http.StatusOK)
	})

	f.RunLaunch("start without a journal path", func(s *extensions.Launch) {
		s.GivenUnset("GC_DB").
			Covers("RUN-1.6.1").
			WhenStarted().
			Then("gc refuses to start").
			ExpectExit().
			ExpectOutput("GC_DB is not set")
	})

	f.RunLaunch("start with an empty journal path", func(s *extensions.Launch) {
		s.GivenEnv("GC_DB", "").
			Covers("RUN-1.6.1").
			WhenStarted().
			Then("gc refuses to start").
			ExpectExit().
			ExpectOutput("GC_DB is not set")
	})

	f.RunLaunch("send the operator to the GitHub in GITHUB_URL", func(s *extensions.Launch) {
		s.Covers("RUN-1.3.4").
			When(spec.Post("/setup/github").WithForm("public_url", "https://gc.example.com").WithForm("organization", "")).
			Then("the app is created on that GitHub").
			ExpectStatus(http.StatusOK).
			ExpectElement(`form#github-manifest[action^="` + extensions.FakeGitHubSite + `/settings/apps/new?state="]`)
	})

	f.RunLaunch("send the operator to github.com without GITHUB_URL", func(s *extensions.Launch) {
		s.GivenUnset("GITHUB_URL").
			Covers("RUN-1.3.4").
			When(spec.Post("/setup/github").WithForm("public_url", "https://gc.example.com").WithForm("organization", "")).
			Then("the app is created on github.com").
			ExpectStatus(http.StatusOK).
			ExpectElement(`form#github-manifest[action^="https://github.com/settings/apps/new?state="]`)
	})

	for _, name := range []string{"GITHUB_APP_ID", "GITHUB_APP_PRIVATE_KEY_FILE", "GC_WEBHOOK_SECRET", "OPENAI_API_KEY", "OPENAI_BASE_URL", "GC_ADMIN_USER", "GC_ADMIN_PASSWORD"} {
		f.RunLaunch("start with the former variable "+name, func(s *extensions.Launch) {
			s.GivenEnv(name, "spec-former-value").
				Covers("RUN-1.9.1").
				WhenStarted().
				Then("gc starts, ignores it, and points to setup").
				ExpectServing().
				ExpectOutput(name + " is no longer read: set it up at /setup").
				ExpectOutputWithout("spec-former-value")
		})
	}
}
