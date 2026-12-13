package contract

import (
	"context"
	"crypto/rsa"
	"net/http"
)

type Journal interface {
	Append(...Fact)
	Facts() []Fact
	Subscribe() (<-chan struct{}, func())
}

type GitHub struct {
	APIURL     string
	AppID      string
	PrivateKey *rsa.PrivateKey
	Transport  http.RoundTripper
}

type AgentChange struct {
	Branch      string
	Base        string
	Title       string
	Description string
}

type TokenUsage struct {
	Input  int
	Cached int
	Output int
}

type AgentResult struct {
	Change      *AgentChange
	Explanation string
	Tokens      TokenUsage
}

type AgentTask struct {
	Repository          string
	OpenAIBaseURL       string
	Model               string
	Reasoning           string
	ReportInDescription bool
}

type Agent interface {
	Work(ctx context.Context, task AgentTask) (AgentResult, error)
}

// Vault holds the secrets saved in setup. A secret that was never saved reads as empty.
type Vault interface {
	Secret(name string) string
	SetSecrets(values map[string]string)
}

// The names of the secrets in a Vault.
const (
	SecretAdminUser     = "admin.user"
	SecretAdminPassword = "admin.password"
	// SecretSessions changes on a sign-out, which ends every session signed before it.
	SecretSessions = "admin.sessions"
	SecretAppID    = "github.app_id"
	SecretAppSlug  = "github.app_slug"
	SecretAppKey   = "github.app_key"
	SecretWebhook  = "github.webhook_secret"
	// SecretAppInstalled is set once GitHub shows the app installed on an account.
	SecretAppInstalled = "github.app_installed"
	SecretOpenAIKey    = "openai.api_key"
)

// OpenAI is where gc checks an OpenAI key, unless the instance settings name another address.
type OpenAI struct {
	APIURL    string
	Transport http.RoundTripper
}

type Dependencies struct {
	Journal Journal
	Vault   Vault
	// GitHub is where the API is and how to reach it; the app's ID and key come from the Vault.
	GitHub GitHub
	// GitHubURL is the GitHub site, where the operator creates and installs the app.
	GitHubURL string
	Agent     Agent
	OpenAI    OpenAI
	// SetupCode proves the first login is saved by whoever started gc. Empty once a login is saved.
	SetupCode string
	// NewToken makes an unguessable value; nil means crypto/rand.
	NewToken func() string
}
