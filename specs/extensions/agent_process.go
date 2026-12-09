package extensions

import (
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
)

// The fake agent for runs on real git is the spec binary itself, started through a link named
// fakeAgentName: it is already checked by macOS, starts in milliseconds, and writes its records
// without a dozen shell commands. What differs between scenarios lives in the scenario's folder,
// which the agent gets as HOME; the scenario's own commands run in sh in place of the agent, so
// the agent's process id stays the same.
const fakeAgentName = "fake-agent"

var sharedAgent struct {
	once sync.Once
	dir  string
	path string
	err  error
}

func fakeAgentBinary() (string, error) {
	sharedAgent.once.Do(func() {
		var self string
		if self, sharedAgent.err = os.Executable(); sharedAgent.err != nil {
			return
		}
		if sharedAgent.dir, sharedAgent.err = os.MkdirTemp("", "gc-spec-agent-"); sharedAgent.err != nil {
			return
		}
		sharedAgent.path = filepath.Join(sharedAgent.dir, fakeAgentName)
		sharedAgent.err = os.Symlink(self, sharedAgent.path)
	})
	return sharedAgent.path, sharedAgent.err
}

func RemoveFakeAgent() {
	removeBuiltRemotes()
	if sharedAgent.dir != "" {
		os.RemoveAll(sharedAgent.dir)
	}
}

// RunAsFakeAgentIfAsked turns the spec binary into the fake agent when it was started as one.
func RunAsFakeAgentIfAsked() {
	if filepath.Base(os.Args[0]) != fakeAgentName {
		return
	}
	os.Exit(fakeAgentMain(os.Args[1:]))
}

func fakeAgentMain(args []string) int {
	home := os.Getenv("HOME")
	records := filepath.Join(home, "records")
	write := func(name, content string) {
		os.WriteFile(filepath.Join(records, name), []byte(content), 0o600)
	}
	write("pid", strconv.Itoa(os.Getpid())+"\n")
	var recorded strings.Builder
	for _, arg := range args {
		recorded.WriteString(arg + "\x00")
	}
	write("args", recorded.String())
	answer, schema := "", ""
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "-o", "--output-last-message":
			if i+1 < len(args) {
				answer = args[i+1]
				i++
			}
		case "--output-schema":
			if i+1 < len(args) {
				schema = args[i+1]
				i++
			}
		}
	}
	if answer == "" {
		return 64
	}
	content, err := os.ReadFile(schema)
	if err != nil {
		return 65
	}
	write("schema", string(content))
	write("env", strings.Join(os.Environ(), "\n")+"\n")
	dir, _ := os.Getwd()
	dir, _ = filepath.EvalSymlinks(dir)
	write("cwd", dir+"\n")
	write("home", os.Getenv("CODEX_HOME"))
	write("tmp", os.Getenv("TMPDIR"))
	if info, err := os.Stat(os.Getenv("TMPDIR")); err == nil && info.IsDir() {
		write("tmp-exists", "yes\n")
	}
	if entries, err := os.ReadDir(os.Getenv("CODEX_HOME")); err == nil {
		write("home-entries", strconv.Itoa(len(entries))+"\n")
	}
	if out, err := exec.Command("git", "rev-list", "--count", "HEAD").Output(); err == nil {
		write("commits", string(out))
	}
	if out, err := exec.Command("git", "rev-parse", "--abbrev-ref", "HEAD", "--show-toplevel").Output(); err == nil {
		branch, top, _ := strings.Cut(strings.TrimSpace(string(out)), "\n")
		write("branch", branch+"\n")
		if _, err := os.Stat("commit-1.txt"); err == nil && top == dir {
			write("in-working-copy", "yes\n")
		}
	}
	if err := copyTree(".", filepath.Join(records, "copy")); err != nil {
		return 66
	}
	script := filepath.Join(home, "scenario.sh")
	if body, err := os.ReadFile(script); err != nil || strings.TrimSpace(string(body)) == "" {
		return 0
	}
	sh, err := exec.LookPath("sh")
	if err != nil {
		return 67
	}
	env := append(os.Environ(), "answer="+answer, "schema="+schema, "records="+records)
	syscall.Exec(sh, []string{"sh", script}, env)
	return 68
}

// copyTree copies like cp -R: links stay links.
func copyTree(from, to string) error {
	return filepath.WalkDir(from, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		relative, _ := filepath.Rel(from, path)
		target := filepath.Join(to, relative)
		info, err := entry.Info()
		if err != nil {
			return err
		}
		switch {
		case entry.Type()&fs.ModeSymlink != 0:
			link, err := os.Readlink(path)
			if err != nil {
				return err
			}
			return os.Symlink(link, target)
		case entry.IsDir():
			return os.MkdirAll(target, info.Mode().Perm()|0o700)
		default:
			content, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			return os.WriteFile(target, content, info.Mode().Perm())
		}
	})
}
