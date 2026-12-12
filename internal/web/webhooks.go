package web

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"slices"

	"github.com/Andrew-Sem/gc/internal/domain"
	"github.com/Andrew-Sem/gc/internal/github"
	"github.com/Andrew-Sem/gc/specs/contract"
)

const webhookBodyLimit = 25 << 20

var usedActions = []string{"opened", "reopened", "closed", "synchronize", "edited", "ready_for_review", "converted_to_draft"}

type pullRequestEvent struct {
	Action      string      `json:"action"`
	PullRequest github.Pull `json:"pull_request"`
	Repository  struct {
		FullName *string `json:"full_name"`
	} `json:"repository"`
}

func (e pullRequestEvent) snapshot() (contract.PrStateChanged, bool) {
	if e.Repository.FullName == nil {
		return contract.PrStateChanged{}, false
	}
	return pullSnapshot(e.PullRequest, normalize(*e.Repository.FullName))
}

func (s *server) receiveWebhook(w http.ResponseWriter, r *http.Request) {
	if r.ContentLength > webhookBodyLimit {
		w.WriteHeader(http.StatusRequestEntityTooLarge)
		return
	}
	kind := r.Header.Get("X-GitHub-Event")
	secret := s.deps.Vault.Secret(contract.SecretWebhook)
	mac := hmac.New(sha256.New, []byte(secret))
	var payload bytes.Buffer
	var dst io.Writer = mac
	if kind == "pull_request" || kind == "check_run" {
		dst = io.MultiWriter(mac, &payload)
	}
	_, err := io.Copy(dst, http.MaxBytesReader(w, r.Body, webhookBodyLimit))
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		w.WriteHeader(http.StatusRequestEntityTooLarge)
		return
	}
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	want := "sha256=" + hex.EncodeToString(mac.Sum(nil))
	if secret == "" || !hmac.Equal([]byte(r.Header.Get("X-Hub-Signature-256")), []byte(want)) {
		http.Error(w, "Invalid signature", http.StatusUnauthorized)
		return
	}
	id := r.Header.Get("X-GitHub-Delivery")
	if id == "" || kind == "" {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	s.webhooks.Lock()
	defer s.webhooks.Unlock()
	if s.deliveries[id] {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if kind == "check_run" {
		s.receiveCheckRun(w, id, payload.Bytes())
		return
	}
	if kind != "pull_request" {
		s.deliveries[id] = true
		w.WriteHeader(http.StatusNoContent)
		return
	}
	var event pullRequestEvent
	if err := json.Unmarshal(payload.Bytes(), &event); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	snapshot, complete := event.snapshot()
	if !complete {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	s.deliveries[id] = true
	facts := s.journal.Facts()
	if slices.Contains(usedActions, event.Action) && domain.IsOurPR(facts, snapshot.Repository, snapshot.Number) {
		record(s.journal, snapshot)
	}
	w.WriteHeader(http.StatusNoContent)
}

var usedCheckRunActions = []string{"created", "rerequested", "completed"}

type checkRunEvent struct {
	Action   string `json:"action"`
	CheckRun struct {
		github.CheckRun
		PullRequests []struct {
			Number int `json:"number"`
		} `json:"pull_requests"`
	} `json:"check_run"`
	Repository struct {
		FullName *string `json:"full_name"`
	} `json:"repository"`
}

func (s *server) receiveCheckRun(w http.ResponseWriter, id string, body []byte) {
	var event checkRunEvent
	if err := json.Unmarshal(body, &event); err != nil || event.Repository.FullName == nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	run, complete := event.CheckRun.Snapshot()
	if !complete {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	s.deliveries[id] = true
	if slices.Contains(usedCheckRunActions, event.Action) {
		recording.Lock()
		defer recording.Unlock()
		repository := normalize(*event.Repository.FullName)
		var seen []int
		for _, pull := range event.CheckRun.PullRequests {
			if slices.Contains(seen, pull.Number) || !domain.IsOurPR(s.journal.Facts(), repository, pull.Number) {
				continue
			}
			seen = append(seen, pull.Number)
			recordCheckRunLocked(s.journal, repository, pull.Number, run)
		}
	}
	w.WriteHeader(http.StatusNoContent)
}
