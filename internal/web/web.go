package web

import (
	"bytes"
	"errors"
	"io"
	"log"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/Andrew-Sem/gc/internal/domain"
	"github.com/Andrew-Sem/gc/internal/github"
	"github.com/Andrew-Sem/gc/specs/contract"
	"github.com/Andrew-Sem/gc/ui"
)

type problem int

const (
	noProblem problem = iota
	noAccess
	malformedName
	githubSilent
	tokenRejected
	githubFailed
	rateLimited
	moved
	runRequested
	notConnected
	noRoom
	sweepRequested
	alreadyRunning
	alreadyRequested
)

type server struct {
	deps          contract.Dependencies
	journal       contract.Journal
	repoChanges   turn
	firstFact     int
	webhooks      sync.Mutex
	deliveries    map[string]bool
	logins        logins
	manifestMu    sync.Mutex
	manifestState string
}

func New(deps contract.Dependencies) http.Handler {
	return handlerSince(deps, 0, newTurn())
}

func handlerSince(deps contract.Dependencies, firstFact int, repoChanges turn) http.Handler {
	s := &server{deps: deps, journal: deps.Journal, firstFact: firstFact, repoChanges: repoChanges, deliveries: map[string]bool{}}
	mux := http.NewServeMux()
	mux.Handle("GET /static/", ui.Static())
	mux.Handle("GET /{$}", http.RedirectHandler("/repositories", http.StatusFound))
	mux.HandleFunc("GET /repositories", s.repositoriesPage)
	mux.HandleFunc("GET /repositories/options", s.repositoryOptions)
	sameSite := http.NewCrossOriginProtection()
	mux.Handle("POST /repositories", sameSite.Handler(http.HandlerFunc(s.connectRepository)))
	mux.Handle("POST /repositories/{owner}/{name}/disconnect", sameSite.Handler(http.HandlerFunc(s.disconnectRepository)))
	mux.Handle("POST /repositories/{owner}/{name}/run", sameSite.Handler(http.HandlerFunc(s.requestRun)))
	mux.Handle("POST /repositories/{owner}/{name}/sweep", sameSite.Handler(http.HandlerFunc(s.requestSweep)))
	mux.HandleFunc("GET /repositories/{owner}/{name}/settings", s.settingsPage)
	mux.Handle("POST /repositories/{owner}/{name}/settings", sameSite.Handler(http.HandlerFunc(s.saveSettings)))
	mux.HandleFunc("GET /settings", s.instancePage)
	mux.HandleFunc("GET /settings/models", s.modelOptions)
	mux.Handle("POST /settings", sameSite.Handler(http.HandlerFunc(s.saveInstanceSettings)))
	mux.HandleFunc("GET /runs", s.runsPage)
	mux.HandleFunc("GET /pulls", s.pullsPage)
	mux.HandleFunc("GET /pulls/panel", s.pullsPanel)
	mux.HandleFunc("GET /runs/panel", s.runsPanel)
	mux.HandleFunc("GET /runs/events", s.runsEvents)
	mux.HandleFunc("GET /runs/{number}", s.runPage)
	mux.HandleFunc("GET /runs/{number}/panel", s.runPanel)
	mux.HandleFunc("GET /login", s.signInPage)
	mux.Handle("POST /login", sameSite.Handler(http.HandlerFunc(s.signIn)))
	mux.Handle("POST /logout", sameSite.Handler(http.HandlerFunc(s.signOut)))
	mux.HandleFunc("GET /setup", s.setupPage)
	mux.Handle("POST /setup/code", sameSite.Handler(http.HandlerFunc(s.checkCode)))
	mux.Handle("POST /setup/login", sameSite.Handler(http.HandlerFunc(s.saveLogin)))
	mux.Handle("POST /setup/github", sameSite.Handler(http.HandlerFunc(s.startGitHubApp)))
	mux.Handle("POST /setup/github/existing", sameSite.Handler(http.HandlerFunc(s.connectExistingGitHubApp)))
	mux.HandleFunc("GET /setup/github/callback", s.finishGitHubApp)
	mux.Handle("POST /setup/openai", sameSite.Handler(http.HandlerFunc(s.saveOpenAIKey)))
	return s.guard(http.HandlerFunc(s.receiveWebhook), mux)
}

func (s *server) repositoriesPage(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := repositoriesView(s.repositoryRows(), r.URL.Query().Get("setup") == "done").Render(r.Context(), w); err != nil {
		http.Error(w, "cannot render the page", http.StatusInternalServerError)
	}
}

func (s *server) runsPage(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := runsView(domain.Runs(s.journal.Facts()), time.Now()).Render(r.Context(), w); err != nil {
		http.Error(w, "cannot render the page", http.StatusInternalServerError)
	}
}

func (s *server) pullsPage(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	facts := s.journal.Facts()
	if err := pullsView(domain.OpenPulls(facts), domain.MergeRateOf(facts)).Render(r.Context(), w); err != nil {
		http.Error(w, "cannot render the page", http.StatusInternalServerError)
	}
}

func (s *server) pullsPanel(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	facts := s.journal.Facts()
	if err := pullsPanel(domain.OpenPulls(facts), domain.MergeRateOf(facts)).Render(r.Context(), w); err != nil {
		http.Error(w, "cannot render the panel", http.StatusInternalServerError)
	}
}

func (s *server) runsPanel(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := runsPanel(domain.Runs(s.journal.Facts()), time.Now()).Render(r.Context(), w); err != nil {
		http.Error(w, "cannot render the panel", http.StatusInternalServerError)
	}
}

func (s *server) runsEvents(w http.ResponseWriter, r *http.Request) {
	changes, cancel := s.journal.Subscribe()
	defer cancel()
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	stream := http.NewResponseController(w)
	if err := stream.Flush(); err != nil {
		return
	}
	for {
		select {
		case <-r.Context().Done():
			return
		case <-changes:
			if _, err := io.WriteString(w, "data: changed\n\n"); err != nil {
				return
			}
			if err := stream.Flush(); err != nil {
				return
			}
		}
	}
}

func (s *server) connectRepository(w http.ResponseWriter, r *http.Request) {
	fullName := normalize(r.FormValue("repo"))
	if !domain.ValidFullName(fullName) {
		s.renderPanel(w, r, http.StatusUnprocessableEntity, malformedName)
		return
	}
	if domain.IsConnected(s.journal.Facts(), fullName) {
		s.renderPanel(w, r, http.StatusOK, noProblem)
		return
	}
	ok, err := s.client().CanAccess(r.Context(), fullName)
	switch {
	case errors.Is(err, github.ErrTokenRejected):
		s.renderPanel(w, r, http.StatusBadGateway, tokenRejected)
		return
	case errors.Is(err, github.ErrRateLimited):
		s.renderPanel(w, r, http.StatusBadGateway, rateLimited)
		return
	case errors.Is(err, github.ErrMoved):
		s.renderPanel(w, r, http.StatusUnprocessableEntity, moved)
		return
	case errors.Is(err, github.ErrFailed):
		s.renderPanel(w, r, http.StatusBadGateway, githubFailed)
		return
	case err != nil:
		s.renderPanel(w, r, http.StatusBadGateway, githubSilent)
		return
	}
	if !ok {
		s.renderPanel(w, r, http.StatusUnprocessableEntity, noAccess)
		return
	}
	s.setConnected(fullName, true)
	s.renderPanel(w, r, http.StatusOK, noProblem)
}

func (s *server) disconnectRepository(w http.ResponseWriter, r *http.Request) {
	fullName := normalize(r.PathValue("owner") + "/" + r.PathValue("name"))
	s.setConnected(fullName, false)
	s.renderPanel(w, r, http.StatusOK, noProblem)
}

func (s *server) setConnected(fullName string, connected bool) {
	s.repoChanges.take()
	defer s.repoChanges.give()
	if domain.IsConnected(s.journal.Facts(), fullName) == connected {
		return
	}
	if connected {
		s.journal.Append(contract.RepositoryConnected{FullName: fullName})
	} else {
		s.journal.Append(contract.RepositoryDisconnected{FullName: fullName})
	}
}

func (s *server) requestRun(w http.ResponseWriter, r *http.Request) {
	fullName := normalize(r.PathValue("owner") + "/" + r.PathValue("name"))
	facts, ok := s.enqueue(fullName, contract.RunRequested{Repository: fullName})
	if !ok {
		s.renderPanel(w, r, http.StatusUnprocessableEntity, notConnected)
		return
	}
	running, pending := domain.WorkingRun(facts, fullName), domain.PendingRunRequest(facts[s.firstFact:], fullName)
	open, limit, room := domain.HasRoom(facts, fullName)
	switch {
	case running != 0:
		s.renderPanelWith(w, r, http.StatusOK, panelState{problem: alreadyRunning, running: running})
		return
	case pending:
		s.renderPanel(w, r, http.StatusOK, alreadyRequested)
		return
	case !room:
		s.renderPanelWith(w, r, http.StatusOK, panelState{problem: noRoom, repository: fullName, open: open, limit: limit})
		return
	}
	s.renderPanel(w, r, http.StatusOK, runRequested)
}

func (s *server) requestSweep(w http.ResponseWriter, r *http.Request) {
	fullName := normalize(r.PathValue("owner") + "/" + r.PathValue("name"))
	if _, ok := s.enqueue(fullName, contract.SweepRequested{Repository: fullName}); !ok {
		s.renderPanel(w, r, http.StatusUnprocessableEntity, notConnected)
		return
	}
	s.renderPanel(w, r, http.StatusOK, sweepRequested)
}

func (s *server) enqueue(repository string, request contract.Fact) ([]contract.Fact, bool) {
	s.repoChanges.take()
	defer s.repoChanges.give()
	facts := s.journal.Facts()
	if !domain.IsConnected(facts, repository) {
		return nil, false
	}
	s.journal.Append(request)
	return facts, true
}

func normalize(fullName string) string {
	return strings.ToLower(strings.TrimSpace(fullName))
}

type panelState struct {
	input       string
	problem     problem
	repository  string
	open, limit int
	running     int
}

func (s *server) renderPanel(w http.ResponseWriter, r *http.Request, status int, p problem) {
	state := panelState{problem: p}
	if status >= 400 && r.URL.Path == "/repositories" {
		state.input = r.FormValue("repo")
	}
	s.renderPanelWith(w, r, status, state)
}

func (s *server) renderPanelWith(w http.ResponseWriter, r *http.Request, status int, state panelState) {
	var panel bytes.Buffer
	if err := repositoriesPanel(s.repositoryRows(), state).Render(r.Context(), &panel); err != nil {
		http.Error(w, "cannot render the panel", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	panel.WriteTo(w)
}

type repositoryRow struct {
	Name     string
	Settings domain.Settings
}

func (s *server) repositoryRows() []repositoryRow {
	facts := s.journal.Facts()
	var rows []repositoryRow
	for _, name := range domain.ConnectedRepositories(facts) {
		rows = append(rows, repositoryRow{Name: name, Settings: domain.RepositorySettings(facts, name)})
	}
	return rows
}

func disconnectPath(fullName string) string {
	return repositoryPath(fullName) + "/disconnect"
}

func settingsPath(fullName string) string {
	return repositoryPath(fullName) + "/settings"
}

func sweepPath(fullName string) string {
	return repositoryPath(fullName) + "/sweep"
}

func runPath(fullName string) string {
	return repositoryPath(fullName) + "/run"
}

func repositoryPath(fullName string) string {
	owner, name, _ := strings.Cut(fullName, "/")
	return "/repositories/" + url.PathEscape(owner) + "/" + url.PathEscape(name)
}

// repositoryOptions suggests the repositories the app reaches and that are not connected yet.
func (s *server) repositoryOptions(w http.ResponseWriter, r *http.Request) {
	names, err := s.client().InstalledRepositories(r.Context())
	if err != nil {
		log.Printf("cannot list the repositories of the app: %v", err)
	}
	connected := domain.ConnectedRepositories(s.journal.Facts())
	names = slices.DeleteFunc(names, func(name string) bool {
		return slices.ContainsFunc(connected, func(c string) bool { return strings.EqualFold(c, name) })
	})
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = repositoryOptions(names).Render(r.Context(), w)
}
