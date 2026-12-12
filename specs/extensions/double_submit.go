package extensions

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"time"

	"github.com/Andrew-Sem/gc/framework/journal"
	"github.com/Andrew-Sem/gc/framework/spec"
	"github.com/Andrew-Sem/gc/internal/web"
	"github.com/Andrew-Sem/gc/specs/contract"
)

// A server can serialize writes with a mutex. A waiter on that mutex would
// prevent a virtual clock from advancing through the first append.
func (f *Feature) RunOverlap(name string, describe func(*Overlap)) {
	f.t.Helper()
	f.core.RunCustomParallel(name, func() spec.Custom {
		o := &Overlap{s: newScenario(&spec.Scenario[contract.Fact]{})}
		describe(o)
		return o
	})
}

type Overlap struct {
	s        *Scenario
	covers   []string
	given    []contract.Fact
	requests [2]spec.Request
	want     contract.Fact
	status   int
	login    bool
}

func (o *Overlap) Covers(ids ...string) *Overlap         { o.covers = ids; return o }
func (o *Overlap) Covered() []string                     { return o.covers }
func (o *Overlap) Given(facts ...contract.Fact) *Overlap { o.given = facts; return o }
func (o *Overlap) GivenGitHubSees(name string) *Overlap  { o.s.GivenGitHubSees(name); return o }
func (o *Overlap) WhenSubmittedTwice(r spec.Request) *Overlap {
	o.requests = [2]spec.Request{r, r}
	return o
}
func (o *Overlap) WhenFirstLoginsOverlap(a, b spec.Request) *Overlap {
	o.s.GivenFirstStart()
	o.requests = [2]spec.Request{Anonymously(a), Anonymously(b)}
	return o
}
func (o *Overlap) Then(string) *Overlap                   { return o }
func (o *Overlap) ExpectBothAnswered(status int) *Overlap { o.status = status; return o }
func (o *Overlap) ExpectOnlyOneLoginAndSession() *Overlap { o.login = true; return o }
func (o *Overlap) ExpectOneFact(fact contract.Fact)       { o.want = fact }

type slowAppend struct{ contract.Journal }

func (j slowAppend) Append(facts ...contract.Fact) {
	time.Sleep(20 * time.Millisecond)
	j.Journal.Append(facts...)
}

func (o *Overlap) Run() []spec.Problem {
	j := &journal.Journal[contract.Fact]{}
	j.Append(o.given...)
	deps := o.s.dependencies(j)
	deps.Journal = slowAppend{j}
	app := web.New(deps)
	var requests [2]*http.Request
	var responses [2]*httptest.ResponseRecorder
	for i, r := range o.requests {
		req, err := r.HTTPRequest("http://gc.example.test")
		if err != nil {
			return []spec.Problem{setupProblem(err.Error())}
		}
		asOperator(req)
		requests[i], responses[i] = req, httptest.NewRecorder()
	}
	var submissions sync.WaitGroup
	start := make(chan struct{})
	for i := range requests {
		submissions.Go(func() { <-start; app.ServeHTTP(responses[i], requests[i]) })
	}
	before := time.Now()
	close(start)
	submissions.Wait()
	after := time.Now()
	got := j.Facts()[len(o.given):]
	if len(got) != 1 {
		return []spec.Problem{setupProblem(fmt.Sprintf("expected one %T, got %v", o.want, got))}
	}
	var at time.Time
	switch fact := got[0].(type) {
	case contract.LoginSaved:
		at, fact.At = fact.At, time.Time{}
		got[0] = fact
	case contract.RepositorySettingsChanged:
		at, fact.At = fact.At, time.Time{}
		got[0] = fact
	default:
		at = before
	}
	if got[0] != o.want || at.Before(before) || at.After(after) {
		return []spec.Problem{setupProblem(fmt.Sprintf("expected %+v during submission, got %+v at %s", o.want, got[0], at))}
	}
	if o.login {
		return o.loginProblems(requests, responses)
	}
	if responses[0].Code != o.status || responses[1].Code != o.status {
		return []spec.Problem{setupProblem(fmt.Sprintf("expected both submissions to answer %d, got %d and %d", o.status, responses[0].Code, responses[1].Code))}
	}
	return nil
}

func (o *Overlap) loginProblems(requests [2]*http.Request, responses [2]*httptest.ResponseRecorder) []spec.Problem {
	winner := 0
	if responses[1].Code == http.StatusSeeOther {
		winner = 1
	}
	if responses[winner].Code != http.StatusSeeOther || responses[1-winner].Code != http.StatusUnauthorized {
		return []spec.Problem{setupProblem(fmt.Sprintf("expected 303 and 401, got %d and %d", responses[0].Code, responses[1].Code))}
	}
	r := requests[winner]
	if p := o.s.LoginSaved(r.FormValue("user"), r.FormValue("password"))(); p != nil {
		return []spec.Problem{p}
	}
	o.s.browser.keep(responses[winner].Header())
	if p := o.s.SessionStarted()(); p != nil {
		return []spec.Problem{p}
	}
	o.s.browser.keep(responses[1-winner].Header())
	if p := o.s.NoSession()(); p != nil {
		return []spec.Problem{p}
	}
	return nil
}
