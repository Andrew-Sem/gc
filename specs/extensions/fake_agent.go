package extensions

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"time"

	"github.com/Andrew-Sem/gc/specs/contract"
)

type fakeAgent struct {
	mu          sync.Mutex
	asked       []string
	tasks       []contract.AgentTask
	change      *contract.AgentChange
	explanation string
	tokens      contract.TokenUsage
	fails       bool
	hangs       bool
	worksFor    time.Duration
}

// errStoppedAgent is what the fake agent says when its run is stopped, as Codex's last error.
var errStoppedAgent = errors.New("the agent was stopped: Reconnecting... 2/5 (429 Too Many Requests)")

// StoppedAgentReason is the reason a stopped run of the fake agent carries.
const StoppedAgentReason = "the agent was stopped: Reconnecting... 2/5 (429 Too Many Requests)"

func (a *fakeAgent) Work(ctx context.Context, task contract.AgentTask) (contract.AgentResult, error) {
	a.mu.Lock()
	a.asked = append(a.asked, task.Repository)
	a.tasks = append(a.tasks, task)
	a.mu.Unlock()
	if a.hangs {
		<-ctx.Done()
		return contract.AgentResult{Tokens: a.tokens}, errStoppedAgent
	}
	select {
	case <-time.After(a.worksFor):
	case <-ctx.Done():
		return contract.AgentResult{Tokens: a.tokens}, errStoppedAgent
	}
	if a.fails {
		return contract.AgentResult{Explanation: a.explanation, Tokens: a.tokens}, errors.New("the agent failed")
	}
	return contract.AgentResult{Change: a.change, Explanation: a.explanation, Tokens: a.tokens}, nil
}

func (a *fakeAgent) askedSoFar() []string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return slices.Clone(a.asked)
}

type agentAsked struct {
	want, got []string
}

func (p agentAsked) String() string {
	return fmt.Sprintf("expected the agent to work on %v, got %v", p.want, p.got)
}

func (a *fakeAgent) tasksSoFar() []contract.AgentTask {
	a.mu.Lock()
	defer a.mu.Unlock()
	return slices.Clone(a.tasks)
}

type agentTasks struct {
	want, got []contract.AgentTask
}

func (p agentTasks) String() string {
	return fmt.Sprintf("expected the agent to get the tasks %+v, got %+v", p.want, p.got)
}
