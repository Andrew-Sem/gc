package extensions

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"

	"github.com/Andrew-Sem/gc/framework/spec"
	"github.com/Andrew-Sem/gc/internal/web"
	"github.com/Andrew-Sem/gc/specs/contract"
)

const (
	fakeSetupCode = "K7QX-M2PA"
	fakeAppSlug   = "gc-spec"
	// fakeState is what every unguessable value is in a scenario, so a scenario can come back
	// from GitHub with the state of its start.
	fakeState = "0123456789abcdef0123456789abcdef"
)

// memoryVault is the secret store of a scenario.
type memoryVault struct {
	mu     sync.Mutex
	values map[string]string
}

func (v *memoryVault) Secret(name string) string {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.values[name]
}

func (v *memoryVault) SetSecrets(values map[string]string) {
	v.mu.Lock()
	defer v.mu.Unlock()
	for name, value := range values {
		if value == "" {
			delete(v.values, name)
		} else {
			v.values[name] = value
		}
	}
}

func (v *memoryVault) snapshot() map[string]string {
	v.mu.Lock()
	defer v.mu.Unlock()
	return maps.Clone(v.values)
}

var fakeAppKeyPEM = sync.OnceValue(func() string {
	return string(pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(fakeAppKey())}))
})

// The operator's password is hashed with one round: the specs check every request, and the
// rounds are part of the hash, so gc reads it like any other.
var fakePasswordHash = sync.OnceValue(func() string {
	return web.HashPassword(fakeAdminPassword, 1)
})

// setUpSecrets are the secrets of an instance whose setup is done.
func setUpSecrets() map[string]string {
	return map[string]string{
		contract.SecretAdminUser:     fakeAdminUser,
		contract.SecretAdminPassword: fakePasswordHash(),
		contract.SecretAppID:         fakeAppID,
		contract.SecretAppSlug:       fakeAppSlug,
		contract.SecretAppKey:        fakeAppKeyPEM(),
		contract.SecretWebhook:       fakeWebhookSecret,
		contract.SecretAppInstalled:  "yes",
		contract.SecretOpenAIKey:     fakeOpenAIKey,
	}
}

func newSetUpVault() *memoryVault {
	return &memoryVault{values: setUpSecrets()}
}

var (
	loginSecrets  = []string{contract.SecretAdminUser, contract.SecretAdminPassword}
	appSecrets    = []string{contract.SecretAppID, contract.SecretAppSlug, contract.SecretAppKey, contract.SecretWebhook, contract.SecretAppInstalled}
	openAISecrets = []string{contract.SecretOpenAIKey}
)

func without(values map[string]string, names ...[]string) map[string]string {
	values = maps.Clone(values)
	for _, group := range names {
		for _, name := range group {
			delete(values, name)
		}
	}
	return values
}

type setupProblem string

func (p setupProblem) String() string {
	return string(p)
}

// SetupCode is the setup code of a scenario that starts with nothing set up.
func SetupCode() string {
	return fakeSetupCode
}

// SetupState is the state of every GitHub App start in a scenario.
func SetupState() string {
	return fakeState
}

// LoginSaved checks that the vault holds the login, with the password kept only as a hash.
func (s *Scenario) LoginSaved(user, password string) func() spec.Problem {
	return func() spec.Problem {
		saved := s.vault.snapshot()
		hash := saved[contract.SecretAdminPassword]
		if saved[contract.SecretAdminUser] != user || hash == password || !web.PasswordMatches(password, hash) {
			return setupProblem(fmt.Sprintf("expected the login %q with a hash of its password, got the user %q", user, saved[contract.SecretAdminUser]))
		}
		return nil
	}
}

// NothingSaved checks that the vault holds what it held before the scenario's action.
func (s *Scenario) NothingSaved() func() spec.Problem {
	before := s.vault.snapshot()
	return func() spec.Problem {
		if after := s.vault.snapshot(); !maps.Equal(before, after) {
			return setupProblem(fmt.Sprintf("expected no secret saved, the vault changed from %d to %d secrets", len(before), len(after)))
		}
		return nil
	}
}

// CreatedAppSaved checks that the vault holds the app GitHub created for the manifest.
func (s *Scenario) CreatedAppSaved() func() spec.Problem {
	return func() spec.Problem {
		saved := s.vault.snapshot()
		if saved[contract.SecretAppID] != CreatedAppID || saved[contract.SecretAppSlug] != CreatedAppSlug ||
			saved[contract.SecretAppKey] != fakeAppKeyPEM() || saved[contract.SecretWebhook] != createdAppWebhook {
			return setupProblem(fmt.Sprintf("expected the created app %s %q saved, got %q %q", CreatedAppID, CreatedAppSlug, saved[contract.SecretAppID], saved[contract.SecretAppSlug]))
		}
		return nil
	}
}

// AppInstalledSaved checks whether gc keeps the app as installed.
func (s *Scenario) AppInstalledSaved(installed bool) func() spec.Problem {
	return func() spec.Problem {
		if got := s.vault.Secret(contract.SecretAppInstalled) != ""; got != installed {
			return setupProblem(fmt.Sprintf("expected the app kept as installed: %v, got %v", installed, got))
		}
		return nil
	}
}

func (s *Scenario) OpenAIKeySaved(key string) func() spec.Problem {
	return func() spec.Problem {
		if got := s.vault.Secret(contract.SecretOpenAIKey); got != key {
			return setupProblem(fmt.Sprintf("expected the OpenAI key %q saved, got %q", key, got))
		}
		return nil
	}
}

func (s *Scenario) GitHubAskedForApps(codes ...string) func() spec.Problem {
	return func() spec.Problem {
		if got := s.github.manifestsSoFar(); !slices.Equal(got, codes) {
			return setupProblem(fmt.Sprintf("expected GitHub asked to create the apps of %q, got %q", codes, got))
		}
		return nil
	}
}

func (s *Scenario) GivenGitHubRefusesApp(status int) *Scenario {
	s.github.given(func(g *fakeGitHub) { g.manifestStatus = status })
	return s
}

const (
	ExistingAppID   = fakeAppID
	ExistingAppSlug = fakeAppSlug
)

var otherAppKeyPEM = sync.OnceValue(func() string {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		panic(err)
	}
	return string(pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)}))
})

func ExistingAppKeyPEM() string {
	return strings.TrimSpace(fakeAppKeyPEM())
}

func OtherAppKeyPEM() string {
	return otherAppKeyPEM()
}

func (s *Scenario) ExistingAppSaved(id, slug, key, webhook string) func() spec.Problem {
	return func() spec.Problem {
		saved := s.vault.snapshot()
		if saved[contract.SecretAppID] != id || saved[contract.SecretAppSlug] != slug ||
			saved[contract.SecretAppKey] != key || saved[contract.SecretWebhook] != webhook {
			return setupProblem(fmt.Sprintf("expected the existing app %s %q saved, got %q %q", id, slug, saved[contract.SecretAppID], saved[contract.SecretAppSlug]))
		}
		return nil
	}
}

func (s *Scenario) GivenGitHubOmitsAppSlug() *Scenario {
	s.github.given(func(g *fakeGitHub) { g.appWithoutSlug = true })
	return s
}

func (s *Scenario) GivenGitHubCreatesPartialApp() *Scenario {
	s.github.given(func(g *fakeGitHub) { g.manifestPartial = true })
	return s
}
