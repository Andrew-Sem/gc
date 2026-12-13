package domain

import (
	"slices"
	"time"

	"github.com/Andrew-Sem/gc/specs/contract"
)

func WakeUp(journal contract.Journal, now time.Time) []contract.AdmissionApproved {
	return WakeUpWith(journal, now, func(repository string) (contract.AdmissionApproved, bool) {
		return Admit(journal, repository)
	})
}

func WakeUpWith(journal contract.Journal, now time.Time, admit func(repository string) (contract.AdmissionApproved, bool)) []contract.AdmissionApproved {
	var approved []contract.AdmissionApproved
	for _, repository := range ConnectedRepositories(journal.Facts()) {
		if !RepositorySettings(journal.Facts(), repository).Due(now) {
			continue
		}
		if approval, ok := admit(repository); ok {
			approved = append(approved, approval)
		}
	}
	return approved
}

func HasRoom(facts []contract.Fact, repository string) (open, limit int, room bool) {
	open, settings, room := admission(facts, repository)
	return open, settings.Limit, room
}

func admission(facts []contract.Fact, repository string) (open int, settings Settings, room bool) {
	settings = RepositorySettings(facts, repository)
	states, _ := prStates(facts, repository, false)
	for _, isOpen := range states {
		if isOpen {
			open++
		}
	}
	return open, settings, open < settings.Limit
}

func Admit(journal contract.Journal, repository string) (contract.AdmissionApproved, bool) {
	facts := journal.Facts()
	open, settings, room := admission(facts, repository)
	if !room {
		journal.Append(contract.AdmissionDeclined{Repository: repository, Open: open, Limit: settings.Limit})
		return contract.AdmissionApproved{}, false
	}
	instance := InstanceSettingsOf(facts)
	approval := contract.AdmissionApproved{
		Repository:          repository,
		OpenAIBaseURL:       instance.OpenAIBaseURL,
		Model:               instance.Model,
		Reasoning:           instance.Reasoning,
		ReportInDescription: settings.ReportInDescription,
	}
	journal.Append(approval)
	return approval, true
}

func WorkingRun(facts []contract.Fact, repository string) int {
	working := map[int]bool{}
	for _, fact := range facts {
		switch f := fact.(type) {
		case contract.AgentRunStarted:
			if f.Repository == repository {
				working[f.Run] = true
			}
		case contract.AgentRunFinished:
			if f.Outcome != "" {
				delete(working, f.Run)
			}
		}
	}
	latest := 0
	for number := range working {
		latest = max(latest, number)
	}
	return latest
}

func PendingRunRequest(facts []contract.Fact, repository string) bool {
	for _, fact := range slices.Backward(facts) {
		switch f := fact.(type) {
		case contract.RunRequested:
			if f.Repository == repository {
				return true
			}
		case contract.RepositoryDisconnected:
			if f.FullName == repository {
				return false
			}
		case contract.AdmissionApproved:
			if f.Repository == repository {
				return false
			}
		case contract.AdmissionDeclined:
			if f.Repository == repository {
				return false
			}
		}
	}
	return false
}

func OpenPRs(facts []contract.Fact, repository string) []int {
	open, order := prStates(facts, repository, true)
	var numbers []int
	for _, number := range order {
		if open[number] {
			numbers = append(numbers, number)
		}
	}
	return numbers
}

func prStates(facts []contract.Fact, repository string, ordered bool) (map[int]bool, []int) {
	var order []int
	open := map[int]bool{}
	for _, f := range facts {
		switch f := f.(type) {
		case contract.PrCreated:
			if f.Repository != repository {
				continue
			}
			if _, known := open[f.Number]; ordered && !known {
				order = append(order, f.Number)
			}
			open[f.Number] = true
		case contract.PrStateChanged:
			if f.Repository != repository {
				continue
			}
			if _, ours := open[f.Number]; ours {
				open[f.Number] = f.Open
			}
		}
	}
	return open, order
}
