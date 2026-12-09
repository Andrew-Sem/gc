package extensions

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/Andrew-Sem/gc/internal/agent"
)

// A fake run keeps git, the Codex binary, and GitHub inside the test process, so the scenario
// runs on virtual time and starts no programs. Git is a small model of the commands gc uses,
// working on real folders; scenarios about git itself run on real git instead.

const fakeGitHubAddress = "https://github.fake"

type fakeFile struct {
	content string
	link    bool
	exec    bool
}

type fakeTree map[string]fakeFile

type fakeCommit struct {
	parent    *fakeCommit
	tree      fakeTree
	author    string
	committer string
}

type fakeRemote struct {
	mu       sync.Mutex
	branches map[string]*fakeCommit
}

type fakeClone struct {
	head  *fakeCommit
	index fakeTree
}

type fakeWorld struct {
	run    *AgentRun
	remote *fakeRemote
	mu     sync.Mutex
	clones map[string]*fakeClone
}

func newFakeRemote(commits int, seed map[string]string) *fakeRemote {
	remote := &fakeRemote{branches: map[string]*fakeCommit{}}
	var head *fakeCommit
	tree := fakeTree{}
	for file, content := range seed {
		tree[file] = fakeFile{content: content}
	}
	for i := 1; i <= commits; i++ {
		tree = maps.Clone(tree)
		file := fmt.Sprintf("commit-%d.txt", i)
		tree[file] = fakeFile{content: file}
		head = &fakeCommit{parent: head, tree: tree, author: "spec <spec@example.test>", committer: "spec <spec@example.test>"}
	}
	if head != nil {
		remote.branches["main"] = head
	}
	return remote
}

func (w *fakeWorld) transport() http.RoundTripper {
	return handlerTransport{handler: w.run.githubHandler(func() string { return fakeGitHubAddress })}
}

type handlerTransport struct {
	handler http.Handler
}

func (t handlerTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	response := httptest.NewRecorder()
	done := make(chan struct{})
	go func() {
		defer close(done)
		t.handler.ServeHTTP(response, req)
	}()
	select {
	case <-req.Context().Done():
		return nil, req.Context().Err()
	case <-done:
		return response.Result(), nil
	}
}

func (w *fakeWorld) Run(ctx context.Context, dir string, env []string, args ...string) (string, string, error) {
	gitDir, workTree := filepath.Join(dir, ".git"), dir
	for len(args) > 0 && strings.HasPrefix(args[0], "-") {
		switch option := args[0]; {
		case option == "-c":
			args = args[2:]
			continue
		case strings.HasPrefix(option, "--git-dir="):
			gitDir = strings.TrimPrefix(option, "--git-dir=")
		case strings.HasPrefix(option, "--work-tree="):
			workTree = strings.TrimPrefix(option, "--work-tree=")
		default:
			return "", "fake git does not know the option " + option, errors.New("exit status 129")
		}
		args = args[1:]
	}
	if ctx.Err() != nil {
		return "", "", ctx.Err()
	}
	if len(args) == 0 {
		return "", "fake git needs a command", errors.New("exit status 1")
	}
	if args[0] == "clone" {
		return w.clone(env, args[1:])
	}
	clone, err := w.cloneAt(gitDir)
	if err != nil {
		return "", "fatal: not a git repository", errors.New("exit status 128")
	}
	switch strings.Join(args, " ") {
	case "rev-parse --abbrev-ref HEAD":
		return "main\n", "", nil
	case "rev-list --count HEAD":
		return "1\n", "", nil
	case "status --porcelain":
		tree, err := snapshot(workTree)
		if err != nil {
			return "", err.Error(), errors.New("exit status 128")
		}
		return strings.Join(changed(clone.head.tree, tree), "\n"), "", nil
	case "add --all":
		tree, err := snapshot(workTree)
		if err != nil {
			return "", err.Error(), errors.New("exit status 128")
		}
		clone.index = tree
		return "", "", nil
	case "diff --cached --name-only --no-renames -z HEAD":
		var out strings.Builder
		for _, file := range changed(clone.head.tree, clone.index) {
			out.WriteString(file + "\x00")
		}
		return out.String(), "", nil
	}
	switch {
	case len(args) == 4 && args[0] == "add" && args[1] == "--force" && args[2] == "--":
		tree, err := snapshot(workTree)
		if err != nil {
			return "", err.Error(), errors.New("exit status 128")
		}
		clone.index = maps.Clone(clone.index)
		if file, found := tree[args[3]]; found {
			clone.index[args[3]] = file
		} else {
			delete(clone.index, args[3])
		}
		return "", "", nil
	case len(args) == 4 && args[0] == "commit" && args[1] == "--no-verify" && args[2] == "--message":
		if len(changed(clone.head.tree, clone.index)) == 0 {
			return "nothing to commit", "", errors.New("exit status 1")
		}
		vars := envMap(env)
		clone.head = &fakeCommit{
			parent:    clone.head,
			tree:      clone.index,
			author:    vars["GIT_AUTHOR_NAME"] + " <" + vars["GIT_AUTHOR_EMAIL"] + ">",
			committer: vars["GIT_COMMITTER_NAME"] + " <" + vars["GIT_COMMITTER_EMAIL"] + ">",
		}
		return "", "", nil
	case len(args) == 4 && args[0] == "push" && args[1] == "--no-verify" && args[2] == "origin" && strings.HasPrefix(args[3], "HEAD:refs/heads/"):
		if !w.authenticated(env, "git-receive-pack") {
			return "", "fatal: Authentication failed", errors.New("exit status 128")
		}
		w.remote.mu.Lock()
		w.remote.branches[strings.TrimPrefix(args[3], "HEAD:refs/heads/")] = clone.head
		w.remote.mu.Unlock()
		return "", "", nil
	}
	return "", "fake git does not know: git " + strings.Join(args, " "), errors.New("exit status 1")
}

func (w *fakeWorld) clone(env []string, args []string) (string, string, error) {
	if len(args) != 5 || args[0] != "--depth" || args[1] != "1" || args[2] != "--single-branch" {
		return "", "fake git does not know: git clone " + strings.Join(args, " "), errors.New("exit status 129")
	}
	address, dir := args[3], args[4]
	if !w.authenticated(env, "git-upload-pack") {
		return "", "fatal: Authentication failed for " + address, errors.New("exit status 128")
	}
	w.remote.mu.Lock()
	main := w.remote.branches["main"]
	w.remote.mu.Unlock()
	if address != w.run.cloneURL(fakeGitHubAddress) || main == nil {
		return "", "fatal: repository not found", errors.New("exit status 128")
	}
	for file, entry := range main.tree {
		target := filepath.Join(dir, file)
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return "", err.Error(), err
		}
		if err := os.WriteFile(target, []byte(entry.content), 0o644); err != nil {
			return "", err.Error(), err
		}
	}
	gitDir := filepath.Join(dir, ".git")
	if err := os.MkdirAll(gitDir, 0o755); err != nil {
		return "", err.Error(), err
	}
	w.mu.Lock()
	id := strconv.Itoa(len(w.clones) + 1)
	w.clones[id] = &fakeClone{head: main, index: main.tree}
	w.mu.Unlock()
	if err := os.WriteFile(filepath.Join(gitDir, "fake-clone"), []byte(id), 0o644); err != nil {
		return "", err.Error(), err
	}
	return "", "", nil
}

func (w *fakeWorld) cloneAt(gitDir string) (*fakeClone, error) {
	id, err := os.ReadFile(filepath.Join(gitDir, "fake-clone"))
	if err != nil {
		return nil, err
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	clone, found := w.clones[string(id)]
	if !found {
		return nil, fs.ErrNotExist
	}
	return clone, nil
}

func (w *fakeWorld) authenticated(env []string, service string) bool {
	header := envMap(env)["GIT_CONFIG_VALUE_0"]
	encoded, found := strings.CutPrefix(header, "Authorization: Basic ")
	if !found {
		return false
	}
	decoded, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return false
	}
	user, token, _ := strings.Cut(string(decoded), ":")
	if user == "" || !w.run.tokenValid(token) {
		return false
	}
	w.mu.Lock()
	w.run.gitAuthenticated[service] = token
	w.mu.Unlock()
	return true
}

func envMap(env []string) map[string]string {
	vars := map[string]string{}
	for _, pair := range env {
		if name, value, found := strings.Cut(pair, "="); found {
			vars[name] = value
		}
	}
	return vars
}

func snapshot(root string) (fakeTree, error) {
	tree := fakeTree{}
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		relative, _ := filepath.Rel(root, path)
		if entry.IsDir() {
			if entry.Name() == ".git" && path != root {
				return filepath.SkipDir
			}
			return nil
		}
		if entry.Type()&fs.ModeSymlink != 0 {
			target, err := os.Readlink(path)
			if err != nil {
				return err
			}
			tree[filepath.ToSlash(relative)] = fakeFile{content: target, link: true}
			return nil
		}
		content, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		tree[filepath.ToSlash(relative)] = fakeFile{content: string(content), exec: info.Mode()&0o100 != 0}
		return nil
	})
	return tree, err
}

func changed(before, after fakeTree) []string {
	var files []string
	for file := range maps.Keys(before) {
		if entry, found := after[file]; !found || entry != before[file] {
			files = append(files, file)
		}
	}
	for file := range maps.Keys(after) {
		if _, found := before[file]; !found {
			files = append(files, file)
		}
	}
	slices.Sort(files)
	return files
}

// The fake Codex records what the real fake agent script records, then plays the scenario's steps.

type fakeStep func(f *fakeCodexRun) error

type fakeCodexRun struct {
	ctx    context.Context
	dir    string
	env    []string
	answer string
	stdout io.Writer
	stderr io.Writer
	run    *AgentRun
}

type fakeExit int

func (e fakeExit) Error() string {
	return "exit status " + strconv.Itoa(int(e))
}

func (w *fakeWorld) RunProcess(ctx context.Context, p agent.Process) error {
	records := w.run.records
	write := func(name, content string) {
		os.WriteFile(filepath.Join(records, name), []byte(content), 0o600)
	}
	var args strings.Builder
	for _, arg := range p.Args {
		args.WriteString(arg + "\x00")
	}
	write("args", args.String())
	answer, schema := "", ""
	for i := 0; i < len(p.Args); i++ {
		switch p.Args[i] {
		case "-o", "--output-last-message":
			if i+1 < len(p.Args) {
				answer = p.Args[i+1]
			}
		case "--output-schema":
			if i+1 < len(p.Args) {
				schema = p.Args[i+1]
			}
		}
	}
	if answer == "" {
		return fakeExit(64)
	}
	content, err := os.ReadFile(schema)
	if err != nil {
		return fakeExit(65)
	}
	write("schema", string(content))
	write("env", strings.Join(p.Env, "\n")+"\n")
	dir, _ := filepath.EvalSymlinks(p.Dir)
	write("cwd", dir+"\n")
	vars := envMap(p.Env)
	write("home", vars["CODEX_HOME"])
	write("tmp", vars["TMPDIR"])
	if info, err := os.Stat(vars["TMPDIR"]); err == nil && info.IsDir() {
		write("tmp-exists", "yes\n")
	}
	if entries, err := os.ReadDir(vars["CODEX_HOME"]); err == nil {
		write("home-entries", strconv.Itoa(len(entries))+"\n")
	}
	if _, err := w.cloneAt(filepath.Join(p.Dir, ".git")); err == nil {
		write("commits", "1\n")
		write("branch", "main\n")
		if _, err := os.Stat(filepath.Join(p.Dir, "commit-1.txt")); err == nil {
			write("in-working-copy", "yes\n")
		}
	}
	os.RemoveAll(filepath.Join(records, "copy"))
	if err := os.CopyFS(filepath.Join(records, "copy"), os.DirFS(p.Dir)); err != nil {
		return fmt.Errorf("fake agent cannot copy the working copy: %w", err)
	}
	run := &fakeCodexRun{ctx: ctx, dir: p.Dir, env: p.Env, answer: answer, stdout: p.Stdout, stderr: p.Stderr, run: w.run}
	for _, step := range append(slices.Clone(w.run.steps), w.run.finalSteps...) {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err := step(run); err != nil {
			return err
		}
	}
	return nil
}

type fakeProcesses struct {
	world *fakeWorld
}

func (p fakeProcesses) Run(ctx context.Context, process agent.Process) error {
	return p.world.RunProcess(ctx, process)
}

func shellStep(script string) fakeStep {
	return func(f *fakeCodexRun) error {
		cmd := exec.CommandContext(f.ctx, "sh", "-c", strings.ReplaceAll(script, recordsPlaceholder, f.run.records))
		cmd.Dir = f.dir
		cmd.Env = append(slices.Clone(f.env), "answer="+f.answer, "records="+f.run.records)
		var stderr bytes.Buffer
		cmd.Stdout, cmd.Stderr = f.stdout, io.MultiWriter(f.stderr, &stderr)
		if err := cmd.Run(); err != nil {
			var exit *exec.ExitError
			if errors.As(err, &exit) {
				return fakeExit(exit.ExitCode())
			}
			return err
		}
		return nil
	}
}

// What the scenarios read back from the remote, for both kinds of run.

func (a *AgentRun) remoteShow(branch, file string) (string, error) {
	if a.realGit {
		return a.remoteGit("show", branch+":"+file)
	}
	commit, err := a.world.branch(branch)
	if err != nil {
		return "", err
	}
	entry, found := commit.tree[file]
	if !found {
		return "", fmt.Errorf("%s has no %s", branch, file)
	}
	return entry.content, nil
}

func (a *AgentRun) remoteAhead(branch string) (int, error) {
	if a.realGit {
		out, err := a.remoteGit("rev-list", "--count", "main.."+branch)
		if err != nil {
			return 0, err
		}
		return strconv.Atoi(strings.TrimSpace(out))
	}
	main, err := a.world.branch("main")
	if err != nil {
		return 0, err
	}
	commit, err := a.world.branch(branch)
	if err != nil {
		return 0, err
	}
	count := 0
	for ; commit != nil && commit != main; commit = commit.parent {
		count++
	}
	return count, nil
}

func (a *AgentRun) remoteDiff(branch, folder string) ([]string, error) {
	if a.realGit {
		args := []string{"diff", "--name-only", "main", branch}
		if folder != "" {
			args = append(args, "--", folder)
		}
		out, err := a.remoteGit(args...)
		return strings.Fields(out), err
	}
	main, err := a.world.branch("main")
	if err != nil {
		return nil, err
	}
	commit, err := a.world.branch(branch)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(changed(main.tree, commit.tree), func(file string) bool {
		return folder != "" && !strings.HasPrefix(file, folder+"/")
	}), nil
}

func (a *AgentRun) remoteAgentCommitter() (string, error) {
	if a.realGit {
		out, err := a.remoteGit("log", "-1", "--format=%an <%ae>%n%cn <%ce>", "--branches=gc/*")
		return strings.TrimSpace(out), err
	}
	branches, err := a.remoteBranches()
	if err != nil {
		return "", err
	}
	for _, branch := range branches {
		if strings.HasPrefix(branch, "gc/") {
			commit, err := a.world.branch(branch)
			if err != nil {
				return "", err
			}
			return commit.author + "\n" + commit.committer, nil
		}
	}
	return "", errors.New("no gc/ branch")
}

func (a *AgentRun) remoteBranches() ([]string, error) {
	if a.realGit {
		out, err := a.remoteGit("for-each-ref", "--format=%(refname:short)", "refs/heads")
		return strings.Fields(out), err
	}
	a.world.remote.mu.Lock()
	defer a.world.remote.mu.Unlock()
	return slices.Sorted(maps.Keys(a.world.remote.branches)), nil
}

func (w *fakeWorld) branch(name string) (*fakeCommit, error) {
	w.remote.mu.Lock()
	defer w.remote.mu.Unlock()
	commit, found := w.remote.branches[name]
	if !found {
		return nil, fmt.Errorf("no branch %s", name)
	}
	return commit, nil
}
