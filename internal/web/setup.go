package web

import (
	"bytes"
	"cmp"
	"context"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Andrew-Sem/gc/internal/domain"
	"github.com/Andrew-Sem/gc/internal/github"
	"github.com/Andrew-Sem/gc/specs/contract"
)

const (
	minPasswordLength = 12
	passwordRounds    = 300_000
	setupAlphabet     = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"
)

// NewSetupCode makes the code gc prints at start while no login is saved.
func NewSetupCode() string {
	code := make([]byte, 8)
	for i := range code {
		code[i] = setupAlphabet[randomIndex(len(setupAlphabet))]
	}
	return string(code[:4]) + "-" + string(code[4:])
}

func randomIndex(n int) int {
	var b [1]byte
	for {
		rand.Read(b[:])
		if int(b[0]) < 256-256%n {
			return int(b[0]) % n
		}
	}
}

func sameSetupCode(given, want string) bool {
	clean := func(code string) string {
		return strings.NewReplacer(" ", "", "-", "").Replace(strings.ToUpper(strings.TrimSpace(code)))
	}
	return want != "" && subtle.ConstantTimeCompare([]byte(clean(given)), []byte(clean(want))) == 1
}

// HashPassword keeps a password as a salted PBKDF2-SHA256 hash; the rounds are part of the hash.
func HashPassword(password string, rounds int) string {
	salt := make([]byte, 16)
	rand.Read(salt)
	key, err := pbkdf2.Key(sha256.New, password, salt, rounds, 32)
	if err != nil {
		panic(err)
	}
	return fmt.Sprintf("pbkdf2-sha256$%d$%s$%s", rounds, base64.RawStdEncoding.EncodeToString(salt), base64.RawStdEncoding.EncodeToString(key))
}

func PasswordMatches(password, hash string) bool {
	parts := strings.Split(hash, "$")
	if len(parts) != 4 || parts[0] != "pbkdf2-sha256" {
		return false
	}
	rounds, err := strconv.Atoi(parts[1])
	if err != nil || rounds < 1 {
		return false
	}
	salt, err1 := base64.RawStdEncoding.DecodeString(parts[2])
	want, err2 := base64.RawStdEncoding.DecodeString(parts[3])
	if err1 != nil || err2 != nil {
		return false
	}
	got, err := pbkdf2.Key(sha256.New, password, salt, rounds, len(want))
	return err == nil && subtle.ConstantTimeCompare(got, want) == 1
}

// logins remembers the Authorization headers that already proved the password, so a page with
// many htmx requests pays for the slow hash once.
type logins struct {
	mu     sync.Mutex
	proven map[[32]byte]bool
}

func (l *logins) check(user, password, savedUser, savedHash string) bool {
	id := sha256.Sum256([]byte(user + "\x00" + password + "\x00" + savedUser + "\x00" + savedHash))
	l.mu.Lock()
	known := l.proven[id]
	l.mu.Unlock()
	if known {
		return true
	}
	userMatches := subtle.ConstantTimeCompare([]byte(user), []byte(savedUser)) == 1
	if !PasswordMatches(password, savedHash) || !userMatches {
		return false
	}
	l.mu.Lock()
	if l.proven == nil || len(l.proven) > 64 {
		l.proven = map[[32]byte]bool{}
	}
	l.proven[id] = true
	l.mu.Unlock()
	return true
}

// setupStatus says which setup steps are done, read from the vault at each request.
type setupStatus struct {
	login, app, installed, openAI bool
	user, slug                    string
}

func statusOf(vault contract.Vault) setupStatus {
	return setupStatus{
		login:     vault.Secret(contract.SecretAdminUser) != "",
		app:       vault.Secret(contract.SecretAppID) != "" && vault.Secret(contract.SecretAppKey) != "",
		installed: vault.Secret(contract.SecretAppInstalled) != "",
		openAI:    vault.Secret(contract.SecretOpenAIKey) != "",
		user:      vault.Secret(contract.SecretAdminUser),
		slug:      vault.Secret(contract.SecretAppSlug),
	}
}

// SetupDone says the login, the GitHub App, and the OpenAI key are all saved.
func SetupDone(vault contract.Vault) bool {
	return statusOf(vault).done()
}

// done says the login, the GitHub App and its installation, and the OpenAI key are all saved.
func (s setupStatus) done() bool {
	return s.login && s.gitHub() && s.openAI
}

// gitHub says the GitHub step is done: the app exists and is installed.
func (s setupStatus) gitHub() bool {
	return s.app && s.installed
}

// current is the first step that is not done, or "" once setup is done.
func (s setupStatus) current() string {
	switch {
	case !s.login:
		return "login"
	case !s.gitHub():
		return "github"
	case !s.openAI:
		return "openai"
	}
	return ""
}

// setupDoneURL is where the save that finishes setup leads: the repositories, saying setup is done.
const setupDoneURL = "/repositories?setup=done"

// redirectAfterSave sends the operator on with setup, or to the repositories once the save
// finished it.
func (s *server) redirectAfterSave(w http.ResponseWriter, r *http.Request, before setupStatus) {
	if !before.done() && statusOf(s.deps.Vault).done() {
		http.Redirect(w, r, setupDoneURL, http.StatusSeeOther)
		return
	}
	http.Redirect(w, r, "/setup", http.StatusSeeOther)
}

var parsedKeys sync.Map

// appGitHub is the GitHub of deps with the app's ID and key from the vault, when they are saved.
func appGitHub(deps contract.Dependencies) contract.GitHub {
	config := deps.GitHub
	if deps.Vault == nil {
		return config
	}
	text := deps.Vault.Secret(contract.SecretAppKey)
	config.AppID = deps.Vault.Secret(contract.SecretAppID)
	if key, ok := parsedKeys.Load(text); ok {
		config.PrivateKey = key.(*rsa.PrivateKey)
	} else if key, err := github.ParsePrivateKey(text); err == nil {
		parsedKeys.Store(text, key)
		config.PrivateKey = key
	}
	return config
}

func (s *server) client() *github.Client {
	return github.New(appGitHub(s.deps))
}

func (s *server) newToken() string {
	if s.deps.NewToken != nil {
		return s.deps.NewToken()
	}
	token := make([]byte, 16)
	rand.Read(token)
	return hex.EncodeToString(token)
}

type setupForm struct {
	status       setupStatus
	firstStart   bool
	problem      string
	invalidField string
	user         string
	publicURL    string
	organization string
	appID        string
	gitHubURL    string
	open         string
	// openAIBaseURL is what the base URL field of the OpenAI step holds.
	openAIBaseURL string
	// code is the setup code once the operator proved it, so the login form can follow it.
	code string
}

// openStep is the step the wizard shows: the current one, unless the operator went back to a
// step that is done.
func (f setupForm) openStep() string {
	if f.open != "" {
		return f.open
	}
	return f.status.current()
}

// codeChars is the setup code without its dash, as the code cells hold it.
func codeChars(code string) string {
	return strings.ReplaceAll(code, "-", "")
}

var setupSteps = []struct{ name, title string }{
	{"login", "Login"},
	{"github", "GitHub App"},
	{"openai", "OpenAI key"},
}

// state is how the progress bar shows a step: done, current, or still to do.
func (s setupStatus) state(step string) string {
	done := map[string]bool{"login": s.login, "github": s.gitHub(), "openai": s.openAI}
	switch {
	case done[step]:
		return "done"
	case s.current() == step:
		return "current"
	}
	return "todo"
}

func (f setupForm) local() bool {
	return isLocal(f.publicURL)
}

func (f setupForm) installURL() string {
	return f.gitHubURL + "/apps/" + url.PathEscape(f.status.slug) + "/installations/new"
}

func (s *server) setupPage(w http.ResponseWriter, r *http.Request) {
	if s.noticeInstallation(r.Context(), statusOf(s.deps.Vault)) && statusOf(s.deps.Vault).done() {
		http.Redirect(w, r, setupDoneURL, http.StatusSeeOther)
		return
	}
	if statusOf(s.deps.Vault).done() {
		http.Redirect(w, r, "/repositories", http.StatusSeeOther)
		return
	}
	form := s.setupForm(r)
	if step := r.URL.Query().Get("step"); step != "login" && form.status.state(step) == "done" {
		form.open = step
	}
	s.renderSetup(w, r, http.StatusOK, form)
}

func (s *server) setupForm(r *http.Request) setupForm {
	status := statusOf(s.deps.Vault)
	return setupForm{status: status, firstStart: !status.login, publicURL: browserAddress(r), gitHubURL: s.gitHubURL(), openAIBaseURL: domain.OpenAIBaseURL(s.journal.Facts())}
}

func (s *server) gitHubURL() string {
	if s.deps.GitHubURL == "" {
		return "https://github.com"
	}
	return strings.TrimSuffix(s.deps.GitHubURL, "/")
}

func browserAddress(r *http.Request) string {
	scheme := "http"
	if proto := r.Header.Get("X-Forwarded-Proto"); proto == "http" || proto == "https" {
		scheme = proto
	}
	return scheme + "://" + r.Host
}

func (s *server) renderSetup(w http.ResponseWriter, r *http.Request, status int, form setupForm) {
	var page bytes.Buffer
	if err := setupView(form).Render(r.Context(), &page); err != nil {
		http.Error(w, "cannot render the page", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	page.WriteTo(w)
}

func (s *server) loginAlreadySaved(w http.ResponseWriter, r *http.Request, form setupForm) bool {
	if !form.status.login {
		return false
	}
	if !s.signedIn(r, form.status) {
		refuse(w, r)
		return true
	}
	form.problem = "The login is already saved"
	s.renderSetup(w, r, http.StatusConflict, form)
	return true
}

// checkCode is the first half of the login step: a right setup code unlocks the login fields.
func (s *server) checkCode(w http.ResponseWriter, r *http.Request) {
	form := s.setupForm(r)
	if s.loginAlreadySaved(w, r, form) {
		return
	}
	if !sameSetupCode(r.FormValue("code"), s.deps.SetupCode) {
		form.problem = "The setup code does not match. Find it in gc's output."
		s.renderSetup(w, r, http.StatusForbidden, form)
		return
	}
	form.code = s.deps.SetupCode
	s.renderSetup(w, r, http.StatusOK, form)
}

func (s *server) saveLogin(w http.ResponseWriter, r *http.Request) {
	form := s.setupForm(r)
	if s.loginAlreadySaved(w, r, form) {
		return
	}
	user, password := strings.TrimSpace(r.FormValue("user")), r.FormValue("password")
	if !sameSetupCode(r.FormValue("code"), s.deps.SetupCode) {
		form.problem = "The setup code does not match. Find it in gc's output."
		s.renderSetup(w, r, http.StatusForbidden, form)
		return
	}
	form.user, form.code = user, s.deps.SetupCode
	if user == "" || len([]rune(password)) < minPasswordLength {
		form.problem = "Enter a user and a password of at least 12 characters"
		s.renderSetup(w, r, http.StatusUnprocessableEntity, form)
		return
	}
	if !s.saveFirstLogin(user, HashPassword(password, passwordRounds)) {
		refuse(w, r)
		return
	}
	s.deps.Journal.Append(contract.LoginSaved{At: time.Now().UTC()})
	startSession(w, r, user, s.deps.Vault)
	http.Redirect(w, r, "/setup", http.StatusSeeOther)
}

func (s *server) saveFirstLogin(user, hash string) bool {
	s.logins.mu.Lock()
	defer s.logins.mu.Unlock()
	if s.deps.Vault.Secret(contract.SecretAdminUser) != "" {
		return false
	}
	s.deps.Vault.SetSecrets(map[string]string{
		contract.SecretAdminUser:     user,
		contract.SecretAdminPassword: hash,
	})
	return true
}

var accountName = regexp.MustCompile(`^[A-Za-z0-9](?:-?[A-Za-z0-9]){0,38}$`)

func isLocal(address string) bool {
	parsed, err := url.Parse(address)
	if err != nil {
		return false
	}
	host := strings.ToLower(parsed.Hostname())
	if host == "localhost" || strings.HasSuffix(host, ".localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

type manifestPage struct {
	action   string
	manifest string
	status   setupStatus
}

func (s *server) startGitHubApp(w http.ResponseWriter, r *http.Request) {
	form := s.setupForm(r)
	form.open = "github"
	form.publicURL, form.organization = r.FormValue("public_url"), strings.TrimSpace(r.FormValue("organization"))
	address, valid := domain.NormalizeBaseURL(form.publicURL)
	if !valid || address == "" {
		form.invalidField = "public_url"
		form.problem = "Enter the address where GitHub reaches gc, such as https://gc.example.com"
		s.renderSetup(w, r, http.StatusUnprocessableEntity, form)
		return
	}
	if form.organization != "" && !accountName.MatchString(form.organization) {
		form.invalidField = "organization"
		form.problem = "Enter the organization as it appears in its GitHub address"
		s.renderSetup(w, r, http.StatusUnprocessableEntity, form)
		return
	}
	action := s.gitHubURL() + "/settings/apps/new"
	if form.organization != "" {
		action = s.gitHubURL() + "/organizations/" + url.PathEscape(form.organization) + "/settings/apps/new"
	}
	state := s.newToken()
	s.manifestMu.Lock()
	s.manifestState = state
	s.manifestMu.Unlock()
	page := manifestPage{action: action + "?state=" + url.QueryEscape(state), manifest: manifestFor(address), status: form.status}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := manifestView(page).Render(r.Context(), w); err != nil {
		http.Error(w, "cannot render the page", http.StatusInternalServerError)
	}
}

var appPermissions = []struct{ Name, Access, Why string }{
	{"contents", "write", "To push the branches the agent makes."},
	{"pull_requests", "write", "To open pull requests and merge them."},
	{"checks", "read", "To see whether the checks of a pull request passed."},
	{"administration", "read", "To read which checks branch protection requires."},
	{"metadata", "read", "GitHub gives it to every app."},
}

var appEvents = []struct{ Name, Why string }{
	{"pull_request", "So gc learns when its pull requests change."},
	{"check_run", "So gc learns when their checks finish."},
}

func manifestFor(address string) string {
	permissions := map[string]string{}
	for _, p := range appPermissions {
		permissions[p.Name] = p.Access
	}
	var events []string
	for _, e := range appEvents {
		events = append(events, e.Name)
	}
	manifest, err := json.Marshal(map[string]any{
		"url":                 address,
		"hook_attributes":     map[string]any{"url": address + "/webhooks/github"},
		"redirect_url":        address + "/setup/github/callback",
		"setup_url":           address + "/setup",
		"public":              false,
		"default_permissions": permissions,
		"default_events":      events,
	})
	if err != nil {
		panic(err)
	}
	return string(manifest)
}

func (s *server) finishGitHubApp(w http.ResponseWriter, r *http.Request) {
	s.manifestMu.Lock()
	want := s.manifestState
	given := r.URL.Query().Get("state")
	matches := want != "" && subtle.ConstantTimeCompare([]byte(given), []byte(want)) == 1
	if matches {
		s.manifestState = ""
	}
	s.manifestMu.Unlock()
	form := s.setupForm(r)
	form.open = "github"
	if !matches {
		form.problem = "This link is not from the latest GitHub App setup. Start again."
		s.renderSetup(w, r, http.StatusBadRequest, form)
		return
	}
	app, err := github.New(s.deps.GitHub).ConvertManifest(r.Context(), r.URL.Query().Get("code"))
	if err != nil {
		log.Printf("cannot create the GitHub App: %v", err)
		form.problem = "GitHub did not create the app. Start again."
		s.renderSetup(w, r, http.StatusBadGateway, form)
		return
	}
	s.deps.Vault.SetSecrets(map[string]string{
		contract.SecretAppID:   app.ID,
		contract.SecretAppSlug: app.Slug,
		contract.SecretAppKey:  app.PrivateKey,
		contract.SecretWebhook: app.WebhookSecret,
		// A new app is not installed anywhere yet.
		contract.SecretAppInstalled: "",
	})
	s.deps.Journal.Append(contract.GitHubAppCreated{AppID: app.ID, Slug: app.Slug, At: time.Now().UTC()})
	s.redirectAfterSave(w, r, form.status)
}

var numericAppID = regexp.MustCompile(`^[0-9]+$`)

func (s *server) connectExistingGitHubApp(w http.ResponseWriter, r *http.Request) {
	rawAppID := r.FormValue("app_id")
	refuse := func(status int, field, problem string) {
		form := s.setupForm(r)
		form.open = "github"
		form.appID = rawAppID
		form.invalidField = field
		form.problem = problem
		s.renderSetup(w, r, status, form)
	}
	appID := strings.TrimSpace(rawAppID)
	if !numericAppID.MatchString(appID) {
		refuse(http.StatusUnprocessableEntity, "app_id", "Enter the numeric App ID from the GitHub App's settings")
		return
	}
	privateKeyPEM := strings.TrimSpace(r.FormValue("private_key"))
	key, err := github.ParsePrivateKey(privateKeyPEM)
	if err != nil {
		refuse(http.StatusUnprocessableEntity, "private_key", "Enter a valid RSA private key in PEM format")
		return
	}
	webhookSecret := strings.TrimSpace(r.FormValue("webhook_secret"))
	if webhookSecret == "" {
		refuse(http.StatusUnprocessableEntity, "webhook_secret", "Enter the webhook secret configured on the GitHub App")
		return
	}
	config := s.deps.GitHub
	config.AppID = appID
	config.PrivateKey = key
	slug, err := github.New(config).AppSlug(r.Context())
	if err != nil {
		if errors.Is(err, github.ErrTokenRejected) {
			refuse(http.StatusUnprocessableEntity, "", "GitHub did not accept this App ID and private key. Check both and try again.")
			return
		}
		log.Printf("cannot check the GitHub App %s: %v", appID, err)
		refuse(http.StatusBadGateway, "", "Cannot reach GitHub to check the app. Try again.")
		return
	}
	before := statusOf(s.deps.Vault)
	s.deps.Vault.SetSecrets(map[string]string{
		contract.SecretAppID:        appID,
		contract.SecretAppSlug:      slug,
		contract.SecretAppKey:       privateKeyPEM,
		contract.SecretWebhook:      webhookSecret,
		contract.SecretAppInstalled: "",
	})
	s.deps.Journal.Append(contract.GitHubAppCreated{AppID: appID, Slug: slug, At: time.Now().UTC()})
	s.redirectAfterSave(w, r, before)
}

func (s *server) saveOpenAIKey(w http.ResponseWriter, r *http.Request) {
	refuse := func(status int, field, problem string) {
		form := s.setupForm(r)
		form.open = "openai"
		form.invalidField = field
		form.problem = problem
		if _, sent := r.PostForm["openai_base_url"]; sent {
			form.openAIBaseURL = r.PostFormValue("openai_base_url")
		}
		s.renderSetup(w, r, status, form)
	}
	key := strings.TrimSpace(r.FormValue("openai_api_key"))
	if key == "" {
		refuse(http.StatusUnprocessableEntity, "openai_api_key", "Enter the OpenAI key")
		return
	}
	current := domain.InstanceSettingsOf(s.journal.Facts())
	base := current.OpenAIBaseURL
	if _, sent := r.PostForm["openai_base_url"]; sent {
		normalized, valid := domain.NormalizeBaseURL(r.PostFormValue("openai_base_url"))
		if !valid {
			refuse(http.StatusUnprocessableEntity, "openai_base_url", "Enter an absolute http or https URL without credentials, query, or fragment")
			return
		}
		base = normalized
	}
	if problem, status := s.checkOpenAIKey(r.Context(), key, base); problem != "" {
		field := ""
		if status == http.StatusUnprocessableEntity {
			field = "openai_api_key"
		}
		refuse(status, field, problem)
		return
	}
	before := statusOf(s.deps.Vault)
	now := time.Now().UTC()
	if base != current.OpenAIBaseURL {
		s.deps.Journal.Append(contract.SettingsChanged{
			OpenAIBaseURL: base,
			Model:         current.Model,
			Reasoning:     current.Reasoning,
			At:            now,
		})
	}
	s.deps.Vault.SetSecrets(map[string]string{contract.SecretOpenAIKey: key})
	s.deps.Journal.Append(contract.OpenAIKeySaved{At: now})
	s.redirectAfterSave(w, r, before)
}

// checkOpenAIKey asks base, or OpenAI when base is empty, to list models with the key, so a typo
// shows up in setup rather than at the first run.
func (s *server) checkOpenAIKey(ctx context.Context, key, base string) (problem string, status int) {
	name := base
	if base == "" {
		name = "OpenAI"
		base = cmp.Or(s.deps.OpenAI.APIURL, "https://api.openai.com/v1")
	}
	unreachable := "Cannot reach " + name + " to check the key. Try again."
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimSuffix(base, "/")+"/models", nil)
	if err != nil {
		return unreachable, http.StatusBadGateway
	}
	req.Header.Set("Authorization", "Bearer "+key)
	client := http.Client{
		Transport:     s.deps.OpenAI.Transport,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	resp, err := client.Do(req)
	if err != nil {
		log.Printf("cannot check the OpenAI key at %s: %v", base, errors.Unwrap(err))
		return unreachable, http.StatusBadGateway
	}
	resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden:
		return name + " did not accept this key. Check that you copied all of it.", http.StatusUnprocessableEntity
	case resp.StatusCode < 200 || resp.StatusCode >= 300:
		log.Printf("cannot check the OpenAI key at %s: %s", base, resp.Status)
		return unreachable, http.StatusBadGateway
	}
	return "", 0
}

// noticeInstallation asks GitHub whether the app got installed, while setup waits for that, and
// records it. GitHub brings the operator back to the setup page after an installation.
func (s *server) noticeInstallation(ctx context.Context, status setupStatus) bool {
	if !status.app || status.installed {
		return false
	}
	installed, err := s.client().Installed(ctx)
	if err != nil {
		log.Printf("cannot ask GitHub whether the app is installed: %v", err)
	}
	if !installed {
		return false
	}
	s.deps.Vault.SetSecrets(map[string]string{contract.SecretAppInstalled: "yes"})
	s.deps.Journal.Append(contract.GitHubAppInstalled{At: time.Now().UTC()})
	return true
}
