package domain

import (
	"slices"
	"time"

	"github.com/Andrew-Sem/gc/specs/contract"
)

type Run struct {
	Number      int
	Repository  string
	Started     time.Time
	Outcome     contract.Outcome
	PR          int
	Explanation string
	Reason      string
	Tokens      contract.TokenUsage
	Ended       time.Time
}

func (r Run) Running() bool {
	return r.Outcome == ""
}

func (r Run) Duration(now time.Time) time.Duration {
	if r.Running() {
		return now.Sub(r.Started)
	}
	return r.Ended.Sub(r.Started)
}

func NextRunNumber(facts []contract.Fact) int {
	for _, fact := range slices.Backward(facts) {
		if start, ok := fact.(contract.AgentRunStarted); ok {
			return start.Run + 1
		}
	}
	return 1
}

func Runs(facts []contract.Fact) []Run {
	count := 0
	for _, fact := range facts {
		if _, ok := fact.(contract.AgentRunStarted); ok {
			count++
		}
	}
	if count == 0 {
		return nil
	}
	runs := make([]Run, 0, count)
	started := make(map[int]int, count)
	for _, f := range facts {
		switch f := f.(type) {
		case contract.AgentRunStarted:
			started[f.Run] = len(runs)
			runs = append(runs, Run{Number: f.Run, Repository: f.Repository, Started: f.At})
		case contract.AgentRunFinished:
			if i, ok := started[f.Run]; ok {
				runs[i].Outcome, runs[i].PR, runs[i].Explanation, runs[i].Reason, runs[i].Tokens, runs[i].Ended = f.Outcome, f.Number, f.Explanation, f.Reason, f.Tokens, f.At
			}
		}
	}
	slices.SortFunc(runs, func(a, b Run) int { return b.Number - a.Number })
	return runs
}
