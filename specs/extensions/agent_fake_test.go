package extensions

import (
	"encoding/base64"
	"os"
	"path/filepath"
	"testing"
)

func TestGitConfigHeader(t *testing.T) {
	header := "Authorization: Basic " + base64.StdEncoding.EncodeToString([]byte("spec:example"))
	for _, c := range []struct {
		name string
		env  []string
		want bool
	}{
		{"unrelated value", []string{"GIT_CONFIG_COUNT=1", "GIT_CONFIG_KEY_0=core.editor", "GIT_CONFIG_VALUE_0=" + header}, false},
		{"second header", []string{"GIT_CONFIG_COUNT=2", "GIT_CONFIG_KEY_0=core.editor", "GIT_CONFIG_VALUE_0=true", "GIT_CONFIG_KEY_1=http.extraHeader", "GIT_CONFIG_VALUE_1=" + header}, true},
		{"outside declared config", []string{"GIT_CONFIG_COUNT=0", "GIT_CONFIG_KEY_0=http.extraHeader", "GIT_CONFIG_VALUE_0=" + header}, false},
		{"another origin", []string{"GIT_CONFIG_COUNT=1", "GIT_CONFIG_KEY_0=http.https://elsewhere.test/.extraHeader", "GIT_CONFIG_VALUE_0=" + header}, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			w := fakeWorld{run: &AgentRun{tokensIssued: []string{"example"}}}
			if got := w.authenticated(c.env, "git-upload-pack"); got != c.want {
				t.Errorf("authenticated = %v, want %v", got, c.want)
			}
		})
	}
}

func TestShallowClone(t *testing.T) {
	for _, tc := range []struct {
		flags []string
		ok    bool
	}{
		{[]string{"--depth", "1"}, true},
		{[]string{"--depth", "1", "--single-branch"}, true},
		{[]string{"--depth", "2"}, false},
		{[]string{"--depth", "1", "--no-single-branch"}, false},
		{nil, false},
	} {
		w := fakeWorld{run: &AgentRun{tokensIssued: []string{"example"}}, remote: newFakeRemote(2, nil), clones: map[string]*fakeClone{}}
		env := []string{"GIT_CONFIG_COUNT=1", "GIT_CONFIG_KEY_0=http.extraHeader", "GIT_CONFIG_VALUE_0=Authorization: Basic " + base64.StdEncoding.EncodeToString([]byte("spec:example"))}
		_, msg, err := w.clone(env, append(tc.flags, w.run.cloneURL(fakeGitHubAddress), t.TempDir()))
		if (err == nil) != tc.ok {
			t.Errorf("clone %v: got %v (%s), want success=%v", tc.flags, err, msg, tc.ok)
		}
	}
}

func TestFakeGitPorcelain(t *testing.T) {
	dir := t.TempDir()
	w := fakeWorld{run: &AgentRun{tokensIssued: []string{"example"}}, remote: newFakeRemote(1, nil), clones: map[string]*fakeClone{}}
	env := []string{"GIT_CONFIG_COUNT=1", "GIT_CONFIG_KEY_0=http.extraHeader", "GIT_CONFIG_VALUE_0=Authorization: Basic " + base64.StdEncoding.EncodeToString([]byte("spec:example"))}
	git := func(args ...string) string {
		t.Helper()
		out, msg, err := w.Run(t.Context(), dir, env, args...)
		if err != nil {
			t.Fatalf("git %v: %s (%v)", args, msg, err)
		}
		return out
	}
	git("clone", "--depth", "1", "--single-branch", w.run.cloneURL(fakeGitHubAddress), dir)
	if got := git("branch", "--show-current"); got != "main\n" {
		t.Fatalf("branch: %q", got)
	}
	private := filepath.Join(t.TempDir(), "saved")
	if err := os.Rename(filepath.Join(dir, ".git"), private); err != nil {
		t.Fatal(err)
	}
	env = append(env, "GIT_DIR="+private, "GIT_WORK_TREE="+dir)
	if err := os.WriteFile(filepath.Join(dir, "change"), []byte("new"), 0600); err != nil {
		t.Fatal(err)
	}
	git("add", "-A")
	if got := git("diff", "--cached", "--name-only", "--no-renames", "-z"); got != "change\x00" {
		t.Fatalf("changed paths: %q", got)
	}
	if err := os.WriteFile(filepath.Join(dir, "report"), []byte("report"), 0600); err != nil {
		t.Fatal(err)
	}
	git("add", "-f", "--", "report")
	git("commit", "-m", "change")
	git("push", "origin", "HEAD:refs/heads/gc/test")
	tree := w.remote.branches["gc/test"].tree
	if tree["report"].content != "report" || tree["change"].content != "new" {
		t.Errorf("pushed %v", tree)
	}
}
