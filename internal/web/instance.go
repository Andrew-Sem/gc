package web

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/Andrew-Sem/gc/internal/domain"
	"github.com/Andrew-Sem/gc/specs/contract"
)

// instanceForm is what the settings panel shows: what setup saved, the OpenAI settings in the
// form, and how the latest save went.
type instanceForm struct {
	setup            setupForm
	baseURL          string
	model            string
	reasoning        string
	saved            bool
	problem          string
	baseURLProblem   string
	keyProblem       string
	modelProblem     string
	reasoningProblem string
	retryKey         bool
}

var reasoningOptions = []struct{ value, label string }{
	{"", "Default"},
	{"none", "None"},
	{"minimal", "Minimal"},
	{"low", "Low"},
	{"medium", "Medium"},
	{"high", "High"},
	{"xhigh", "Extra high"},
	{"max", "Max"},
}

func (form instanceForm) keyHint() string {
	if form.retryKey {
		return "Re-enter the new key to replace the saved key."
	}
	return "Leave blank to keep the saved key."
}

func (s *server) newInstanceForm(r *http.Request) instanceForm {
	setup := s.setupForm(r)
	current := domain.InstanceSettingsOf(s.journal.Facts())
	return instanceForm{
		setup:     setup,
		baseURL:   current.OpenAIBaseURL,
		model:     current.Model,
		reasoning: current.Reasoning,
	}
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

func (s *server) modelOptions(w http.ResponseWriter, r *http.Request) {
	models := s.listOpenAIModels(r.Context())
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = modelOptions(models).Render(r.Context(), w)
}

func (s *server) listOpenAIModels(ctx context.Context) []string {
	key := s.deps.Vault.Secret(contract.SecretOpenAIKey)
	if key == "" {
		return nil
	}
	base := cmp.Or(domain.OpenAIBaseURL(s.journal.Facts()), s.deps.OpenAI.APIURL, "https://api.openai.com/v1")
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimSuffix(base, "/")+"/models", nil)
	if err != nil {
		return nil
	}
	req.Header.Set("Authorization", "Bearer "+key)
	client := http.Client{
		Transport:     s.deps.OpenAI.Transport,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	resp, err := client.Do(req)
	if err != nil {
		log.Printf("cannot list OpenAI models at %s: %v", base, err)
		return nil
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		log.Printf("cannot list OpenAI models at %s: %s", base, resp.Status)
		return nil
	}
	var payload struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&payload); err != nil {
		log.Printf("cannot read OpenAI models from %s: %v", base, err)
		return nil
	}
	var ids []string
	for _, entry := range payload.Data {
		if id := strings.TrimSpace(entry.ID); id != "" {
			ids = append(ids, id)
		}
	}
	slices.Sort(ids)
	return slices.Compact(ids)
}

// saveInstanceSettings saves the OpenAI Base URL, model, reasoning effort, and, when one is given,
// a new key, which is checked at that address first.
func (s *server) saveInstanceSettings(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	current := domain.InstanceSettingsOf(s.journal.Facts())
	form := s.newInstanceForm(r)
	if _, sent := r.PostForm["openai_base_url"]; sent {
		form.baseURL = r.PostFormValue("openai_base_url")
	}
	if _, sent := r.PostForm["model"]; sent {
		form.model = r.PostFormValue("model")
	}
	if _, sent := r.PostForm["reasoning"]; sent {
		form.reasoning = r.PostFormValue("reasoning")
	}
	key := strings.TrimSpace(r.PostFormValue("openai_api_key"))

	baseURL, baseValid := domain.NormalizeBaseURL(form.baseURL)
	model, modelValid := domain.NormalizeModel(form.model)
	reasoning, reasoningValid := domain.NormalizeReasoning(form.reasoning)
	if reasoningValid {
		form.reasoning = reasoning
	}
	if !baseValid || !modelValid || !reasoningValid {
		form.retryKey = key != ""
		if !baseValid {
			form.baseURLProblem = "Enter an absolute http or https URL without credentials, query, or fragment"
		}
		if !modelValid {
			form.modelProblem = "Enter a model ID without spaces or a leading hyphen"
		}
		if !reasoningValid {
			form.reasoningProblem = "Choose one of: none, minimal, low, medium, high, xhigh, max, or leave default"
		}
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
	next := domain.InstanceSettings{OpenAIBaseURL: baseURL, Model: model, Reasoning: reasoning}
	if next != current {
		s.journal.Append(contract.SettingsChanged{
			OpenAIBaseURL: next.OpenAIBaseURL,
			Model:         next.Model,
			Reasoning:     next.Reasoning,
			At:            now,
		})
	}
	if key != "" {
		s.deps.Vault.SetSecrets(map[string]string{contract.SecretOpenAIKey: key})
		s.journal.Append(contract.OpenAIKeySaved{At: now})
	}
	form.baseURL, form.model, form.reasoning, form.saved = next.OpenAIBaseURL, next.Model, next.Reasoning, true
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
