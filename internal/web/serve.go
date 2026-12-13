package web

import (
	"context"
	"errors"
	"log"
	"net"
	"net/http"
	"slices"
	"sync"
	"time"

	"github.com/Andrew-Sem/gc/internal/domain"
	"github.com/Andrew-Sem/gc/internal/github"
	"github.com/Andrew-Sem/gc/specs/contract"
)

const runLimit = 2 * time.Hour

var errRunLimit = errors.New("run limit reached")

type runGroup struct {
	*sync.WaitGroup
	firstFact   int
	repoChanges turn
	stopped     chan struct{}
	stoppedAt   time.Time
}

func newRunGroup(ctx context.Context, journal contract.Journal, wg *sync.WaitGroup) *runGroup {
	runs := &runGroup{
		WaitGroup:   wg,
		firstFact:   len(journal.Facts()),
		repoChanges: newTurn(),
		stopped:     make(chan struct{}),
	}
	context.AfterFunc(ctx, func() {
		runs.stoppedAt = time.Now().UTC()
		close(runs.stopped)
	})
	return runs
}

func Serve(ctx context.Context, listener net.Listener, deps contract.Dependencies) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	closeInterruptedRuns(deps.Journal)
	planned := nextWakeUp(time.Now())
	log.Printf("next wake-up at %s", planned.UTC().Format(time.RFC3339))
	changes, unsubscribe := deps.Journal.Subscribe()
	defer unsubscribe()
	runs := newRunGroup(ctx, deps.Journal, &sync.WaitGroup{})
	turn := newTurn()
	runs.Go(func() { wakeUpEveryHour(ctx, deps, runs, turn, planned) })
	runs.Go(func() { runOnRequest(ctx, deps, runs, turn, changes) })
	server := &http.Server{Handler: handlerSince(deps, runs.firstFact, runs.repoChanges)}
	stop := context.AfterFunc(ctx, func() { server.Close() })
	defer stop()
	err := server.Serve(listener)
	cancel()
	<-runs.stopped
	runs.Wait()
	return err
}

func closeInterruptedRuns(journal contract.Journal) {
	runs := domain.Runs(journal.Facts())
	slices.Reverse(runs)
	for _, run := range runs {
		if run.Running() {
			journal.Append(contract.AgentRunFinished{Run: run.Number, Repository: run.Repository, Outcome: contract.OutcomeInterrupted, At: time.Now().UTC()})
		}
	}
}

func wakeUpEveryHour(ctx context.Context, deps contract.Dependencies, runs *runGroup, turn turn, planned time.Time) {
	for {
		timer := time.NewTimer(time.Until(planned))
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
			wakeUpAt(ctx, deps, runs, turn, planned)
		}
		planned = followingWakeUp(planned, time.Now())
	}
}

func nextWakeUp(now time.Time) time.Time {
	return now.Truncate(time.Hour).Add(time.Hour)
}

func followingWakeUp(planned, now time.Time) time.Time {
	next := planned.Add(time.Hour)
	for now.Sub(next) > time.Hour {
		next = next.Add(time.Hour)
	}
	return next
}

type turn chan struct{}

func newTurn() turn {
	return make(turn, 1)
}

func (t turn) take() {
	t <- struct{}{}
}

func (t turn) give() {
	<-t
}

func WakeUp(ctx context.Context, deps contract.Dependencies, runs *sync.WaitGroup) {
	decide(ctx, deps, newRunGroup(ctx, deps.Journal, runs), time.Now())
}

func wakeUpAt(ctx context.Context, deps contract.Dependencies, runs *runGroup, turn turn, planned time.Time) {
	turn.take()
	defer turn.give()
	if ctx.Err() != nil || time.Since(planned) > time.Hour {
		return
	}
	if planned.UTC().Hour()%sweepEvery == 0 {
		Sweep(ctx, deps)
	}
	decide(ctx, deps, runs, planned)
}

func decide(ctx context.Context, deps contract.Dependencies, runs *runGroup, planned time.Time) {
	runs.repoChanges.take()
	defer runs.repoChanges.give()
	for _, approval := range domain.WakeUpWith(deps.Journal, planned, func(repository string) (contract.AdmissionApproved, bool) {
		if ctx.Err() != nil {
			return contract.AdmissionApproved{}, false
		}
		return admitOneAtATime(deps, repository)
	}) {
		start(ctx, deps, runs, approval)
	}
}

func runOnRequest(ctx context.Context, deps contract.Dependencies, runs *runGroup, turn turn, changes <-chan struct{}) {
	seen := runs.firstFact
	for {
		select {
		case <-ctx.Done():
			return
		case <-changes:
		}
		facts := deps.Journal.Facts()
		for ; seen < len(facts); seen++ {
			if ctx.Err() != nil {
				return
			}
			switch requested := facts[seen].(type) {
			case contract.RunRequested:
				runNow(ctx, deps, runs, turn, requested.Repository, seen)
			case contract.SweepRequested:
				sweepNow(ctx, deps, turn, requested.Repository)
			}
		}
	}
}

func runNow(ctx context.Context, deps contract.Dependencies, runs *runGroup, turn turn, repository string, request int) {
	turn.take()
	defer turn.give()
	runs.repoChanges.take()
	defer runs.repoChanges.give()
	if ctx.Err() != nil {
		return
	}
	facts := deps.Journal.Facts()
	var disconnected contract.Fact = contract.RepositoryDisconnected{FullName: repository}
	if !domain.IsConnected(facts[:request], repository) || slices.Contains(facts[request+1:], disconnected) {
		return
	}
	if approval, ok := admitOneAtATime(deps, repository); ok {
		start(ctx, deps, runs, approval)
	}
}

func admitOneAtATime(deps contract.Dependencies, repository string) (contract.AdmissionApproved, bool) {
	if running := domain.WorkingRun(deps.Journal.Facts(), repository); running != 0 {
		deps.Journal.Append(contract.AdmissionDeclined{Repository: repository, Running: running})
		return contract.AdmissionApproved{}, false
	}
	return domain.Admit(deps.Journal, repository)
}

func sweepNow(ctx context.Context, deps contract.Dependencies, turn turn, repository string) {
	turn.take()
	defer turn.give()
	if ctx.Err() == nil && domain.IsConnected(deps.Journal.Facts(), repository) {
		sweepRepository(ctx, deps.Journal, github.New(appGitHub(deps)), repository)
	}
}

func start(ctx context.Context, deps contract.Dependencies, runs *runGroup, approval contract.AdmissionApproved) {
	number := domain.NextRunNumber(deps.Journal.Facts())
	at := time.Now().UTC()
	if ctx.Err() != nil {
		return
	}
	deps.Journal.Append(contract.AgentRunStarted{Run: number, Repository: approval.Repository, At: at})
	task := contract.AgentTask{
		Repository:          approval.Repository,
		OpenAIBaseURL:       approval.OpenAIBaseURL,
		Model:               approval.Model,
		Reasoning:           approval.Reasoning,
		ReportInDescription: approval.ReportInDescription,
	}
	runs.Go(func() { runs.run(ctx, deps, number, task) })
}

func (runs *runGroup) run(ctx context.Context, deps contract.Dependencies, number int, task contract.AgentTask) {
	repository := task.Repository
	limited, cancel := context.WithTimeoutCause(ctx, runLimit, errRunLimit)
	defer cancel()
	var result contract.AgentResult
	var err error
	if ctx.Err() == nil {
		result, err = deps.Agent.Work(limited, task)
	}
	finished := contract.AgentRunFinished{Run: number, Repository: repository, Tokens: result.Tokens}
	switch {
	case errors.Is(context.Cause(limited), errRunLimit):
		finished.Outcome, finished.Reason = contract.OutcomeTimedOut, reasonOf(err)
	case ctx.Err() != nil:
		finished.Outcome, finished.Reason = contract.OutcomeInterrupted, reasonOf(err)
	case err != nil:
		log.Printf("agent run for %s failed: %v", repository, err)
		finished.Outcome, finished.Reason = contract.OutcomeFailed, err.Error()
	case result.Change == nil:
		finished.Outcome, finished.Explanation = contract.OutcomeNoPR, result.Explanation
	default:
		client := github.New(appGitHub(deps))
		number, err := client.CreatePR(ctx, repository, *result.Change)
		switch {
		case err != nil && ctx.Err() != nil:
			finished.Outcome, finished.Reason = contract.OutcomeInterrupted, "gc stopped while GitHub was creating the PR"
		case err != nil:
			log.Printf("cannot create a PR for %s: %v", repository, err)
			finished.Outcome, finished.Reason = contract.OutcomeFailed, err.Error()
		default:
			finished.Outcome, finished.Number = contract.OutcomePR, number
			deps.Journal.Append(contract.PrCreated{Repository: repository, Number: number})
			reconcile(ctx, deps.Journal, client, repository, number)
		}
	}
	finished.At = time.Now().UTC()
	if finished.Outcome == contract.OutcomeInterrupted {
		<-runs.stopped
		finished.At = runs.stoppedAt
		runs.awaitEarlierRuns(deps.Journal, number)
	}
	deps.Journal.Append(finished)
}

func (runs *runGroup) awaitEarlierRuns(journal contract.Journal, number int) {
	changes, unsubscribe := journal.Subscribe()
	defer unsubscribe()
	for {
		earlier := slices.ContainsFunc(domain.Runs(journal.Facts()[runs.firstFact:]), func(r domain.Run) bool {
			return r.Number < number && r.Running()
		})
		if !earlier {
			return
		}
		<-changes
	}
}

// reasonOf is what a stopped run's agent last said, when it said anything.
func reasonOf(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}
