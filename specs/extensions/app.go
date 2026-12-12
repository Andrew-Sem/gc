package extensions

import (
	"bufio"
	"context"
	"net"
	"net/http"
	"runtime"
	"sync"
	"testing"
	"time"

	"github.com/Andrew-Sem/gc/framework/journal"
	"github.com/Andrew-Sem/gc/framework/spec"
	"github.com/Andrew-Sem/gc/internal/domain"
	"github.com/Andrew-Sem/gc/internal/web"
	"github.com/Andrew-Sem/gc/specs/contract"
)

type Feature struct {
	t    *testing.T
	core *spec.Feature[contract.Fact]
}

func NewFeature(t *testing.T, path string) *Feature {
	return &Feature{t: t, core: spec.NewFeature[contract.Fact](t, path)}
}

func (f *Feature) Run(name string, describe func(*Scenario)) {
	f.t.Helper()
	var scenario *Scenario
	f.core.Run(name, func(core *spec.Scenario[contract.Fact]) {
		scenario = newScenario(core)
		describe(scenario)
	}, func(j *journal.Journal[contract.Fact]) http.Handler {
		return scenario.app(web.New)(j)
	})
}

func (s *Scenario) WhenWokenUp() *Scenario {
	s.WhenAction(func(j *journal.Journal[contract.Fact]) { domain.WakeUp(j, time.Now()) })
	return s
}

func (s *Scenario) WhenWokenUpFor(wait time.Duration) *Scenario {
	s.WhenAction(func(j *journal.Journal[contract.Fact]) {
		ctx, cancel := context.WithCancel(context.Background())
		var runs sync.WaitGroup
		web.WakeUp(ctx, s.dependencies(j), &runs)
		time.Sleep(wait)
		cancel()
		runs.Wait()
	})
	return s
}

func (s *Scenario) WhenRunning(start string, runFor time.Duration) *Scenario {
	return s.whenRunning(start, runFor, running{agent: s.agent})
}

type slowStop struct {
	contract.Agent
	repository string
	delay      time.Duration
}

func (a slowStop) Work(ctx context.Context, task contract.AgentTask) (contract.AgentResult, error) {
	result, err := a.Agent.Work(ctx, task)
	if ctx.Err() != nil && task.Repository == a.repository {
		time.Sleep(a.delay)
	}
	return result, err
}

func (s *Scenario) WhenRunningWithSlowStop(start string, runFor time.Duration, repository string, delay time.Duration) *Scenario {
	return s.whenRunning(start, runFor, running{agent: slowStop{s.agent, repository, delay}})
}

type slowApproval struct {
	contract.Journal
	delay   time.Duration
	paused  chan struct{}
	release chan struct{}
	once    sync.Once
}

func (j *slowApproval) Append(facts ...contract.Fact) {
	for _, fact := range facts {
		if _, ok := fact.(contract.AdmissionApproved); ok {
			j.once.Do(func() {
				time.Sleep(j.delay)
				if j.paused != nil {
					close(j.paused)
					<-j.release
				}
			})
		}
	}
	j.Journal.Append(facts...)
}

type running struct {
	agent         contract.Agent
	approvalDelay time.Duration
	requestAt     string
	request       spec.Request
	serve         func(context.Context, net.Listener, contract.Dependencies) error
}

func (s *Scenario) WhenRunningWithRequest(start string, runFor time.Duration, at string, request spec.Request) *Scenario {
	return s.whenRunning(start, runFor, running{agent: s.agent, requestAt: at, request: request})
}

func (s *Scenario) WhenRunningWithSlowApproval(start string, runFor, delay time.Duration, at string, request spec.Request) *Scenario {
	return s.whenRunning(start, runFor, running{agent: s.agent, approvalDelay: delay, requestAt: at, request: request})
}

func (s *Scenario) WhenStoppedDuringApproval(start string, runFor, delay time.Duration) *Scenario {
	return s.whenRunning(start, runFor, running{agent: s.agent, approvalDelay: delay})
}

func (s *Scenario) whenRunning(start string, runFor time.Duration, run running) *Scenario {
	var requestProblem spec.Problem
	if run.requestAt != "" {
		s.Expect(func() spec.Problem { return requestProblem })
	}
	serve := run.serve
	if serve == nil {
		serve = web.Serve
	}
	s.WhenAction(func(j *journal.Journal[contract.Fact]) {
		time.Sleep(untilClock(start))
		ctx, cancel := context.WithCancel(context.Background())
		stopped := make(chan struct{})
		var initial []contract.Fact
		for _, r := range s.requests {
			var request contract.Fact = contract.RunRequested{Repository: r.repository}
			if r.sweep {
				request = contract.SweepRequested{Repository: r.repository}
			}
			if r.fact != nil {
				request = r.fact
			}
			wait := untilClock(r.clock)
			if wait == 0 {
				initial = append(initial, request)
				continue
			}
			time.AfterFunc(wait, func() { j.Append(request) })
		}
		listener := newIdleListener()
		if len(initial) > 0 {
			listener.onAccept = func() { j.Append(initial...) }
		}
		deps := s.dependencies(j)
		deps.Agent = run.agent
		var approvalPaused, approvalRelease chan struct{}
		if run.approvalDelay > 0 {
			slow := &slowApproval{Journal: j, delay: run.approvalDelay}
			if run.requestAt != "" {
				// Hold approval on a channel after the virtual sleep so a handler blocked on sync.Mutex cannot freeze synctest time.
				approvalPaused = make(chan struct{})
				approvalRelease = make(chan struct{})
				slow.paused = approvalPaused
				slow.release = approvalRelease
			}
			deps.Journal = slow
		}
		go func() {
			defer close(stopped)
			serve(ctx, listener, deps)
		}()
		stopAt := time.Now().Add(runFor)
		if approvalPaused != nil {
			released := false
			release := func() {
				if !released {
					released = true
					close(approvalRelease)
				}
			}
			defer release()
			select {
			case <-approvalPaused:
				sent := make(chan struct{})
				done := make(chan struct{})
				go func() {
					defer close(done)
					requestProblem = listener.sendOperatorRequest(run.request, stopAt, sent)
				}()
				select {
				case <-sent:
				yield:
					for range 4000 {
						select {
						case <-done:
							break yield
						default:
							runtime.Gosched()
						}
					}
				case <-done:
				}
				release()
				<-done
			case <-time.After(time.Until(stopAt)):
				release()
			}
		} else if run.requestAt != "" {
			time.Sleep(untilClock(run.requestAt))
			requestProblem = listener.sendOperatorRequest(run.request, stopAt, nil)
		}
		time.Sleep(time.Until(stopAt))
		cancel()
		<-stopped
	})
	return s
}

type operatorRequestProblem string

func (p operatorRequestProblem) String() string { return string(p) }

func (l *idleListener) sendOperatorRequest(request spec.Request, deadline time.Time, onSent chan<- struct{}) spec.Problem {
	r, err := request.HTTPRequest("http://gc.example.test")
	if err != nil {
		return operatorRequestProblem(err.Error())
	}
	asOperator(r)
	r.Close = true
	server, client := net.Pipe()
	defer server.Close()
	defer client.Close()
	select {
	case l.incoming <- server:
	case <-l.closed:
		return operatorRequestProblem("server closed before accepting " + r.URL.Path)
	case <-time.After(time.Until(deadline)):
		return operatorRequestProblem("server did not accept " + r.URL.Path)
	}
	if err := client.SetDeadline(deadline); err != nil {
		return operatorRequestProblem(err.Error())
	}
	if err := r.Write(client); err != nil {
		return operatorRequestProblem("sending " + r.URL.Path + ": " + err.Error())
	}
	if onSent != nil {
		close(onSent)
	}
	resp, err := http.ReadResponse(bufio.NewReader(client), r)
	if err != nil {
		return operatorRequestProblem("reading response to " + r.URL.Path + ": " + err.Error())
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return operatorRequestProblem("expected 200 for " + r.URL.Path + ", got " + resp.Status)
	}
	return nil
}

func untilClock(clock string) time.Duration {
	at, err := time.Parse("15:04:05", clock)
	if err != nil {
		at, err = time.Parse("15:04", clock)
	}
	if err != nil {
		panic(err)
	}
	now := time.Now()
	return now.Truncate(24 * time.Hour).Add(at.Sub(at.Truncate(24 * time.Hour))).Sub(now)
}

type idleListener struct {
	incoming chan net.Conn
	onAccept func()
	closed   chan struct{}
}

func newIdleListener() *idleListener {
	return &idleListener{incoming: make(chan net.Conn), closed: make(chan struct{})}
}

func (l *idleListener) Accept() (net.Conn, error) {
	if l.onAccept != nil {
		l.onAccept()
		l.onAccept = nil
	}
	select {
	case conn := <-l.incoming:
		return conn, nil
	case <-l.closed:
		return nil, net.ErrClosed
	}
}

func (l *idleListener) Close() error {
	select {
	case <-l.closed:
	default:
		close(l.closed)
	}
	return nil
}

func (l *idleListener) Addr() net.Addr {
	return &net.TCPAddr{}
}

func (s *Scenario) app(newApp func(contract.Dependencies) http.Handler) func(*journal.Journal[contract.Fact]) http.Handler {
	return func(j *journal.Journal[contract.Fact]) http.Handler {
		app := newApp(s.dependencies(j))
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			asOperator(r)
			s.browser.send(r)
			app.ServeHTTP(w, r)
			s.browser.keep(w.Header())
		})
	}
}

func (s *Scenario) dependencies(j *journal.Journal[contract.Fact]) contract.Dependencies {
	deps := contract.Dependencies{
		Journal:   j,
		Vault:     s.vault,
		GitHub:    contract.GitHub{APIURL: fakeGitHubURL, Transport: s.github.transport()},
		GitHubURL: FakeGitHubSite,
		Agent:     s.agent,
		OpenAI:    contract.OpenAI{APIURL: FakeOpenAIURL, Transport: s.openAI},
		NewToken:  func() string { return fakeState },
	}
	if s.vault.Secret(contract.SecretAdminUser) == "" {
		deps.SetupCode = fakeSetupCode
	}
	return deps
}
