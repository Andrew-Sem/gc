package specs

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Andrew-Sem/gc/specs/extensions"
)

func TestMain(m *testing.M) {
	extensions.RunAsGCIfAsked()
	extensions.RunAsFakeAgentIfAsked()
	root, err := os.MkdirTemp("", "gc-spec-")
	if err != nil {
		panic(err)
	}
	if err := os.Setenv("TMPDIR", root); err != nil {
		panic(err)
	}
	preferRealGit()
	code := m.Run()
	filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if entry != nil && entry.IsDir() {
			os.Chmod(path, 0o700)
		}
		return nil
	})
	if err := os.RemoveAll(root); err != nil {
		panic(err)
	}
	os.Exit(code)
}

// Skip the Xcode shim on macOS: git’s exec path holds the real binary.
func preferRealGit() {
	out, err := exec.Command("git", "--exec-path").Output()
	if err != nil {
		return
	}
	os.Setenv("PATH", strings.TrimSpace(string(out))+string(os.PathListSeparator)+os.Getenv("PATH"))
}
