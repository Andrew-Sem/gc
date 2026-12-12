package extensions

import (
	"errors"
	"io"
	"net/http"
	"slices"
	"strings"
	"sync"

	"github.com/Andrew-Sem/gc/framework/spec"
)

const (
	FakeOpenAIURL = "https://openai.spec.test/v1"
	// RevokedOpenAIKey is a key OpenAI does not accept.
	RevokedOpenAIKey = "sk-spec-revoked"
)

// fakeOpenAI answers a model list for any key but the revoked one.
type fakeOpenAI struct {
	mu          sync.Mutex
	unreachable bool
	answer      int
	asked       []string
}

func (o *fakeOpenAI) RoundTrip(req *http.Request) (*http.Response, error) {
	o.mu.Lock()
	o.asked = append(o.asked, req.Method+" "+req.URL.String())
	unreachable, answer := o.unreachable, o.answer
	o.mu.Unlock()
	if unreachable {
		return nil, errors.New("connection refused")
	}
	status := http.StatusOK
	header := http.Header{}
	switch {
	case answer == http.StatusFound && req.URL.Path != "/login":
		status = answer
		header.Set("Location", "/login")
	case answer == http.StatusFound:
		status = http.StatusOK
	case answer != 0:
		status = answer
	case req.Method != http.MethodGet || !strings.HasSuffix(req.URL.Path, "/models"):
		status = http.StatusNotFound
	case req.Header.Get("Authorization") == "Bearer "+RevokedOpenAIKey || !strings.HasPrefix(req.Header.Get("Authorization"), "Bearer "):
		status = http.StatusUnauthorized
	}
	return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(`{"data":[]}`)), Header: header, Request: req}, nil
}

func (s *Scenario) GivenOpenAIUnreachable() *Scenario {
	s.openAI.mu.Lock()
	s.openAI.unreachable = true
	s.openAI.mu.Unlock()
	return s
}

func (s *Scenario) GivenOpenAIAnswers(status int) *Scenario {
	s.openAI.mu.Lock()
	s.openAI.answer = status
	s.openAI.mu.Unlock()
	return s
}

type openAIAsked struct{ want, got []string }

func (p openAIAsked) String() string {
	return "expected OpenAI asked " + strings.Join(p.want, ", ") + ", got " + strings.Join(p.got, ", ")
}

// OpenAIAsked checks the requests OpenAI got, as "METHOD URL".
func (s *Scenario) OpenAIAsked(requests ...string) func() spec.Problem {
	return func() spec.Problem {
		s.openAI.mu.Lock()
		defer s.openAI.mu.Unlock()
		if !slices.Equal(s.openAI.asked, requests) {
			return openAIAsked{want: requests, got: s.openAI.asked}
		}
		return nil
	}
}
