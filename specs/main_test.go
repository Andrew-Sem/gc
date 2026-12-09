package specs

import (
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/Andrew-Sem/gc/specs/extensions"
)

func TestMain(m *testing.M) {
	extensions.RunAsGCIfAsked()
	extensions.RunAsFakeAgentIfAsked()
	preferRealGit()
	code := m.Run()
	extensions.RemoveFakeAgent()
	os.Exit(code)
}

// The specs start git thousands of times. On macOS /usr/bin/git is an Xcode shim that looks up
// the real git on every call and triples its start-up time; git's exec path holds the real one.
func preferRealGit() {
	out, err := exec.Command("git", "--exec-path").Output()
	if err != nil {
		return
	}
	os.Setenv("PATH", strings.TrimSpace(string(out))+string(os.PathListSeparator)+os.Getenv("PATH"))
}
