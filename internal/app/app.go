// Package app is the whole gc process: it reads where to listen and where the journal is, opens
// the journal and its secrets, and serves until it is interrupted. Everything else is set up in
// the browser.
package app

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"os"
	"os/signal"
	"syscall"

	"github.com/Andrew-Sem/gc/internal/agent"
	"github.com/Andrew-Sem/gc/internal/store"
	"github.com/Andrew-Sem/gc/internal/web"
	"github.com/Andrew-Sem/gc/specs/contract"
)

// formerVariables were read by earlier versions; their values now live in setup.
var formerVariables = []string{
	"GITHUB_APP_ID", "GITHUB_APP_PRIVATE_KEY_FILE", "GC_WEBHOOK_SECRET", "OPENAI_API_KEY",
	"OPENAI_BASE_URL", "GC_ADMIN_USER", "GC_ADMIN_PASSWORD",
}

func Main() {
	addr := os.Getenv("GC_ADDR")
	if addr == "" {
		fail("GC_ADDR is not set")
	}
	path := os.Getenv("GC_DB")
	if path == "" {
		fail("GC_DB is not set")
	}
	for _, name := range formerVariables {
		if _, set := os.LookupEnv(name); set {
			log.Printf("%s is no longer read: set it up at /setup", name)
		}
	}
	listener, err := net.Listen("tcp", addr)
	if err != nil {
		fail(fmt.Sprintf("cannot listen on %s: %v", addr, err))
	}
	journal, err := store.Open(path, func(err error) {
		fail(fmt.Sprintf("cannot write to the journal at %s: %v", path, err))
	})
	if errors.Is(err, store.ErrUnreadable) {
		fail(fmt.Sprintf("cannot read the journal at %s: %v", path, err))
	}
	if err != nil {
		fail(fmt.Sprintf("cannot open the journal at %s: %v", path, err))
	}
	defer journal.Close()
	masterKey, err := store.MasterKey(path, os.Getenv("GC_MASTER_KEY"))
	if err != nil {
		fail(fmt.Sprintf("cannot read the master key at %s: %v", store.KeyFile(path), err))
	}
	if err := journal.UnlockSecrets(masterKey); err != nil {
		fail(fmt.Sprintf("cannot open the secrets in %s with this master key: %v", path, err))
	}
	github := contract.GitHub{APIURL: cmp.Or(os.Getenv("GITHUB_API_URL"), "https://api.github.com")}
	deps := contract.Dependencies{
		Journal:   journal,
		Vault:     journal,
		GitHub:    github,
		GitHubURL: cmp.Or(os.Getenv("GITHUB_URL"), "https://github.com"),
		Agent:     agent.Codex{Binary: "codex", Environ: os.Environ(), GitHub: github, Vault: journal},
		OpenAI:    contract.OpenAI{APIURL: cmp.Or(os.Getenv("OPENAI_API_URL"), "https://api.openai.com/v1")},
	}
	if journal.Secret(contract.SecretAdminUser) == "" {
		deps.SetupCode = web.NewSetupCode()
		log.Printf("Setup: open http://%s/setup and enter the code %s", addr, deps.SetupCode)
	} else if !web.SetupDone(journal) {
		log.Printf("Setup: open http://%s/setup to finish it", addr)
	} else {
		log.Printf("admin: http://%s/repositories", addr)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	err = web.Serve(ctx, listener, deps)
	if ctx.Err() == nil {
		log.Fatal(err)
	}
}

func fail(message string) {
	fmt.Fprintln(os.Stderr, message)
	os.Exit(1)
}
