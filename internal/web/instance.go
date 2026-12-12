package web

import (
	"bytes"
	"net/http"
	"strings"
	"time"

	"github.com/Andrew-Sem/gc/internal/domain"
	"github.com/Andrew-Sem/gc/specs/contract"
)

// instanceForm is what the settings panel shows: what setup saved, the OpenAI Base URL in the
// form, and how the latest save went.
type instanceForm struct {
	setup          setupForm
	baseURL        string
	saved          bool
	problem        string
	baseURLProblem string
	keyProblem     string
	retryKey       bool
}

func (form instanceForm) keyHint() string {
	if form.retryKey {
		return "Re-enter the new key to replace the saved key."
	}
	return "Leave blank to keep the saved key."
}

func (s *server) newInstanceForm(r *http.Request) instanceForm {
	setup := s.setupForm(r)
	return instanceForm{setup: setup, baseURL: setup.openAIBaseURL}
}

// instancePage is the settings panel for the dialog. The settings live only in the dialog, so an
// address bar request goes to the repositories page.
func (s *server) instancePage(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("HX-Request") != "true" {
		http.Redirect(w, r, "/repositories", http.StatusSeeOther)
		return
	}
	s.renderSettingsPanel(w, r, http.StatusOK, s.newInstanceForm(r))
}

// saveInstanceSettings saves the OpenAI Base URL and, when one is given, a new key, which is
// checked at that address first.
func (s *server) saveInstanceSettings(w http.ResponseWriter, r *http.Request) {
	form := s.newInstanceForm(r)
	form.baseURL = r.FormValue("openai_base_url")
	key := strings.TrimSpace(r.FormValue("openai_api_key"))
	baseURL, valid := domain.NormalizeBaseURL(form.baseURL)
	if !valid {
		form.retryKey = key != ""
		form.baseURLProblem = "Enter an absolute http or https URL without credentials, query, or fragment"
		s.renderSettingsPanel(w, r, http.StatusUnprocessableEntity, form)
		return
	}
	if key != "" {
		if problem, status := s.checkOpenAIKey(r.Context(), key, baseURL); problem != "" {
			form.retryKey = true
			if status == http.StatusUnprocessableEntity {
				form.keyProblem = problem
			} else {
				form.problem = problem
			}
			s.renderSettingsPanel(w, r, status, form)
			return
		}
	}
	now := time.Now().UTC()
	if baseURL != domain.OpenAIBaseURL(s.journal.Facts()) {
		s.journal.Append(contract.SettingsChanged{OpenAIBaseURL: baseURL, At: now})
	}
	if key != "" {
		s.deps.Vault.SetSecrets(map[string]string{contract.SecretOpenAIKey: key})
		s.journal.Append(contract.OpenAIKeySaved{At: now})
	}
	form.baseURL, form.saved = baseURL, true
	s.renderSettingsPanel(w, r, http.StatusOK, form)
}

func (s *server) renderSettingsPanel(w http.ResponseWriter, r *http.Request, status int, form instanceForm) {
	var panel bytes.Buffer
	if err := instancePanel(form).Render(r.Context(), &panel); err != nil {
		http.Error(w, "cannot render the panel", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	panel.WriteTo(w)
}
