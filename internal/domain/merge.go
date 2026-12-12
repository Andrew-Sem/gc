package domain

import (
	"slices"
	"strings"

	"github.com/Andrew-Sem/gc/specs/contract"
)

type MergeState struct {
	Draft          bool
	RequiredChecks int
	Mergeable      contract.Mergeable
	MergeableState string
}

func MergeVerdict(state MergeState) (reason string, merge bool) {
	switch {
	case state.Draft:
		return "draft", false
	case state.RequiredChecks == 0:
		return "no required checks", false
	case state.Mergeable == contract.MergeableUnknown:
		return "GitHub is still checking", false
	case state.Mergeable == contract.MergeableNo:
		return "conflicts", false
	case state.MergeableState == "blocked":
		return "required checks have not passed", false
	case state.MergeableState == "behind":
		return "behind the base branch", false
	case state.MergeableState == "clean", state.MergeableState == "unstable", state.MergeableState == "has_hooks":
		return "", true
	}
	return "not mergeable: " + state.MergeableState, false
}

type OpenPull struct {
	Repository string
	Number     int
	Checks     string
	Decision   string
	Reason     string
}

type pullStatus struct {
	head     string
	decision contract.Fact
	observed *contract.RequiredChecksObserved
	attempts map[int64]contract.CheckRun
}

func OpenPulls(facts []contract.Fact) []OpenPull {
	connected := map[string]bool{}
	merging := map[string]bool{}
	var order []pullKey
	open := map[pullKey]*pullStatus{}
	for _, fact := range facts {
		switch f := fact.(type) {
		case contract.RepositoryConnected:
			connected[f.FullName] = true
		case contract.RepositoryDisconnected:
			delete(connected, f.FullName)
		case contract.RepositorySettingsChanged:
			merging[f.Repository] = f.Merge
		case contract.PrCreated:
			key := pullKey{f.Repository, f.Number}
			order = append(order, key)
			open[key] = &pullStatus{}
		case contract.PrStateChanged:
			key := pullKey{f.Repository, f.Number}
			if _, ours := open[key]; ours {
				if f.Open {
					open[key] = &pullStatus{head: f.HeadSHA}
				} else {
					open[key] = nil
				}
			}
		}
	}
	for _, fact := range facts {
		switch f := fact.(type) {
		case contract.MergeApproved:
			if p := open[pullKey{f.Repository, f.Number}]; p != nil {
				p.decision = fact
			}
		case contract.MergeDeclined:
			if p := open[pullKey{f.Repository, f.Number}]; p != nil {
				p.decision = fact
			}
		case contract.MergeFailed:
			if p := open[pullKey{f.Repository, f.Number}]; p != nil {
				p.decision = fact
			}
		case contract.RequiredChecksObserved:
			if p := open[pullKey{f.Repository, f.Number}]; p != nil && p.head == f.HeadSHA {
				p.observed = &f
			}
		case contract.CheckRunStateChanged:
			if p := open[pullKey{f.Repository, f.Number}]; p != nil {
				if p.attempts == nil {
					p.attempts = map[int64]contract.CheckRun{}
				}
				p.attempts[f.CheckRun.ID] = f.CheckRun
			}
		}
	}
	var pulls []OpenPull
	for _, k := range slices.Backward(order) {
		p := open[k]
		if p == nil || !connected[k.repository] {
			continue
		}
		delete(open, k)
		pull := OpenPull{Repository: k.repository, Number: k.number, Checks: p.checksVerdict(), Decision: "no sweep yet"}
		switch decision := p.decision.(type) {
		case contract.MergeApproved:
			pull.Decision = "merging"
		case contract.MergeDeclined:
			pull.Decision, pull.Reason = "not merged", decision.Reason
		case contract.MergeFailed:
			pull.Decision, pull.Reason = "merge failed", decision.Reason
		}
		if !merging[k.repository] {
			pull.Decision, pull.Reason = "merging is off", ""
		}
		pulls = append(pulls, pull)
	}
	return pulls
}

var passingConclusions = []string{"success", "neutral", "skipped"}

func (p *pullStatus) checksVerdict() string {
	observed := p.observed
	if p.head == "" || observed == nil {
		return "unknown"
	}
	if len(observed.Required) == 0 {
		return "no required checks"
	}
	var failed, pending []string
	for _, required := range observed.Required {
		var counted *contract.CheckRun
		for _, run := range p.attempts {
			if run.HeadSHA != p.head || run.Name != required.Name || (required.AppID != 0 && run.AppID != required.AppID) {
				continue
			}
			if counted == nil || run.StartedAt.After(counted.StartedAt) || (run.StartedAt.Equal(counted.StartedAt) && run.ID > counted.ID) {
				counted = &run
			}
		}
		switch {
		case counted == nil || counted.Status != "completed":
			pending = append(pending, required.Name)
		case !slices.Contains(passingConclusions, counted.Conclusion):
			failed = append(failed, required.Name)
		}
	}
	switch {
	case len(failed) > 0:
		return "failed: " + strings.Join(failed, ", ")
	case len(pending) > 0:
		return "pending: " + strings.Join(pending, ", ")
	}
	return "passed"
}
