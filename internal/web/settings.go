package web

import (
	"bytes"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/Andrew-Sem/gc/internal/domain"
	"github.com/Andrew-Sem/gc/specs/contract"
)

type settingsForm struct {
	Repository    string
	Pace          string
	Limit         string
	Merge         bool
	InDescription bool
	Saved         bool
	Problem       string
	PaceProblem   string
	LimitProblem  string
}

func (s *server) settingsPage(w http.ResponseWriter, r *http.Request) {
	fullName := normalize(r.PathValue("owner") + "/" + r.PathValue("name"))
	facts := s.journal.Facts()
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if !domain.IsConnected(facts, fullName) {
		http.Error(w, "This repository is not connected", http.StatusNotFound)
		return
	}
	settings := domain.RepositorySettings(facts, fullName)
	form := settingsForm{Repository: fullName, Pace: strconv.Itoa(settings.Pace), Limit: strconv.Itoa(settings.Limit), Merge: settings.Merge, InDescription: settings.ReportInDescription}
	if err := settingsView(form).Render(r.Context(), w); err != nil {
		http.Error(w, "cannot render the page", http.StatusInternalServerError)
	}
}

func (s *server) saveSettings(w http.ResponseWriter, r *http.Request) {
	form := settingsForm{
		Repository:    normalize(r.PathValue("owner") + "/" + r.PathValue("name")),
		Pace:          strings.TrimSpace(r.FormValue("pace")),
		Limit:         strings.TrimSpace(r.FormValue("limit")),
		Merge:         r.FormValue("merge") != "",
		InDescription: r.FormValue("report_in_description") != "",
	}
	s.applySettings(&form)
	status := http.StatusOK
	if !form.Saved {
		status = http.StatusUnprocessableEntity
	}
	s.renderSettings(w, r, status, form)
}

func (s *server) applySettings(form *settingsForm) {
	s.repoChanges.take()
	defer s.repoChanges.give()
	facts := s.journal.Facts()
	if !domain.IsConnected(facts, form.Repository) {
		form.Problem = "This repository is not connected"
		return
	}
	pace, paceOK := wholeNumber(form.Pace, 0, domain.MaxPace)
	limit, limitOK := wholeNumber(form.Limit, 1, domain.MaxLimit)
	if !paceOK {
		form.PaceProblem = "Pace must be a whole number of hours from 0 to 168"
	}
	if !limitOK {
		form.LimitProblem = "Maximum open must be a whole number from 1 to 100"
	}
	if !paceOK || !limitOK {
		return
	}
	if !domain.RepositorySettings(facts, form.Repository).Same(pace, limit, form.Merge, form.InDescription) {
		s.journal.Append(contract.RepositorySettingsChanged{Repository: form.Repository, Pace: pace, Limit: limit, Merge: form.Merge, ReportInDescription: form.InDescription, At: time.Now().UTC()})
	}
	form.Pace, form.Limit, form.Saved = strconv.Itoa(pace), strconv.Itoa(limit), true
}

func wholeNumber(text string, min, max int) (int, bool) {
	n, err := strconv.Atoi(text)
	return n, err == nil && n >= min && n <= max
}

func (s *server) renderSettings(w http.ResponseWriter, r *http.Request, status int, form settingsForm) {
	var panel bytes.Buffer
	if err := settingsPanel(form).Render(r.Context(), &panel); err != nil {
		http.Error(w, "cannot render the panel", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	panel.WriteTo(w)
}
