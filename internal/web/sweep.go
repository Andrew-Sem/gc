package web

import (
	"context"
	"errors"
	"slices"
	"sync"
	"time"

	"github.com/Andrew-Sem/gc/internal/domain"
	"github.com/Andrew-Sem/gc/internal/github"
	"github.com/Andrew-Sem/gc/specs/contract"
)

const sweepEvery = 6

func Sweep(ctx context.Context, deps contract.Dependencies) {
	client := github.New(appGitHub(deps))
	for _, repository := range domain.ConnectedRepositories(deps.Journal.Facts()) {
		if ctx.Err() != nil {
			return
		}
		sweepRepository(ctx, deps.Journal, client, repository)
	}
}

func sweepRepository(ctx context.Context, journal contract.Journal, client *github.Client, repository string) {
	facts := journal.Facts()
	open := domain.OpenPRs(facts, repository)
	numbers := append(open, domain.UnsettledPRs(facts, repository)...)
	if len(numbers) == 0 || !domain.IsConnected(facts, repository) {
		return
	}
	token, tokenErr := client.SweepToken(ctx, repository)
	for _, number := range numbers {
		if ctx.Err() != nil || !domain.IsConnected(journal.Facts(), repository) {
			return
		}
		pull, snapshot, read := readPull(ctx, client, token, tokenErr, repository, number)
		if !read || !record(journal, snapshot) {
			writeDecision(journal, contract.PrStateChanged{Repository: repository, Number: number}, "GitHub did not give the PR", false)
			continue
		}
		if snapshot.Open {
			sweepOpenPull(ctx, journal, client, token, snapshot, pull.MergeableState)
		}
	}
}

func readPull(ctx context.Context, client *github.Client, token string, tokenErr error, repository string, number int) (github.Pull, contract.PrStateChanged, bool) {
	if tokenErr != nil {
		return github.Pull{}, contract.PrStateChanged{}, false
	}
	pull, err := client.Pull(ctx, repository, token, number)
	if err != nil {
		return github.Pull{}, contract.PrStateChanged{}, false
	}
	snapshot, complete := pullSnapshot(pull, repository)
	return pull, snapshot, complete && snapshot.Number == number
}

func pullSnapshot(pull github.Pull, repository string) (contract.PrStateChanged, bool) {
	snapshot, complete := pull.Snapshot(repository)
	if !complete || snapshot.HeadSHA == "" || snapshot.Base == "" || (*pull.State != "open" && *pull.State != "closed") {
		return contract.PrStateChanged{}, false
	}
	switch string(pull.Mergeable) {
	case "true", "false", "null":
		return snapshot, true
	default:
		return contract.PrStateChanged{}, false
	}
}

func mergingEnabled(facts []contract.Fact, repository string) bool {
	return domain.IsConnected(facts, repository) && domain.RepositorySettings(facts, repository).Merge
}

var checkingWaits = []time.Duration{2 * time.Second, 4 * time.Second, 8 * time.Second, 16 * time.Second}

func sweepOpenPull(ctx context.Context, journal contract.Journal, client *github.Client, token string, snapshot contract.PrStateChanged, mergeableState string) {
	repository, number := snapshot.Repository, snapshot.Number
	required, branchErr := observeChecks(ctx, journal, client, token, snapshot, nil)
	for _, wait := range checkingWaits {
		if snapshot.Draft || len(required) == 0 || snapshot.Mergeable != contract.MergeableUnknown {
			break
		}
		if !mergingEnabled(journal.Facts(), repository) {
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
		if !mergingEnabled(journal.Facts(), repository) {
			return
		}
		pull, again, read := readPull(ctx, client, token, nil, repository, number)
		if !read || !record(journal, again) {
			continue
		}
		if !again.Open {
			return
		}
		if again.Base != snapshot.Base || again.HeadSHA != snapshot.HeadSHA {
			required, branchErr = observeChecks(ctx, journal, client, token, again, nil)
		} else if again.Mergeable == contract.MergeableYes {
			required, branchErr = observeChecks(ctx, journal, client, token, again, required)
		}
		snapshot, mergeableState = again, pull.MergeableState
	}
	if ctx.Err() != nil {
		return
	}
	reason, merge := domain.MergeVerdict(domain.MergeState{Draft: snapshot.Draft, RequiredChecks: len(required), Mergeable: snapshot.Mergeable, MergeableState: mergeableState})
	if branchErr != nil && !snapshot.Draft {
		reason, merge = "GitHub did not give the base branch", false
	}
	if writeDecision(journal, snapshot, reason, merge) {
		mergePull(ctx, journal, client, token, snapshot)
	}
}

func writeDecision(journal contract.Journal, snapshot contract.PrStateChanged, reason string, merge bool) bool {
	recording.Lock()
	defer recording.Unlock()
	repository, number := snapshot.Repository, snapshot.Number
	facts := journal.Facts()
	if !mergingEnabled(facts, repository) {
		return false
	}
	known, ok := latestPull(facts, repository, number)
	if ok && !known.Open {
		return false
	}
	if !ok || !currentRead(known, snapshot) {
		reason, merge = "GitHub did not give the PR", false
	}
	if !merge {
		journal.Append(contract.MergeDeclined{Repository: repository, Number: number, Reason: reason})
		return false
	}
	journal.Append(contract.MergeApproved{Repository: repository, Number: number, HeadSHA: snapshot.HeadSHA})
	return true
}

func mergePull(ctx context.Context, journal contract.Journal, client *github.Client, token string, snapshot contract.PrStateChanged) {
	repository, number := snapshot.Repository, snapshot.Number
	if err := client.Merge(ctx, repository, token, number, snapshot.HeadSHA); err != nil {
		if ctx.Err() != nil {
			return
		}
		journal.Append(contract.MergeFailed{Repository: repository, Number: number, Reason: mergeFailure(err)})
		return
	}
	if _, after, read := readPull(ctx, client, token, nil, repository, number); read {
		record(journal, after)
	}
}

func mergeFailure(err error) string {
	var refused github.MergeRefused
	if errors.As(err, &refused) {
		return refused.Error()
	}
	return "GitHub did not answer"
}

var recording sync.Mutex

func latestPull(facts []contract.Fact, repository string, number int) (contract.PrStateChanged, bool) {
	for _, fact := range slices.Backward(facts) {
		if known, ok := fact.(contract.PrStateChanged); ok && known.Repository == repository && known.Number == number {
			return known, true
		}
	}
	return contract.PrStateChanged{}, false
}

func currentRead(known, read contract.PrStateChanged) bool {
	if read.UpdatedAt.Before(known.UpdatedAt) {
		return false
	}
	known.UpdatedAt = read.UpdatedAt
	return known == read
}

func record(journal contract.Journal, snapshot contract.PrStateChanged) bool {
	recording.Lock()
	defer recording.Unlock()
	facts := journal.Facts()
	if domain.IsNewSnapshot(facts, snapshot) {
		journal.Append(snapshot)
		return true
	}
	known, _ := latestPull(facts, snapshot.Repository, snapshot.Number)
	return currentRead(known, snapshot)
}

func observeChecks(ctx context.Context, journal contract.Journal, client *github.Client, token string, snapshot contract.PrStateChanged, previous []contract.RequiredCheck) ([]contract.RequiredCheck, error) {
	required, err := client.RequiredChecks(ctx, snapshot.Repository, token, snapshot.Base)
	if err != nil || previous != nil && slices.Equal(previous, required) {
		return required, err
	}
	runs, err := client.CheckRuns(ctx, snapshot.Repository, token, snapshot.HeadSHA)
	if err != nil {
		return required, nil
	}
	recording.Lock()
	defer recording.Unlock()
	known, _ := latestPull(journal.Facts(), snapshot.Repository, snapshot.Number)
	if !currentRead(known, snapshot) {
		return required, nil
	}
	for _, run := range runs {
		recordCheckRunLocked(journal, snapshot.Repository, snapshot.Number, run)
	}
	journal.Append(contract.RequiredChecksObserved{Repository: snapshot.Repository, Number: snapshot.Number, HeadSHA: snapshot.HeadSHA, Required: required})
	return required, nil
}

func reconcile(ctx context.Context, journal contract.Journal, client *github.Client, repository string, number int) {
	token, err := client.SweepToken(ctx, repository)
	_, snapshot, read := readPull(ctx, client, token, err, repository, number)
	if read && record(journal, snapshot) && snapshot.Open {
		observeChecks(ctx, journal, client, token, snapshot, nil)
	}
}

func recordCheckRunLocked(journal contract.Journal, repository string, number int, run contract.CheckRun) {
	if domain.IsNewCheckRunState(journal.Facts(), repository, number, run) {
		journal.Append(contract.CheckRunStateChanged{Repository: repository, Number: number, CheckRun: run})
	}
}
