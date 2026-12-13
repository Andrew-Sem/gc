package specs

import (
	"net/http"
	"testing"
	"time"

	"github.com/Andrew-Sem/gc/framework/spec"
	"github.com/Andrew-Sem/gc/specs/contract"
	"github.com/Andrew-Sem/gc/specs/extensions"
)

const (
	instancePanel = `#settings-panel[hx-target="#settings-panel"][hx-swap="outerHTML"]:has(form#openai-settings[hx-post="/settings"])`
	savedStatus   = `#openai-settings [role="status"]`
	settingsAlert = `#openai-settings [role="alert"]`
)

func baseURLField(value string) string {
	return `#openai-settings input[name="openai_base_url"][value="` + value + `"]`
}

func TestInstanceSettings(t *testing.T) {
	t.Parallel()
	at := func(clock string) time.Time { return extensions.At("2000-01-01 " + clock) }
	f := extensions.NewFeature(t, "instance-settings.md")
	proxy := "http://127.0.0.1:8317/v1"
	saved := func(url string) contract.SettingsChanged {
		return contract.SettingsChanged{OpenAIBaseURL: url, At: at("00:00")}
	}
	save := func(value string) spec.Request {
		return spec.Post("/settings").WithForm("openai_base_url", value)
	}
	saveWithKey := func(value, key string) spec.Request {
		return save(value).WithForm("openai_api_key", key)
	}
	open := spec.Get("/settings").WithHeader("HX-Request", "true")

	f.Run("the account button opens the settings", func(s *extensions.Scenario) {
		s.Covers("INSTANCE-1.1.1", "INSTANCE-1.1.9", "INSTANCE-1.1.10").
			When(spec.Get("/repositories")).
			Then("the sidebar ends with the operator's login, which loads the settings into a dialog").
			ExpectStatus(http.StatusOK).
			ExpectFacts().
			ExpectElement(`aside ui-dialog#settings ui-dialog-trigger button#account[hx-get="/settings"][hx-target="#settings-body"]`).
			ExpectElement(`#account[aria-label="Settings for spec-operator"]`).
			ExpectText(`#settings-body [aria-live="polite"]`, "Loading settings…").
			ExpectText(`#account [data-avatar]`, "S").
			ExpectText(`#account > span:not([data-avatar])`, "spec-operator").
			ExpectText(`ui-dialog#settings ui-dialog-content ui-dialog-title`, "Settings").
			ExpectElement(`ui-dialog#settings ui-dialog-content #settings-body`).
			ExpectElement(`ui-dialog#settings ui-dialog-content ui-dialog-close button[aria-label="Close"]`)
	})

	f.Run("the settings in the dialog", func(s *extensions.Scenario) {
		s.Covers("INSTANCE-1.1.2", "INSTANCE-1.1.3", "INSTANCE-1.1.5").
			When(open).
			Then("the panel alone comes back: the login, the app, OpenAI, and the sign-out, in that order").
			ExpectStatus(http.StatusOK).
			ExpectFacts().
			Expect(s.OpenAIAsked()).
			ExpectNoElement(extensions.WholePage).
			ExpectElement(instancePanel).
			ExpectText(`#settings-panel > #settings-login:nth-child(1) [data-avatar]`, "S").
			ExpectText(`#settings-login > div`, "Login spec-operator").
			ExpectText(`#settings-panel > section:nth-child(2) > h3`, "GitHub App").
			ExpectText(`#settings-panel > section:nth-child(2) #app-installed .font-mono`, "gc-spec").
			ExpectText(`#settings-panel > section:nth-child(2) details summary`, "Replace the app").
			ExpectElement(`#settings-panel > section:nth-child(2) details `+appForm).
			ExpectText(`#settings-panel > section:nth-child(3) > h3`, "OpenAI").
			ExpectElement(`#settings-panel > section:nth-child(3) #openai-settings`).
			ExpectElement(`#settings-panel > form:nth-child(4) button#sign-out`)
	})

	f.Run("the settings have no page of their own", func(s *extensions.Scenario) {
		s.Covers("INSTANCE-1.1.2", "INSTANCE-1.1.5").
			When(spec.Get("/settings")).
			Then("the address bar leads to the repositories").
			ExpectStatus(http.StatusSeeOther).
			ExpectHeader("Location", "/repositories").
			ExpectFacts().
			Expect(s.OpenAIAsked())
	})

	f.Run("the OpenAI form with nothing set", func(s *extensions.Scenario) {
		s.Covers("INSTANCE-1.1.4", "INSTANCE-1.1.5").
			When(open).
			Then("the key field is empty and the base URL is for OpenAI's own endpoint").
			ExpectStatus(http.StatusOK).
			ExpectFacts().
			Expect(s.OpenAIAsked()).
			ExpectElement(`#openai-settings input[name="openai_api_key"][type="password"][placeholder="Saved. Enter a new key to replace it."]:not([value])`).
			ExpectElement(`#openai-settings input[name="openai_base_url"][value=""][placeholder="https://api.openai.com/v1"]`).
			ExpectText(`#openai-settings button`, "Save").
			ExpectBodyWithout("spec-openai-key")
	})

	f.Run("edit OpenAI settings in the dialog", func(s *extensions.Scenario) {
		s.Covers("INSTANCE-1.1.6", "INSTANCE-1.1.7", "INSTANCE-1.1.8").
			Given(saved(proxy)).
			When(open).
			Then("each field explains what clearing it does and the form targets its own panel").
			ExpectStatus(http.StatusOK).
			ExpectFacts().
			ExpectElement(`form#openai-settings[method="post"][action="/settings"][hx-target="closest #settings-panel"]`).
			ExpectText(`#openai-settings ui-button button#save-openai-settings[type="submit"]`, "Save").
			ExpectText(`label[for="settings-openai-key"]`, "API key").
			ExpectElement(`#settings-openai-key[name="openai_api_key"][aria-describedby="settings-openai-key-hint"]`).
			ExpectText(`#settings-openai-key-hint`, "Leave blank to keep the saved key.").
			ExpectText(`label[for="settings-openai-base-url"]`, "Base URL").
			ExpectElement(`#settings-openai-base-url[name="openai_base_url"][aria-describedby="settings-openai-base-url-hint"]`).
			ExpectText(`#settings-openai-base-url-hint`, "Use a trusted OpenAI-compatible proxy, or leave blank to use OpenAI.")
	})

	f.Run("the settings page shows the latest saved value", func(s *extensions.Scenario) {
		s.Covers("INSTANCE-1.1.4").
			Given(saved("https://proxy.example/v1"), saved("https://other.example")).
			When(open).
			Then("the field holds the latest saved value").
			ExpectStatus(http.StatusOK).
			ExpectFacts().
			ExpectElement(baseURLField("https://other.example"))
	})

	f.Run("save a base URL", func(s *extensions.Scenario) {
		s.Covers("INSTANCE-1.2.1").
			When(save(proxy)).
			Then("it is saved without a check, and the panel says so").
			ExpectStatus(http.StatusOK).
			ExpectFacts(saved(proxy)).
			Expect(s.OpenAIAsked()).
			ExpectElement(instancePanel).
			ExpectNoElement(extensions.WholePage).
			ExpectElement(baseURLField(proxy)).
			ExpectText(savedStatus, "Saved").
			ExpectNoElement(settingsAlert)
	})

	for _, tt := range []struct{ submitted, normalized string }{
		{" HTTPS://Proxy.Example:8317/v1/ ", "https://proxy.example:8317/v1"},
		{"http://proxy.example/", "http://proxy.example"},
		{"http://proxy.example/a//", "http://proxy.example/a"},
		{"\thttp://Proxy.Example/V1\n", "http://proxy.example/V1"},
	} {
		f.Run("save "+quoted(tt.submitted)+" normalized", func(s *extensions.Scenario) {
			s.Covers("INSTANCE-1.2.1").
				When(save(tt.submitted)).
				Then("the normalized value is saved and shown").
				ExpectStatus(http.StatusOK).
				ExpectFacts(saved(tt.normalized)).
				ExpectElement(baseURLField(tt.normalized))
		})
	}

	f.Run("save the value already saved", func(s *extensions.Scenario) {
		s.Covers("INSTANCE-1.2.2").
			Given(saved(proxy)).
			When(save(" "+proxy+"/")).
			Then("nothing is written, and the panel says saved").
			ExpectStatus(http.StatusOK).
			ExpectFacts().
			ExpectText(savedStatus, "Saved")
	})

	f.Run("save the value in effect again", func(s *extensions.Scenario) {
		s.Covers("INSTANCE-1.2.2").
			Given(saved(proxy)).
			When(save(proxy)).
			Then("nothing is written, and the panel says saved").
			ExpectStatus(http.StatusOK).
			ExpectFacts().
			ExpectText(savedStatus, "Saved")
	})

	f.Run("save empty over a saved value", func(s *extensions.Scenario) {
		s.Covers("INSTANCE-1.2.3").
			Given(saved(proxy)).
			When(save("  ")).
			Then("the official endpoint is saved").
			ExpectStatus(http.StatusOK).
			ExpectFacts(saved("")).
			ExpectElement(baseURLField(""))
	})

	f.Run("save empty when nothing is set", func(s *extensions.Scenario) {
		s.Covers("INSTANCE-1.2.2").
			When(save("")).
			Then("nothing is written").
			ExpectStatus(http.StatusOK).
			ExpectFacts()
	})

	for _, value := range []string{
		"proxy.example/v1", "ftp://proxy.example", "http://", "http:///v1", "http://user:secret@proxy.example",
		"http://proxy.example/v1?a=1", "http://proxy.example/v1?", "http://proxy.example/v1#top", "http://proxy.example#",
	} {
		f.Run("reject the base URL "+quoted(value), func(s *extensions.Scenario) {
			s.Covers("INSTANCE-1.2.4", "INSTANCE-1.2.7", "INSTANCE-1.2.8").
				Given(saved(proxy)).
				When(saveWithKey(value, "sk-spec-new")).
				Then("the request is rejected, nothing is saved, and the key is not checked").
				ExpectStatus(http.StatusUnprocessableEntity).
				ExpectFacts().
				Expect(s.NothingSaved()).
				Expect(s.OpenAIAsked()).
				ExpectElement(instancePanel).
				ExpectText(settingsAlert, "Enter an absolute http or https URL without credentials, query, or fragment").
				ExpectElement(baseURLField(value)+`[aria-invalid="true"][aria-describedby="settings-openai-base-url-hint settings-openai-base-url-error"]`).
				ExpectText(`#settings-openai-base-url-error`, "Enter an absolute http or https URL without credentials, query, or fragment").
				ExpectElement(`#settings-openai-key:not([aria-invalid]):not([value])[aria-describedby="settings-openai-key-hint"]`).
				ExpectText(`#settings-openai-key-hint`, "Re-enter the new key to replace the saved key.").
				ExpectBodyWithout("sk-spec-new").
				ExpectNoElement(savedStatus)
		})
	}

	f.Run("refuse a save from another site", func(s *extensions.Scenario) {
		s.Covers("INSTANCE-1.2.5").
			When(save(proxy).WithHeader("Sec-Fetch-Site", "cross-site")).
			Then("the request is rejected and nothing is saved").
			ExpectStatus(http.StatusForbidden).
			ExpectFacts()
	})

	f.Run("save a new key with a proxy", func(s *extensions.Scenario) {
		s.Covers("INSTANCE-1.2.6").
			When(saveWithKey(proxy, "  sk-spec-rotated  ")).
			Then("the proxy checks the key, and both are saved, the address first").
			ExpectStatus(http.StatusOK).
			ExpectFacts(saved(proxy), contract.OpenAIKeySaved{At: at("00:00")}).
			Expect(s.OpenAIAsked("GET "+proxy+"/models")).
			Expect(s.OpenAIKeySaved("sk-spec-rotated")).
			ExpectText(savedStatus, "Saved").
			ExpectBodyWithout("sk-spec-rotated")
	})

	f.Run("save a new key for OpenAI itself", func(s *extensions.Scenario) {
		s.Covers("INSTANCE-1.2.6").
			When(saveWithKey("", "sk-spec-rotated")).
			Then("OpenAI checks the key, and only the key is saved").
			ExpectStatus(http.StatusOK).
			ExpectFacts(contract.OpenAIKeySaved{At: at("00:00")}).
			Expect(s.OpenAIAsked("GET " + extensions.FakeOpenAIURL + "/models")).
			Expect(s.OpenAIKeySaved("sk-spec-rotated"))
	})

	f.Run("a new key the proxy does not accept", func(s *extensions.Scenario) {
		s.Covers("INSTANCE-1.2.6", "INSTANCE-1.2.7", "INSTANCE-1.2.8").
			When(saveWithKey(proxy, extensions.RevokedOpenAIKey)).
			Then("neither the key nor the address is saved, and the error names the proxy").
			ExpectStatus(http.StatusUnprocessableEntity).
			ExpectFacts().
			Expect(s.NothingSaved()).
			ExpectText(settingsAlert, proxy+" did not accept this key. Check that you copied all of it.").
			ExpectElement(baseURLField(proxy)).
			ExpectElement(`#settings-openai-key:not([value])[aria-invalid="true"][aria-describedby="settings-openai-key-hint settings-openai-key-error"]`).
			ExpectText(`#settings-openai-key-error`, proxy+" did not accept this key. Check that you copied all of it.").
			ExpectText(`#settings-openai-key-hint`, "Re-enter the new key to replace the saved key.").
			ExpectNoElement(`#settings-openai-base-url[aria-invalid]`).
			ExpectBodyWithout(extensions.RevokedOpenAIKey)
	})

	f.Run("a new key with the proxy out of reach", func(s *extensions.Scenario) {
		s.GivenOpenAIUnreachable().
			Covers("INSTANCE-1.2.6", "INSTANCE-1.2.8", "INSTANCE-1.2.9").
			When(saveWithKey(proxy, "sk-spec-rotated")).
			Then("nothing is saved, and the operator can try again").
			ExpectStatus(http.StatusBadGateway).
			ExpectFacts().
			Expect(s.NothingSaved()).
			ExpectText(settingsAlert, "Cannot reach "+proxy+" to check the key. Try again.").
			ExpectNoElement(`#openai-settings [aria-invalid]`).
			ExpectElement(`#settings-openai-key:not([value])[aria-describedby="settings-openai-key-hint"]`).
			ExpectText(`#settings-openai-key-hint`, "Re-enter the new key to replace the saved key.").
			ExpectBodyWithout("sk-spec-rotated").
			ExpectElement(baseURLField(proxy))
	})

	connected := contract.RepositoryConnected{FullName: "acme/api"}

	f.Run("an approval carries the saved value", func(s *extensions.Scenario) {
		s.Covers("INSTANCE-2.1.1", "INSTANCE-2.1.2").
			Given(connected, saved(proxy)).
			WhenWokenUpFor(time.Minute).
			Then("the approval and the agent's task have it").
			ExpectFacts(
				contract.AdmissionApproved{Repository: "acme/api", OpenAIBaseURL: proxy},
				contract.AgentRunStarted{Run: 1, Repository: "acme/api", At: at("00:00")},
				contract.AgentRunFinished{Run: 1, Repository: "acme/api", Outcome: contract.OutcomeNoPR, At: at("00:00")},
			).
			Expect(s.AgentGotTasks(contract.AgentTask{Repository: "acme/api", OpenAIBaseURL: proxy}))
	})

	f.Run("an approval carries no address when nothing is saved", func(s *extensions.Scenario) {
		s.Covers("INSTANCE-2.1.1").
			Given(connected).
			WhenWokenUpFor(time.Minute).
			Then("the approval leaves the address empty, for OpenAI's own endpoint").
			ExpectFacts(
				contract.AdmissionApproved{Repository: "acme/api"},
				contract.AgentRunStarted{Run: 1, Repository: "acme/api", At: at("00:00")},
				contract.AgentRunFinished{Run: 1, Repository: "acme/api", Outcome: contract.OutcomeNoPR, At: at("00:00")},
			)
	})

	f.Run("a run request carries the value too", func(s *extensions.Scenario) {
		s.Covers("INSTANCE-2.1.1").
			Given(connected, saved(proxy), contract.RepositorySettingsChanged{Repository: "acme/api", Pace: 24, Limit: 12, At: at("00:00")}).
			GivenRunRequestedAt("acme/api", "10:30").
			WhenRunning("10:29", 2*time.Minute).
			Then("the approval on request has it").
			ExpectFacts(
				contract.RunRequested{Repository: "acme/api"},
				contract.AdmissionApproved{Repository: "acme/api", OpenAIBaseURL: proxy},
				contract.AgentRunStarted{Run: 1, Repository: "acme/api", At: at("10:30")},
				contract.AgentRunFinished{Run: 1, Repository: "acme/api", Outcome: contract.OutcomeNoPR, At: at("10:30")},
			)
	})

	f.Run("a change during a run waits for the next decision", func(s *extensions.Scenario) {
		changed := contract.SettingsChanged{OpenAIBaseURL: "https://other.example", At: at("15:10")}
		s.Covers("INSTANCE-2.1.2").
			Given(connected, saved(proxy)).
			GivenAgentWorksFor(30*time.Minute).
			GivenFactWrittenAt("15:10", changed).
			WhenRunning("14:59", time.Hour+32*time.Minute).
			Then("the 15:00 run keeps the old address, and the 16:00 one gets the new").
			ExpectFacts(
				contract.AdmissionApproved{Repository: "acme/api", OpenAIBaseURL: proxy},
				contract.AgentRunStarted{Run: 1, Repository: "acme/api", At: at("15:00")},
				changed,
				contract.AgentRunFinished{Run: 1, Repository: "acme/api", Outcome: contract.OutcomeNoPR, At: at("15:30")},
				contract.AdmissionApproved{Repository: "acme/api", OpenAIBaseURL: "https://other.example"},
				contract.AgentRunStarted{Run: 2, Repository: "acme/api", At: at("16:00")},
				contract.AgentRunFinished{Run: 2, Repository: "acme/api", Outcome: contract.OutcomeNoPR, At: at("16:30")},
			).
			Expect(s.AgentGotTasks(
				contract.AgentTask{Repository: "acme/api", OpenAIBaseURL: proxy},
				contract.AgentTask{Repository: "acme/api", OpenAIBaseURL: "https://other.example"},
			))
	})

	f.Run("the OpenAI form includes model and reasoning fields", func(s *extensions.Scenario) {
		s.Covers("INSTANCE-1.1.11", "INSTANCE-1.1.13").
			Given(contract.SettingsChanged{Model: "gpt-6.3-astra", Reasoning: "high", At: at("00:00")}).
			When(open).
			Then("the model input, its datalist hook, and the reasoning select show the saved values").
			ExpectStatus(http.StatusOK).
			ExpectFacts().
			Expect(s.OpenAIAsked()).
			ExpectText(`label[for="settings-model"]`, "Model").
			ExpectElement(`#openai-settings input#settings-model[name="model"][value="gpt-6.3-astra"][placeholder="gpt-6.2-sol"][list="model-options"][aria-describedby="settings-model-hint"]`).
			ExpectText(`#settings-model-hint`, "Choose a suggestion or enter a model ID, or leave blank to use gpt-6.2-sol.").
			ExpectElement(`#openai-settings datalist#model-options[hx-get="/settings/models"][hx-trigger="load"][hx-target="this"][hx-swap="outerHTML"]`).
			ExpectText(`label[for="settings-reasoning"]`, "Reasoning effort").
			ExpectElement(`#openai-settings select#settings-reasoning[name="reasoning"][aria-describedby="settings-reasoning-hint"]`).
			ExpectText(`#settings-reasoning-hint`, "How hard the model reasons, or Default to let Codex choose.").
			ExpectText(`#settings-reasoning option[value=""]`, "Default").
			ExpectText(`#settings-reasoning option[value="none"]`, "None").
			ExpectText(`#settings-reasoning option[value="minimal"]`, "Minimal").
			ExpectText(`#settings-reasoning option[value="low"]`, "Low").
			ExpectText(`#settings-reasoning option[value="medium"]`, "Medium").
			ExpectText(`#settings-reasoning option[value="high"][selected]`, "High").
			ExpectText(`#settings-reasoning option[value="xhigh"]`, "Extra high").
			ExpectText(`#settings-reasoning option[value="max"]`, "Max")
	})

	f.Run("suggest models from the official OpenAI endpoint", func(s *extensions.Scenario) {
		s.GivenOpenAIListsModels("gpt-6.3-astra", "gpt-6.2-sol", "gpt-6.3-astra", "", "o3").
			Covers("INSTANCE-1.1.12").
			When(spec.Get("/settings/models")).
			Then("the datalist holds unique non-empty models sorted by ID and writes no facts").
			ExpectStatus(http.StatusOK).
			ExpectFacts().
			Expect(s.OpenAIAsked("GET "+extensions.FakeOpenAIURL+"/models")).
			ExpectNoElement(extensions.WholePage).
			ExpectElement(`datalist#model-options`).
			ExpectElementCount(`datalist#model-options option`, 3).
			ExpectElement(`datalist#model-options option:nth-child(1)[value="gpt-6.2-sol"]`).
			ExpectElement(`datalist#model-options option:nth-child(2)[value="gpt-6.3-astra"]`).
			ExpectElement(`datalist#model-options option:nth-child(3)[value="o3"]`)
	})

	f.Run("suggest models from the saved proxy base URL", func(s *extensions.Scenario) {
		s.GivenOpenAIListsModels("gpt-6.3-astra", "gpt-6.2-sol").
			Covers("INSTANCE-1.1.12").
			Given(saved(proxy)).
			When(spec.Get("/settings/models")).
			Then("the model list comes from the configured proxy").
			ExpectStatus(http.StatusOK).
			ExpectFacts().
			Expect(s.OpenAIAsked("GET "+proxy+"/models")).
			ExpectElementCount(`datalist#model-options option`, 2).
			ExpectElement(`datalist#model-options option:nth-child(1)[value="gpt-6.2-sol"]`).
			ExpectElement(`datalist#model-options option:nth-child(2)[value="gpt-6.3-astra"]`)
	})

	for _, tt := range []struct {
		name  string
		setup func(*extensions.Scenario)
	}{
		{"OpenAI is unreachable", func(s *extensions.Scenario) { s.GivenOpenAIUnreachable() }},
		{"OpenAI answers 500", func(s *extensions.Scenario) { s.GivenOpenAIAnswers(http.StatusInternalServerError) }},
		{"OpenAI redirects", func(s *extensions.Scenario) { s.GivenOpenAIAnswers(http.StatusFound) }},
		{"OpenAI returns unreadable JSON", func(s *extensions.Scenario) { s.GivenOpenAIReturnsBody("not json") }},
	} {
		f.Run("suggest no models when "+tt.name, func(s *extensions.Scenario) {
			tt.setup(s.Covers("INSTANCE-1.1.12"))
			s.When(spec.Get("/settings/models")).
				Then("the datalist is empty and no fact is written").
				ExpectStatus(http.StatusOK).
				ExpectFacts().
				ExpectElement(`datalist#model-options`).
				ExpectNoElement(`datalist#model-options option`)
		})
	}

	f.Run("save a model and reasoning effort", func(s *extensions.Scenario) {
		s.Covers("INSTANCE-1.2.10").
			Given(saved(proxy)).
			When(spec.Post("/settings").WithForm("openai_base_url", proxy).WithForm("model", "  gpt-6.3-astra  ").WithForm("reasoning", " MAX ")).
			Then("both are normalized and saved without asking OpenAI").
			ExpectStatus(http.StatusOK).
			ExpectFacts(contract.SettingsChanged{OpenAIBaseURL: proxy, Model: "gpt-6.3-astra", Reasoning: "max", At: at("00:00")}).
			Expect(s.OpenAIAsked()).
			ExpectElement(`#settings-model[value="gpt-6.3-astra"]`).
			ExpectElement(`#settings-reasoning option[value="max"][selected]`).
			ExpectText(savedStatus, "Saved")
	})

	f.Run("save unchanged model and reasoning effort", func(s *extensions.Scenario) {
		s.Covers("INSTANCE-1.2.10").
			Given(contract.SettingsChanged{OpenAIBaseURL: proxy, Model: "gpt-6.3-astra", Reasoning: "high", At: at("00:00")}).
			When(spec.Post("/settings").WithForm("openai_base_url", proxy).WithForm("model", "gpt-6.3-astra").WithForm("reasoning", "high")).
			Then("no fact is written and the panel says saved").
			ExpectStatus(http.StatusOK).
			ExpectFacts().
			ExpectText(savedStatus, "Saved")
	})

	f.Run("omitting model and reasoning keeps them in effect", func(s *extensions.Scenario) {
		s.Covers("INSTANCE-1.2.10").
			Given(contract.SettingsChanged{OpenAIBaseURL: proxy, Model: "gpt-6.3-astra", Reasoning: "high", At: at("00:00")}).
			When(save("https://other.example")).
			Then("changing only the base URL preserves the saved model and reasoning").
			ExpectStatus(http.StatusOK).
			ExpectFacts(contract.SettingsChanged{OpenAIBaseURL: "https://other.example", Model: "gpt-6.3-astra", Reasoning: "high", At: at("00:00")}).
			ExpectElement(`#settings-model[value="gpt-6.3-astra"]`).
			ExpectElement(`#settings-reasoning option[value="high"][selected]`)
	})

	f.Run("clear model and reasoning back to defaults", func(s *extensions.Scenario) {
		s.Covers("INSTANCE-1.2.11").
			Given(contract.SettingsChanged{OpenAIBaseURL: proxy, Model: "gpt-6.3-astra", Reasoning: "high", At: at("00:00")}).
			When(spec.Post("/settings").WithForm("openai_base_url", proxy).WithForm("model", "  ").WithForm("reasoning", "")).
			Then("both are cleared in SettingsChanged").
			ExpectStatus(http.StatusOK).
			ExpectFacts(contract.SettingsChanged{OpenAIBaseURL: proxy, At: at("00:00")}).
			ExpectElement(`#settings-model[value=""]`).
			ExpectElement(`#settings-reasoning option[value=""][selected]`).
			ExpectText(savedStatus, "Saved")
	})

	for _, tt := range []struct{ name, value, attr string }{
		{"with a space", "gpt 6.2", "gpt 6.2"},
		{"with a tab", "gpt-6.2-sol\tfast", `gpt-6.2-sol\9 fast`},
		{"with a newline", "gpt-6.2-sol\nfast", `gpt-6.2-sol\a fast`},
		{"with a leading hyphen", "-gpt-6.2-sol", "-gpt-6.2-sol"},
	} {
		f.Run("reject a model "+tt.name, func(s *extensions.Scenario) {
			s.Covers("INSTANCE-1.2.12", "INSTANCE-1.2.7").
				When(spec.Post("/settings").WithForm("openai_base_url", proxy).WithForm("model", tt.value).WithForm("reasoning", " HIGH ")).
				Then("the request is rejected, nothing is saved, and only the model field is marked invalid").
				ExpectStatus(http.StatusUnprocessableEntity).
				ExpectFacts().
				Expect(s.OpenAIAsked()).
				ExpectText(settingsAlert, "Enter a model ID without spaces or a leading hyphen").
				ExpectElement(`#settings-model[value="`+tt.attr+`"][aria-invalid="true"][aria-describedby="settings-model-hint settings-model-error"]`).
				ExpectText(`#settings-model-error`, "Enter a model ID without spaces or a leading hyphen").
				ExpectNoElement(`#settings-openai-base-url[aria-invalid]`).
				ExpectNoElement(`#settings-reasoning[aria-invalid]`).
				ExpectElement(baseURLField(proxy)).
				ExpectElement(`#settings-reasoning option[value="high"][selected]`).
				ExpectNoElement(savedStatus)
		})
	}

	f.Run("reject an unknown reasoning effort", func(s *extensions.Scenario) {
		s.Covers("INSTANCE-1.2.13", "INSTANCE-1.2.7").
			When(spec.Post("/settings").WithForm("openai_base_url", proxy).WithForm("model", "gpt-6.3-astra").WithForm("reasoning", "ultra")).
			Then("the request is rejected, nothing is saved, and only the reasoning field is marked invalid").
			ExpectStatus(http.StatusUnprocessableEntity).
			ExpectFacts().
			Expect(s.OpenAIAsked()).
			ExpectText(settingsAlert, "Choose one of: none, minimal, low, medium, high, xhigh, max, or leave default").
			ExpectElement(`#settings-reasoning[aria-invalid="true"][aria-describedby="settings-reasoning-hint settings-reasoning-error"]`).
			ExpectText(`#settings-reasoning-error`, "Choose one of: none, minimal, low, medium, high, xhigh, max, or leave default").
			ExpectNoElement(`#settings-openai-base-url[aria-invalid]`).
			ExpectNoElement(`#settings-model[aria-invalid]`).
			ExpectElement(`#settings-model[value="gpt-6.3-astra"]`).
			ExpectNoElement(savedStatus)
	})

	f.Run("an approval carries the saved model and reasoning and snapshots them across runs", func(s *extensions.Scenario) {
		initial := contract.SettingsChanged{OpenAIBaseURL: proxy, Model: "gpt-6.2-sol", Reasoning: "high", At: at("00:00")}
		updated := contract.SettingsChanged{OpenAIBaseURL: proxy, Model: "gpt-6.3-astra", Reasoning: "xhigh", At: at("15:10")}
		s.Covers("INSTANCE-2.1.3").
			Given(connected, initial).
			GivenAgentWorksFor(30*time.Minute).
			GivenFactWrittenAt("15:10", updated).
			WhenRunning("14:59", time.Hour+32*time.Minute).
			Then("the 15:00 run keeps the old model and reasoning, and the 16:00 run gets the new").
			ExpectFacts(
				contract.AdmissionApproved{Repository: "acme/api", OpenAIBaseURL: proxy, Model: "gpt-6.2-sol", Reasoning: "high"},
				contract.AgentRunStarted{Run: 1, Repository: "acme/api", At: at("15:00")},
				updated,
				contract.AgentRunFinished{Run: 1, Repository: "acme/api", Outcome: contract.OutcomeNoPR, At: at("15:30")},
				contract.AdmissionApproved{Repository: "acme/api", OpenAIBaseURL: proxy, Model: "gpt-6.3-astra", Reasoning: "xhigh"},
				contract.AgentRunStarted{Run: 2, Repository: "acme/api", At: at("16:00")},
				contract.AgentRunFinished{Run: 2, Repository: "acme/api", Outcome: contract.OutcomeNoPR, At: at("16:30")},
			).
			Expect(s.AgentGotTasks(
				contract.AgentTask{Repository: "acme/api", OpenAIBaseURL: proxy, Model: "gpt-6.2-sol", Reasoning: "high"},
				contract.AgentTask{Repository: "acme/api", OpenAIBaseURL: proxy, Model: "gpt-6.3-astra", Reasoning: "xhigh"},
			))
	})

	f.Run("a run request carries the saved model and reasoning", func(s *extensions.Scenario) {
		initial := contract.SettingsChanged{OpenAIBaseURL: proxy, Model: "gpt-6.3-astra", Reasoning: "medium", At: at("00:00")}
		s.Covers("INSTANCE-2.1.3").
			Given(connected, initial, contract.RepositorySettingsChanged{Repository: "acme/api", Pace: 24, Limit: 12, At: at("00:00")}).
			GivenRunRequestedAt("acme/api", "10:30").
			WhenRunning("10:29", 2*time.Minute).
			Then("the approval on request carries them to the agent").
			ExpectFacts(
				contract.RunRequested{Repository: "acme/api"},
				contract.AdmissionApproved{Repository: "acme/api", OpenAIBaseURL: proxy, Model: "gpt-6.3-astra", Reasoning: "medium"},
				contract.AgentRunStarted{Run: 1, Repository: "acme/api", At: at("10:30")},
				contract.AgentRunFinished{Run: 1, Repository: "acme/api", Outcome: contract.OutcomeNoPR, At: at("10:30")},
			).
			Expect(s.AgentGotTasks(contract.AgentTask{Repository: "acme/api", OpenAIBaseURL: proxy, Model: "gpt-6.3-astra", Reasoning: "medium"}))
	})
}
