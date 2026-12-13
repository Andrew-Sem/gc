//go:build browserqa

package extensions

import (
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"testing"
	"time"

	"github.com/Andrew-Sem/gc/framework/journal"
	"github.com/Andrew-Sem/gc/framework/spec"
	"github.com/Andrew-Sem/gc/internal/web"
	"github.com/Andrew-Sem/gc/specs/contract"
)

var browserQA = flag.Bool("browser-qa", false, "serve disposable browser fixtures over a simulated slow link")

func TestBrowserQA(t *testing.T) {
	if !*browserQA {
		t.Skip("start with just browser-qa")
	}
	ctx, stop := signal.NotifyContext(t.Context(), os.Interrupt)
	defer stop()
	for _, mode := range []string{"admin", "setup", "login"} {
		j := &journal.Journal[contract.Fact]{}
		s := newScenario(&spec.Scenario[contract.Fact]{})
		s.GivenGitHubSees("acme/cli", "acme/website", "acme/api", "octagon/design-system").GivenGitHubListsInstallation().
			GivenOpenAIListsModels("gpt-6.3-astra", "gpt-6.2-sol", "o3")
		if mode == "setup" {
			s.GivenFirstStart()
		}
		if mode == "admin" {
			seedBrowser(j)
		}
		app := web.New(s.dependencies(j))
		h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			select {
			case <-r.Context().Done():
				return
			case <-time.After(300 * time.Millisecond):
			}
			if mode == "admin" {
				asOperator(r)
			}
			if r.Method == "POST" {
				fmt.Println(mode, r.Method, r.URL.Path)
			}
			app.ServeHTTP(w, r)
		})
		l, err := net.Listen("tcp4", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		server := &http.Server{Handler: h}
		defer server.Close()
		fmt.Printf("%s http://127.0.0.1:%d/\n", mode, l.Addr().(*net.TCPAddr).Port)
		go func() {
			if err := server.Serve(&slowLink{Listener: l}); err != http.ErrServerClosed {
				t.Error(err)
			}
		}()
	}
	<-ctx.Done()
}

// One downlink shared by the browser's parallel connections, not one limit per resource.
type slowLink struct {
	net.Listener
	link sync.Mutex
}

func (l *slowLink) Accept() (net.Conn, error) {
	c, err := l.Listener.Accept()
	if err != nil {
		return nil, err
	}
	return &slowConn{c, &l.link}, nil
}

type slowConn struct {
	net.Conn
	link *sync.Mutex
}

func (c *slowConn) Write(data []byte) (int, error) {
	sent := 0
	for len(data) > 0 {
		n := min(len(data), 2048)
		c.link.Lock()
		time.Sleep(time.Duration(n) * time.Second / 50000)
		c.link.Unlock()
		wrote, err := c.Conn.Write(data[:n])
		sent += wrote
		if err != nil {
			return sent, err
		}
		data = data[wrote:]
	}
	return sent, nil
}

func seedBrowser(j *journal.Journal[contract.Fact]) {
	now := time.Now().UTC()
	for i, repo := range []string{"acme/api", "octagon/design-system", "engineering-platform/notification-delivery-and-audit-service-for-enterprise-customers"} {
		j.Append(contract.RepositoryConnected{FullName: repo}, contract.RepositorySettingsChanged{Repository: repo, Pace: i * 6, Limit: i + 4, Merge: i != 2, At: now})
		n := i + 1
		j.Append(contract.AgentRunStarted{Run: n, Repository: repo, At: now.Add(-time.Hour * time.Duration(7-i))}, contract.PrCreated{Repository: repo, Number: n + 43}, contract.PrStateChanged{Repository: repo, Number: n + 43, Open: true, HeadSHA: "abc", Base: "main"})
		if i < 2 {
			j.Append(contract.RequiredChecksObserved{Repository: repo, Number: n + 43, HeadSHA: "abc", Required: []contract.RequiredCheck{{Name: "unit-tests"}}}, contract.CheckRunStateChanged{Repository: repo, Number: n + 43, CheckRun: contract.CheckRun{ID: int64(n), Name: "unit-tests", Status: "completed", Conclusion: []string{"success", "failure"}[i], HeadSHA: "abc"}}, contract.MergeDeclined{Repository: repo, Number: n + 43, Reason: []string{"behind the base branch", "required checks have not passed"}[i]})
		}
		j.Append(contract.AgentRunFinished{Run: n, Repository: repo, Number: 43 + n, Outcome: contract.OutcomePR, Tokens: contract.TokenUsage{Input: 390705, Cached: 234098, Output: 5233}, At: now.Add(-time.Hour*time.Duration(7-i) + 10*time.Minute)})
	}
	j.Append(contract.AgentRunStarted{Run: 4, Repository: "octagon/design-system", At: now.Add(-125 * time.Minute)}, contract.AgentRunFinished{Run: 4, Repository: "octagon/design-system", Outcome: contract.OutcomeFailed, Reason: "Unable to reach the remote repository.", At: now.Add(-122 * time.Minute)}, contract.AgentRunStarted{Run: 5, Repository: "acme/api", At: now.Add(-73 * time.Minute)}, contract.AgentRunFinished{Run: 5, Repository: "acme/api", Outcome: contract.OutcomeNoPR, Explanation: "No unused helpers found.\n\nChecked the exported API and all call sites.", At: now.Add(-65 * time.Minute)}, contract.AgentRunStarted{Run: 6, Repository: "acme/api", At: now.Add(-7 * time.Minute)})
}
