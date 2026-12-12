package specs

import (
	"net/http"
	"testing"
	"time"

	"github.com/Andrew-Sem/gc/framework/spec"
	"github.com/Andrew-Sem/gc/specs/contract"
	"github.com/Andrew-Sem/gc/specs/extensions"
)

func TestMergePullRequests(t *testing.T) {
	t.Parallel()
	at := func(clock string) time.Time { return extensions.At("2000-01-01 " + clock) }
	f := extensions.NewFeature(t, "merge-pull-requests.md")
	connected := contract.RepositoryConnected{FullName: "acme/api"}
	created := contract.PrCreated{Repository: "acme/api", Number: 7}
	mergeOn := contract.RepositorySettingsChanged{Repository: "acme/api", Pace: 1, Limit: 12, Merge: true, At: extensions.At("1999-12-31 09:00")}
	open := extensions.OpenPullOnGitHub()
	merged := open
	merged.Closed, merged.Merged, merged.UpdatedAt = true, true, extensions.PullMergedAt
	with := func(change func(*extensions.PullOnGitHub)) extensions.PullOnGitHub {
		pull := open
		change(&pull)
		return pull
	}

	f.Run("the settings form has merging off by default", func(s *extensions.Scenario) {
		s.Covers("MERGE-1.1.1").
			Given(connected).
			When(spec.Get("/repositories/acme/api/settings")).
			Then("the checkbox is there and not checked").
			ExpectStatus(http.StatusOK).
			ExpectFacts().
			ExpectElement(`#settings-panel input[type="checkbox"][name="merge"]#setting-merge`).
			ExpectText(`#settings-panel label[for="setting-merge"]`, "Merge green PRs").
			ExpectNoElement(`#settings-panel input[name="merge"][checked]`)
	})

	f.Run("the settings form shows merging on", func(s *extensions.Scenario) {
		s.Covers("MERGE-1.1.1").
			Given(connected, mergeOn).
			When(spec.Get("/repositories/acme/api/settings")).
			Then("the checkbox is checked").
			ExpectStatus(http.StatusOK).
			ExpectFacts().
			ExpectElement(`#settings-panel input[type="checkbox"][name="merge"][checked]`)
	})

	f.Run("turn merging on", func(s *extensions.Scenario) {
		s.Covers("MERGE-1.1.1", "MERGE-1.1.2").
			Given(connected).
			When(spec.Post("/repositories/acme/api/settings").WithForm("pace", "1").WithForm("limit", "12").WithForm("merge", "on")).
			Then("merging is saved, and the form shows it on").
			ExpectStatus(http.StatusOK).
			ExpectFacts(contract.RepositorySettingsChanged{Repository: "acme/api", Pace: 1, Limit: 12, Merge: true, At: at("00:00")}).
			ExpectElement(`#settings-panel input[name="merge"][checked]`)
	})

	f.Run("turn merging off", func(s *extensions.Scenario) {
		s.Covers("MERGE-1.1.2").
			Given(connected, mergeOn).
			When(spec.Post("/repositories/acme/api/settings").WithForm("pace", "1").WithForm("limit", "12")).
			Then("merging off is saved").
			ExpectStatus(http.StatusOK).
			ExpectFacts(contract.RepositorySettingsChanged{Repository: "acme/api", Pace: 1, Limit: 12, At: at("00:00")}).
			ExpectNoElement(`#settings-panel input[name="merge"][checked]`)
	})

	f.Run("save merging that is already on", func(s *extensions.Scenario) {
		s.Covers("MERGE-1.1.2").
			Given(connected, mergeOn).
			When(spec.Post("/repositories/acme/api/settings").WithForm("pace", "1").WithForm("limit", "12").WithForm("merge", "on")).
			Then("nothing is written").
			ExpectStatus(http.StatusOK).
			ExpectFacts()
	})

	f.Run("the list says which repositories merge", func(s *extensions.Scenario) {
		s.Covers("MERGE-1.1.3").
			Given(connected, contract.RepositoryConnected{FullName: "acme/web"}, mergeOn).
			When(spec.Get("/repositories")).
			Then("acme/api merges, acme/web does not").
			ExpectStatus(http.StatusOK).
			ExpectFacts().
			ExpectText(`#repositories li[data-repository="acme/api"]`, "acme/api every 1 h, at most 12 open, merges green PRs Run now Sweep now Disconnect Settings").
			ExpectText(`#repositories li[data-repository="acme/web"]`, "acme/web every 1 h, at most 12 open Run now Sweep now Disconnect Settings")
	})

	f.Run("a sweep comes at 06:00 before the decision", func(s *extensions.Scenario) {
		s.Covers("MERGE-2.1.1", "MERGE-3.2.2").
			Given(connected, mergeOn, created).
			GivenPullOnGitHub("acme/api", 7, open).
			WhenRunning("05:59", 2*time.Minute).
			Then("the PR is merged, and the decision after it sees no open PR").
			ExpectFacts(
				open.Snapshot("acme/api", 7),
				contract.MergeApproved{Repository: "acme/api", Number: 7, HeadSHA: "abc123"},
				merged.Snapshot("acme/api", 7),
				contract.AdmissionApproved{Repository: "acme/api"},
				contract.AgentRunStarted{Run: 1, Repository: "acme/api", At: at("06:00")},
				contract.AgentRunFinished{Run: 1, Repository: "acme/api", Outcome: contract.OutcomeNoPR, At: at("06:00")},
			)
	})

	f.Run("no sweep between the sweep hours", func(s *extensions.Scenario) {
		s.Covers("MERGE-2.1.1").
			Given(connected, mergeOn, created).
			GivenPullOnGitHub("acme/api", 7, open).
			WhenRunning("06:59", 2*time.Minute).
			Then("07:00 only decides").
			ExpectFacts(
				contract.AdmissionApproved{Repository: "acme/api"},
				contract.AgentRunStarted{Run: 1, Repository: "acme/api", At: at("07:00")},
				contract.AgentRunFinished{Run: 1, Repository: "acme/api", Outcome: contract.OutcomeNoPR, At: at("07:00")},
			).
			Expect(s.GitHubMergedNothing())
	})

	f.Run("no sweep right after the start", func(s *extensions.Scenario) {
		s.Covers("MERGE-2.1.2").
			Given(connected, mergeOn, created).
			GivenPullOnGitHub("acme/api", 7, open).
			WhenRunning("06:20", 30*time.Minute).
			Then("the missed 06:00 sweep is not made up").
			ExpectFacts().
			Expect(s.GitHubNotAsked())
	})

	f.Run("a repository not due is still swept", func(s *extensions.Scenario) {
		s.Covers("MERGE-2.1.3").
			Given(connected, created, contract.RepositorySettingsChanged{Repository: "acme/api", Pace: 5, Limit: 12, Merge: true, At: extensions.At("2000-01-01 04:00")}).
			GivenPullOnGitHub("acme/api", 7, open).
			WhenRunning("05:59", 2*time.Minute).
			Then("the PR is merged, and no decision is made").
			ExpectFacts(
				open.Snapshot("acme/api", 7),
				contract.MergeApproved{Repository: "acme/api", Number: 7, HeadSHA: "abc123"},
				merged.Snapshot("acme/api", 7),
			)
	})

	f.Run("a disconnected repository is not swept", func(s *extensions.Scenario) {
		s.Covers("MERGE-2.1.3").
			Given(connected, mergeOn, created, contract.RepositoryDisconnected{FullName: "acme/api"}).
			GivenPullOnGitHub("acme/api", 7, open).
			WhenSwept().
			Then("nothing is read or merged").
			ExpectFacts().
			Expect(s.GitHubNotAsked())
	})

	f.Run("a run request during a sweep waits for it", func(s *extensions.Scenario) {
		closed := open
		closed.Closed = true
		facts := hangingSweep("acme/api", []int{1, 2})
		facts = append(facts,
			open.Snapshot("acme/api", 3),
			contract.MergeApproved{Repository: "acme/api", Number: 3, HeadSHA: "abc123"},
			contract.RunRequested{Repository: "acme/api"},
			contract.MergeFailed{Repository: "acme/api", Number: 3, Reason: "GitHub did not answer"},
		)
		facts = append(facts, hangingSweep("acme/api", []int{4, 5})...)
		facts = append(facts,
			closed.Snapshot("acme/api", 6),
			contract.AdmissionApproved{Repository: "acme/api"},
			contract.AgentRunStarted{Run: 1, Repository: "acme/api", At: at("06:05")},
			contract.AgentRunFinished{Run: 1, Repository: "acme/api", Outcome: contract.OutcomeNoPR, At: at("06:05")},
		)
		givenHangingPulls(s.Covers("MERGE-2.1.4").
			Given(connected, contract.RepositorySettingsChanged{Repository: "acme/api", Pace: 5, Limit: 6, Merge: true, At: extensions.At("2000-01-01 04:00")}),
			"acme/api", 5).
			Given(contract.PrCreated{Repository: "acme/api", Number: 6}).
			GivenPullOnGitHub("acme/api", 6, closed).
			GivenRunRequestedAt("acme/api", "06:02:30").
			WhenRunning("05:59", 8*time.Minute).
			Then("the request is decided after the sweep, with the closed PR's place free").
			ExpectFacts(facts...)
	})

	f.Run("sweep a connected repository now", func(s *extensions.Scenario) {
		s.Given(connected).
			Covers("MERGE-4.1.1", "MERGE-4.1.2").
			When(spec.Post("/repositories/acme/api/sweep")).
			Then("the sweep is requested and the block says so").
			ExpectStatus(http.StatusOK).
			ExpectFacts(contract.SweepRequested{Repository: "acme/api"}).
			ExpectElement(extensions.UpdatedBlock).
			ExpectElement(`#repositories-panel li[data-repository="acme/api"] button[hx-post="/repositories/acme/api/run"] + button[hx-post="/repositories/acme/api/sweep"]`).
			ExpectText(`#repositories-panel li[data-repository="acme/api"] button[hx-post="/repositories/acme/api/sweep"]`, "Sweep now").
			ExpectText(`#repositories-panel [role="status"]`, "Sweep requested. Merged PRs show on GitHub.")
	})

	f.Run("sweep a repository that is not connected now", func(s *extensions.Scenario) {
		s.Given(connected, contract.RepositoryDisconnected{FullName: "acme/api"}).
			Covers("MERGE-4.1.3").
			When(spec.Post("/repositories/acme/api/sweep")).
			Then("the request is rejected and nothing is requested").
			ExpectStatus(http.StatusUnprocessableEntity).
			ExpectFacts().
			ExpectElement(extensions.UpdatedBlock).
			ExpectText(`#repositories-panel [role="alert"]`, "This repository is not connected")
	})

	f.Run("sweep a repository named in another casing now", func(s *extensions.Scenario) {
		s.Given(connected).
			Covers("MERGE-4.1.4").
			When(spec.Post("/repositories/Acme/API/sweep")).
			Then("the sweep of acme/api is requested").
			ExpectStatus(http.StatusOK).
			ExpectFacts(contract.SweepRequested{Repository: "acme/api"})
	})

	f.Run("refuse a sweep request from another site", func(s *extensions.Scenario) {
		s.Given(connected).
			Covers("MERGE-4.1.5").
			When(spec.Post("/repositories/acme/api/sweep").WithHeader("Sec-Fetch-Site", "cross-site")).
			Then("the request is rejected and nothing is requested").
			ExpectStatus(http.StatusForbidden).
			ExpectFacts()
	})

	f.Run("a sweep request sweeps that repository at once", func(s *extensions.Scenario) {
		s.Covers("MERGE-4.2.1").
			Given(connected, mergeOn, created, contract.RepositoryConnected{FullName: "acme/web"}, contract.PrCreated{Repository: "acme/web", Number: 8}).
			GivenPullOnGitHub("acme/api", 7, open).
			GivenPullOnGitHub("acme/web", 8, open).
			GivenSweepRequestedAt("acme/api", "10:30").
			WhenRunning("10:29", 2*time.Minute).
			Then("acme/api is merged at 10:30, acme/web is not read, and no PR is decided").
			ExpectFacts(
				contract.SweepRequested{Repository: "acme/api"},
				open.Snapshot("acme/api", 7),
				contract.MergeApproved{Repository: "acme/api", Number: 7, HeadSHA: "abc123"},
				merged.Snapshot("acme/api", 7),
			).
			Expect(s.GitHubMerged("acme/api", 7, "abc123"))
	})

	f.Run("a sweep request from before the start sweeps nothing", func(s *extensions.Scenario) {
		s.Covers("MERGE-4.2.2").
			Given(connected, mergeOn, created, contract.SweepRequested{Repository: "acme/api"}).
			GivenPullOnGitHub("acme/api", 7, open).
			GivenSweepRequestedAt("acme/web", "10:30").
			WhenRunning("10:29", 2*time.Minute).
			Then("a later request for another repository does not bring the old one back").
			ExpectFacts(contract.SweepRequested{Repository: "acme/web"}).
			Expect(s.GitHubMergedNothing())
	})

	test := contract.CheckRun{ID: 9, Name: "test", AppID: 15368, HeadSHA: "abc123", Status: "completed", Conclusion: "success",
		StartedAt: extensions.At("1999-12-31 11:00"), CompletedAt: extensions.At("1999-12-31 11:05")}
	testState := contract.CheckRunStateChanged{Repository: "acme/api", Number: 7, CheckRun: test}
	observed := func(required ...contract.RequiredCheck) contract.RequiredChecksObserved {
		return contract.RequiredChecksObserved{Repository: "acme/api", Number: 7, HeadSHA: "abc123", Required: append([]contract.RequiredCheck{}, required...)}
	}

	f.Run("a sweep observes the checks of an open PR", func(s *extensions.Scenario) {
		s.Covers("MERGE-2.3.1", "MERGE-2.3.2").
			Given(connected, created).
			GivenPullOnGitHub("acme/api", 7, open).
			GivenCheckRunsOnGitHub("acme/api", "abc123", test).
			WhenSwept().
			Then("the check run and the required checks of the head are recorded, with merging off").
			ExpectFacts(open.Snapshot("acme/api", 7), testState, observed(contract.RequiredCheck{Name: "test"}))
	})

	f.Run("a sweep observes every attempt of the same check", func(s *extensions.Scenario) {
		retry := test
		retry.ID++
		retry.Conclusion = "failure"
		s.Covers("MERGE-2.3.6").
			Given(connected, created).
			GivenPullOnGitHub("acme/api", 7, open).
			GivenCheckRunsOnGitHub("acme/api", "abc123", retry, test).
			WhenSwept().
			Then("both attempts are recorded, not just the latest").
			ExpectFacts(open.Snapshot("acme/api", 7),
				contract.CheckRunStateChanged{Repository: "acme/api", Number: 7, CheckRun: retry},
				testState, observed(contract.RequiredCheck{Name: "test"}))
	})

	f.Run("a sweep observes the checks again when nothing changed", func(s *extensions.Scenario) {
		s.Covers("MERGE-2.3.2").
			Given(connected, created, open.Snapshot("acme/api", 7), testState).
			GivenPullOnGitHub("acme/api", 7, open).
			GivenCheckRunsOnGitHub("acme/api", "abc123", test).
			WhenSwept().
			Then("only the observation is written").
			ExpectFacts(observed(contract.RequiredCheck{Name: "test"}))
	})

	f.Run("a sweep sees a duplicate and a late running attempt", func(s *extensions.Scenario) {
		running := test
		running.Status, running.Conclusion, running.CompletedAt = "in_progress", "", time.Time{}
		s.Covers("MERGE-2.3.2").
			Given(connected, created, open.Snapshot("acme/api", 7)).
			GivenPullOnGitHub("acme/api", 7, open).
			GivenCheckRunsOnGitHub("acme/api", "abc123", test, test, running).
			WhenSwept().
			Then("the completed state is recorded once before the observation").
			ExpectFacts(testState, observed(contract.RequiredCheck{Name: "test"}))
	})

	f.Run("a required check that names its app", func(s *extensions.Scenario) {
		s.Covers("MERGE-2.3.2").
			Given(connected, created, open.Snapshot("acme/api", 7)).
			GivenPullOnGitHub("acme/api", 7, open).
			GivenRequiredCheckApps("ci/build").
			GivenCheckRunsOnGitHub("acme/api", "abc123").
			WhenSwept().
			Then("the observation carries the app").
			ExpectFacts(observed(contract.RequiredCheck{Name: "ci/build", AppID: 15368}))
	})

	f.Run("required checks with and without an app", func(s *extensions.Scenario) {
		s.Covers("MERGE-2.3.4").
			Given(connected, created, open.Snapshot("acme/api", 7)).
			GivenPullOnGitHub("acme/api", 7, open).
			GivenRequiredCheckApps("ci/build", "ci/test").
			GivenRequiredChecks("lint", "ci/build", "docs").
			GivenCheckRunsOnGitHub("acme/api", "abc123").
			WhenSwept().
			Then("the observation keeps both lists in order and names ci/build only once with its app").
			ExpectFacts(observed(
				contract.RequiredCheck{Name: "ci/build", AppID: 15368}, contract.RequiredCheck{Name: "ci/test", AppID: 15368},
				contract.RequiredCheck{Name: "lint"}, contract.RequiredCheck{Name: "docs"},
			))
	})

	f.Run("the checks are observed before the merge decision", func(s *extensions.Scenario) {
		s.Covers("MERGE-2.3.1").
			Given(connected, mergeOn, created).
			GivenPullOnGitHub("acme/api", 7, open).
			GivenCheckRunsOnGitHub("acme/api", "abc123", test).
			WhenSwept().
			Then("the observation comes first, then the merge").
			ExpectFacts(
				open.Snapshot("acme/api", 7), testState, observed(contract.RequiredCheck{Name: "test"}),
				contract.MergeApproved{Repository: "acme/api", Number: 7, HeadSHA: "abc123"},
				merged.Snapshot("acme/api", 7),
			)
	})

	f.Run("a closed PR's checks are not observed", func(s *extensions.Scenario) {
		closed := with(func(p *extensions.PullOnGitHub) { p.Closed = true })
		s.Covers("MERGE-2.3.1").
			Given(connected, created).
			GivenPullOnGitHub("acme/api", 7, closed).
			GivenCheckRunsOnGitHub("acme/api", "abc123", test).
			WhenSwept().
			Then("only the closed state is recorded").
			ExpectFacts(closed.Snapshot("acme/api", 7))
	})

	for _, tt := range []struct {
		name  string
		given func(*extensions.Scenario) *extensions.Scenario
	}{
		{"the check runs cannot be read", func(s *extensions.Scenario) *extensions.Scenario { return s }},
		{"the base branch cannot be read", func(s *extensions.Scenario) *extensions.Scenario {
			return s.GivenCheckRunsOnGitHub("acme/api", "abc123", test).GivenBaseBranchUnreadable()
		}},
		{"GitHub has more check runs than a page", func(s *extensions.Scenario) *extensions.Scenario {
			return s.GivenCheckRunsOnGitHub("acme/api", "abc123", test).GivenMoreCheckRunsThanAPage("acme/api", "abc123")
		}},
	} {
		f.Run("no observation when "+tt.name, func(s *extensions.Scenario) {
			tt.given(s.Covers("MERGE-2.3.3").Given(connected, created).GivenPullOnGitHub("acme/api", 7, open)).
				WhenSwept().
				Then("no check fact is written").
				ExpectFacts(open.Snapshot("acme/api", 7))
		})
	}

	for _, tt := range []struct{ name, body string }{
		{"without a total", `{"check_runs":[]}`},
		{"without a list", `{"total_count":0}`},
		{"with a null list", `{"total_count":0,"check_runs":null}`},
		{"with a negative total", `{"total_count":-1,"check_runs":[]}`},
	} {
		f.Run("a check run page "+tt.name, func(s *extensions.Scenario) {
			s.Covers("MERGE-2.3.7").
				Given(connected, mergeOn, created).
				GivenPullOnGitHub("acme/api", 7, open).
				WhenSweptWithAnswer("/repos/acme/api/commits/abc123/check-runs", tt.body).
				Then("the incomplete page records no observation and does not prevent the merge").
				ExpectFacts(open.Snapshot("acme/api", 7),
					contract.MergeApproved{Repository: "acme/api", Number: 7, HeadSHA: "abc123"},
					merged.Snapshot("acme/api", 7)).
				Expect(s.GitHubMerged("acme/api", 7, "abc123"))
		})
	}

	f.Run("a check run page mixes heads", func(s *extensions.Scenario) {
		other := test
		other.ID, other.HeadSHA = 10, "def456"
		s.Covers("MERGE-2.3.8").
			Given(connected, mergeOn, created).
			GivenPullOnGitHub("acme/api", 7, open).
			GivenCheckRunsOnGitHub("acme/api", "abc123", test, other).
			WhenSwept().
			Then("neither run nor the observation is recorded, and the merge goes ahead").
			ExpectFacts(open.Snapshot("acme/api", 7),
				contract.MergeApproved{Repository: "acme/api", Number: 7, HeadSHA: "abc123"},
				merged.Snapshot("acme/api", 7)).
			Expect(s.GitHubMerged("acme/api", 7, "abc123"))
	})

	for _, tt := range []struct{ name, body string }{
		{"a null branch", `null`},
		{"an empty response object", `{}`},
		{"the wrong branch", `{"name":"release","protection":{"required_status_checks":{"contexts":["test"]}}}`},
		{"an unnamed check", `{"name":"main","protection":{"required_status_checks":{"checks":[{"app_id":1}]}}}`},
		{"a null context", `{"name":"main","protection":{"required_status_checks":{"contexts":[null]}}}`},
	} {
		f.Run("branch protection with "+tt.name, func(s *extensions.Scenario) {
			s.Covers("MERGE-2.3.9").
				Given(connected, mergeOn, created).
				GivenPullOnGitHub("acme/api", 7, open).
				GivenCheckRunsOnGitHub("acme/api", "abc123", test).
				WhenSweptWithAnswer("/repos/acme/api/branches/main", tt.body).
				Then("the base branch is unreadable, with no check facts or merge").
				ExpectFacts(open.Snapshot("acme/api", 7),
					contract.MergeDeclined{Repository: "acme/api", Number: 7, Reason: "GitHub did not give the base branch"}).
				Expect(s.GitHubMergedNothing())
		})
	}

	f.Run("a merge goes on without an observation", func(s *extensions.Scenario) {
		s.Covers("MERGE-2.3.3").
			Given(connected, mergeOn, created).
			GivenPullOnGitHub("acme/api", 7, open).
			WhenSwept().
			Then("the check runs cannot be read, and the PR is still merged").
			ExpectFacts(
				open.Snapshot("acme/api", 7),
				contract.MergeApproved{Repository: "acme/api", Number: 7, HeadSHA: "abc123"},
				merged.Snapshot("acme/api", 7),
			)
	})

	f.Run("a sweep reads the PRs with merging off", func(s *extensions.Scenario) {
		s.Covers("MERGE-2.2.1", "MERGE-2.2.2", "MERGE-3.1.1").
			Given(connected, created).
			GivenPullOnGitHub("acme/api", 7, open).
			WhenSwept().
			Then("the state is recorded, and nothing is decided or merged").
			ExpectFacts(open.Snapshot("acme/api", 7)).
			Expect(s.GitHubMergedNothing())
	})

	f.Run("a PR closed on GitHub frees its place", func(s *extensions.Scenario) {
		closed := with(func(p *extensions.PullOnGitHub) { p.Closed = true })
		s.Covers("MERGE-2.2.2", "MERGE-2.2.4").
			Given(connected, mergeOn, created).
			GivenPullOnGitHub("acme/api", 7, closed).
			Given(contract.RepositorySettingsChanged{Repository: "acme/api", Pace: 1, Limit: 1, Merge: true, At: extensions.At("1999-12-31 09:00")}).
			WhenRunning("05:59", 2*time.Minute).
			Then("the closed state is recorded with no merge decision, and the decision after it sees no open PR").
			ExpectFacts(
				closed.Snapshot("acme/api", 7),
				contract.AdmissionApproved{Repository: "acme/api"},
				contract.AgentRunStarted{Run: 1, Repository: "acme/api", At: at("06:00")},
				contract.AgentRunFinished{Run: 1, Repository: "acme/api", Outcome: contract.OutcomeNoPR, At: at("06:00")},
			).
			Expect(s.GitHubMergedNothing())
	})

	f.Run("a closed PR not known as merged is read again", func(s *extensions.Scenario) {
		legacy := merged.Snapshot("acme/api", 7)
		legacy.Merged = ""
		s.Covers("MERGE-2.2.5").
			Given(connected, mergeOn, created, legacy).
			GivenPullOnGitHub("acme/api", 7, merged).
			WhenSwept().
			Then("the PR is recorded as merged, with no merge decision").
			ExpectFacts(merged.Snapshot("acme/api", 7)).
			Expect(s.GitHubReadPR("acme/api", 7, 1)).
			Expect(s.GitHubMergedNothing())
	})

	f.Run("a closed PR not known as merged that GitHub does not give", func(s *extensions.Scenario) {
		legacy := merged.Snapshot("acme/api", 7)
		legacy.Merged = ""
		s.Covers("MERGE-2.2.5").
			Given(connected, mergeOn, created, legacy).
			GivenPullOnGitHub("acme/api", 7, with(func(p *extensions.PullOnGitHub) { p.Unreadable = true })).
			WhenSwept().
			Then("nothing is recorded, not even a decline").
			ExpectFacts().
			Expect(s.GitHubReadPR("acme/api", 7, 1))
	})

	for _, tt := range []struct {
		name   string
		merged contract.Merged
	}{{"merged", contract.MergedYes}, {"closed without merging", contract.MergedNo}} {
		f.Run("a PR known as "+tt.name+" is not read again", func(s *extensions.Scenario) {
			known := merged.Snapshot("acme/api", 7)
			known.Merged = tt.merged
			s.Covers("MERGE-2.2.5").
				Given(connected, mergeOn, created, known).
				GivenPullOnGitHub("acme/api", 7, merged).
				WhenSwept().
				Then("the sweep leaves it alone").
				ExpectFacts().
				Expect(s.GitHubReadPR("acme/api", 7, 0))
		})
	}

	f.Run("a known state writes nothing", func(s *extensions.Scenario) {
		s.Covers("MERGE-2.2.2").
			Given(connected, created, open.Snapshot("acme/api", 7)).
			GivenPullOnGitHub("acme/api", 7, open).
			WhenSwept().
			Then("nothing is written").
			ExpectFacts()
	})

	f.Run("an older green read of a draft", func(s *extensions.Scenario) {
		draft := with(func(p *extensions.PullOnGitHub) { p.Draft = true; p.UpdatedAt = extensions.PullMergedAt })
		s.Covers("MERGE-2.2.6").
			Given(connected, mergeOn, created, draft.Snapshot("acme/api", 7)).
			GivenPullOnGitHub("acme/api", 7, open).
			GivenCheckRunsOnGitHub("acme/api", "abc123", test).
			WhenSwept().
			Then("the older read gives no observation or approval and the draft stays open").
			ExpectFacts(contract.MergeDeclined{Repository: "acme/api", Number: 7, Reason: "GitHub did not give the PR"}).
			Expect(s.GitHubMergedNothing())
	})

	f.Run("a PR retargeted while checks are read", func(s *extensions.Scenario) {
		retargeted := with(func(p *extensions.PullOnGitHub) { p.Base = "release" }).Snapshot("acme/api", 7)
		s.Covers("MERGE-2.2.7").
			Given(connected, mergeOn, created).
			GivenPullOnGitHub("acme/api", 7, open).
			GivenCheckRunsOnGitHub("acme/api", "abc123", test).
			WhenSweptWithChangeDuringChecks(retargeted).
			Then("the old base's checks are not recorded or used to merge the retargeted PR").
			ExpectFacts(open.Snapshot("acme/api", 7), retargeted,
				contract.MergeDeclined{Repository: "acme/api", Number: 7, Reason: "GitHub did not give the PR"}).
			Expect(s.GitHubMergedNothing())
	})

	for _, tt := range []struct {
		name   string
		change func(*extensions.PullOnGitHub)
	}{
		{"an empty head", func(p *extensions.PullOnGitHub) { p.Head = "" }},
		{"an empty base", func(p *extensions.PullOnGitHub) { p.Base = "" }},
		{"a non-boolean mergeable value", func(p *extensions.PullOnGitHub) { p.Mergeable = `"true"` }},
	} {
		f.Run("a PR read with "+tt.name, func(s *extensions.Scenario) {
			s.Covers("MERGE-2.2.3").
				Given(connected, mergeOn, created).
				GivenPullOnGitHub("acme/api", 7, with(tt.change)).
				WhenSwept().
				Then("the merge is declined, with no state").
				ExpectFacts(contract.MergeDeclined{Repository: "acme/api", Number: 7, Reason: "GitHub did not give the PR"}).
				Expect(s.GitHubMergedNothing())
		})
	}

	f.Run("a PR that GitHub does not give", func(s *extensions.Scenario) {
		s.Covers("MERGE-2.2.3").
			Given(connected, mergeOn, created).
			GivenPullOnGitHub("acme/api", 7, with(func(p *extensions.PullOnGitHub) { p.Unreadable = true })).
			WhenSwept().
			Then("the merge is declined, with no state").
			ExpectFacts(contract.MergeDeclined{Repository: "acme/api", Number: 7, Reason: "GitHub did not give the PR"}).
			Expect(s.GitHubMergedNothing())
	})

	f.Run("a PR read without a head", func(s *extensions.Scenario) {
		s.Covers("MERGE-2.2.3").
			Given(connected, mergeOn, created).
			GivenPullOnGitHub("acme/api", 7, with(func(p *extensions.PullOnGitHub) { p.Incomplete = true })).
			WhenSwept().
			Then("the merge is declined, with no state").
			ExpectFacts(contract.MergeDeclined{Repository: "acme/api", Number: 7, Reason: "GitHub did not give the PR"}).
			Expect(s.GitHubMergedNothing())
	})

	f.Run("a PR that GitHub does not give with merging off", func(s *extensions.Scenario) {
		s.Covers("MERGE-2.2.3").
			Given(connected, created).
			GivenPullOnGitHub("acme/api", 7, with(func(p *extensions.PullOnGitHub) { p.Unreadable = true })).
			WhenSwept().
			Then("nothing is written").
			ExpectFacts()
	})

	f.Run("merge a green PR", func(s *extensions.Scenario) {
		s.Covers("MERGE-3.1.1", "MERGE-3.1.4", "MERGE-3.2.1", "MERGE-3.2.2").
			Given(connected, mergeOn, created).
			GivenPullOnGitHub("acme/api", 7, open).
			WhenSwept().
			Then("the PR is approved, merged by squash at the read head, and recorded as closed").
			ExpectFacts(
				open.Snapshot("acme/api", 7),
				contract.MergeApproved{Repository: "acme/api", Number: 7, HeadSHA: "abc123"},
				merged.Snapshot("acme/api", 7),
			).
			Expect(s.GitHubMerged("acme/api", 7, "abc123"))
	})

	f.Run("only our PRs are swept", func(s *extensions.Scenario) {
		s.Covers("MERGE-2.2.1").
			Given(connected, mergeOn).
			GivenPullOnGitHub("acme/api", 7, open).
			WhenSwept().
			Then("a PR without PrCreated is not read").
			ExpectFacts().
			Expect(s.GitHubNotAsked())
	})

	for _, tt := range []struct {
		name   string
		change func(*extensions.PullOnGitHub)
		reason string
	}{
		{"a draft", func(p *extensions.PullOnGitHub) { p.Draft = true; p.MergeableState = "draft" }, "draft"},
		{"a PR GitHub is still checking", func(p *extensions.PullOnGitHub) { p.Mergeable = "null"; p.MergeableState = "unknown" }, "GitHub is still checking"},
		{"a PR with conflicts", func(p *extensions.PullOnGitHub) { p.Mergeable = "false"; p.MergeableState = "dirty" }, "conflicts"},
		{"a PR whose required checks have not passed", func(p *extensions.PullOnGitHub) { p.MergeableState = "blocked" }, "required checks have not passed"},
		{"a PR behind its base", func(p *extensions.PullOnGitHub) { p.MergeableState = "behind" }, "behind the base branch"},
		{"a PR in another state", func(p *extensions.PullOnGitHub) { p.MergeableState = "strange" }, "not mergeable: strange"},
	} {
		f.Run("do not merge "+tt.name, func(s *extensions.Scenario) {
			pull := with(tt.change)
			s.Covers("MERGE-3.1.1", "MERGE-3.1.2").
				Given(connected, mergeOn, created).
				GivenPullOnGitHub("acme/api", 7, pull).
				WhenSwept().
				Then("the merge is declined with the reason").
				ExpectFacts(
					pull.Snapshot("acme/api", 7),
					contract.MergeDeclined{Repository: "acme/api", Number: 7, Reason: tt.reason},
				).
				Expect(s.GitHubMergedNothing())
		})
	}

	for _, state := range []string{"unstable", "has_hooks"} {
		f.Run("merge a PR in the state "+state, func(s *extensions.Scenario) {
			pull := with(func(p *extensions.PullOnGitHub) { p.MergeableState = state })
			s.Covers("MERGE-3.1.2", "MERGE-3.1.4").
				Given(connected, mergeOn, created).
				GivenPullOnGitHub("acme/api", 7, pull).
				WhenSwept().
				Then("the PR is approved and merged").
				ExpectFacts(
					pull.Snapshot("acme/api", 7),
					contract.MergeApproved{Repository: "acme/api", Number: 7, HeadSHA: "abc123"},
					merged.Snapshot("acme/api", 7),
				).
				Expect(s.GitHubMerged("acme/api", 7, "abc123"))
		})
	}

	f.Run("a PR GitHub finishes checking while gc waits", func(s *extensions.Scenario) {
		checking := with(func(p *extensions.PullOnGitHub) { p.CheckingReads = 2 })
		unknown := with(func(p *extensions.PullOnGitHub) { p.Mergeable = "null" })
		s.Covers("MERGE-3.1.2", "MERGE-3.1.5").
			Given(connected, mergeOn, created).
			GivenPullOnGitHub("acme/api", 7, checking).
			WhenSwept().
			Then("the third read, 6 seconds in, finds it mergeable, and it is merged").
			ExpectFacts(
				unknown.Snapshot("acme/api", 7),
				open.Snapshot("acme/api", 7),
				contract.MergeApproved{Repository: "acme/api", Number: 7, HeadSHA: "abc123"},
				merged.Snapshot("acme/api", 7),
			).
			Expect(s.GitHubReadPR("acme/api", 7, 4)).
			Expect(s.GitHubMerged("acme/api", 7, "abc123"))
	})

	for _, tt := range []struct {
		name, base string
	}{
		{"a PR retargeted", "release"},
		{"branch protection removed", "main"},
	} {
		f.Run(tt.name+" while gc waits", func(s *extensions.Scenario) {
			checking := with(func(p *extensions.PullOnGitHub) { p.Mergeable = "null" })
			ready := with(func(p *extensions.PullOnGitHub) { p.Base = tt.base })
			s.Covers("MERGE-3.1.6").
				Given(connected, mergeOn, created).
				GivenPullOnGitHub("acme/api", 7, checking).
				GivenCheckRunsOnGitHub("acme/api", "abc123").
				WhenSweptWithChangeAfter(time.Second, func() {
					s.GivenPullOnGitHub("acme/api", 7, ready).GivenRequiredChecks()
				}).
				Then("the base no longer requires checks and the PR is not merged").
				ExpectFacts(
					checking.Snapshot("acme/api", 7), observed(contract.RequiredCheck{Name: "test"}),
					ready.Snapshot("acme/api", 7), observed(),
					contract.MergeDeclined{Repository: "acme/api", Number: 7, Reason: "no required checks"},
				).
				Expect(s.GitHubAsked("acme/api",
					"acme/api/pulls/7", "acme/api/branches/main", "acme/api/commits/abc123/check-runs",
					"acme/api/pulls/7", "acme/api/branches/"+tt.base, "acme/api/commits/abc123/check-runs",
				)).
				Expect(s.GitHubMergedNothing())
		})
	}

	f.Run("an older green retry while gc waits", func(s *extensions.Scenario) {
		checking := with(func(p *extensions.PullOnGitHub) { p.Mergeable = "null"; p.UpdatedAt = extensions.PullMergedAt })
		s.Covers("MERGE-3.1.8").
			Given(connected, mergeOn, created).
			GivenPullOnGitHub("acme/api", 7, checking).
			WhenSweptWithChangeAfter(time.Second, func() { s.GivenPullOnGitHub("acme/api", 7, open) }).
			Then("all four older reads count as failed retries").
			ExpectFacts(checking.Snapshot("acme/api", 7),
				contract.MergeDeclined{Repository: "acme/api", Number: 7, Reason: "GitHub is still checking"}).
			Expect(s.GitHubReadPR("acme/api", 7, 5)).
			Expect(s.GitHubMergedNothing())
	})

	f.Run("a PR closed while gc waits", func(s *extensions.Scenario) {
		checking := with(func(p *extensions.PullOnGitHub) { p.CheckingReads = 1 })
		unknown := with(func(p *extensions.PullOnGitHub) { p.Mergeable = "null" })
		closed := merged.Snapshot("acme/api", 7)
		s.Covers("MERGE-2.2.4").
			Given(connected, mergeOn, created).
			GivenPullOnGitHub("acme/api", 7, checking).
			GivenSweepRequestedAt("acme/api", "10:30").
			GivenFactWrittenAt("10:30:01", closed).
			WhenRunning("10:29", 2*time.Minute).
			Then("the closed PR gets no decision or merge").
			ExpectFacts(contract.SweepRequested{Repository: "acme/api"}, unknown.Snapshot("acme/api", 7), closed).
			Expect(s.GitHubMergedNothing())
	})

	f.Run("a PR pushed while gc waits", func(s *extensions.Scenario) {
		checking := with(func(p *extensions.PullOnGitHub) { p.Mergeable = "null" })
		pushed := with(func(p *extensions.PullOnGitHub) { p.Head = "def456"; p.MergeableState = "blocked" })
		failed := testState
		failed.CheckRun.HeadSHA, failed.CheckRun.Conclusion = pushed.Head, "failure"
		latest := observed(contract.RequiredCheck{Name: "test"})
		latest.HeadSHA = pushed.Head
		s.Covers("MERGE-2.3.5").
			Given(connected, mergeOn, created).
			GivenPullOnGitHub("acme/api", 7, checking).
			GivenCheckRunsOnGitHub("acme/api", pushed.Head, failed.CheckRun).
			WhenSweptWithChangeAfter(time.Second, func() {
				s.GivenPullOnGitHub("acme/api", 7, pushed)
			}).
			Then("the failed check is recorded for the new head before the decline").
			ExpectFacts(
				checking.Snapshot("acme/api", 7), pushed.Snapshot("acme/api", 7), failed, latest,
				contract.MergeDeclined{Repository: "acme/api", Number: 7, Reason: "required checks have not passed"},
			).
			Expect(s.GitHubMergedNothing())
	})

	for _, tt := range []struct {
		name   string
		change contract.Fact
	}{
		{"turn merging off", contract.RepositorySettingsChanged{Repository: "acme/api", Pace: 1, Limit: 12, At: at("10:30")}},
		{"disconnect the repository", contract.RepositoryDisconnected{FullName: "acme/api"}},
	} {
		f.Run(tt.name+" while gc waits", func(s *extensions.Scenario) {
			checking := with(func(p *extensions.PullOnGitHub) { p.CheckingReads = 1 })
			unknown := with(func(p *extensions.PullOnGitHub) { p.Mergeable = "null" })
			s.Covers("MERGE-3.1.7").
				Given(connected, mergeOn, created).
				GivenPullOnGitHub("acme/api", 7, checking).
				GivenSweepRequestedAt("acme/api", "10:30").
				GivenFactWrittenAt("10:30:01", tt.change).
				WhenRunning("10:29", 2*time.Minute).
				Then("the wait ends without a merge decision or a merge").
				ExpectFacts(contract.SweepRequested{Repository: "acme/api"}, unknown.Snapshot("acme/api", 7), tt.change).
				Expect(s.GitHubReadPR("acme/api", 7, 1)).
				Expect(s.GitHubMergedNothing())
		})
	}

	f.Run("a PR GitHub is still checking after the waiting", func(s *extensions.Scenario) {
		checking := with(func(p *extensions.PullOnGitHub) { p.CheckingReads = 100 })
		unknown := with(func(p *extensions.PullOnGitHub) { p.Mergeable = "null" })
		s.Covers("MERGE-3.1.2", "MERGE-3.1.5").
			Given(connected, mergeOn, created).
			GivenPullOnGitHub("acme/api", 7, checking).
			WhenSwept().
			Then("after five reads over 30 seconds the merge is declined").
			ExpectFacts(
				unknown.Snapshot("acme/api", 7),
				contract.MergeDeclined{Repository: "acme/api", Number: 7, Reason: "GitHub is still checking"},
			).
			Expect(s.GitHubReadPR("acme/api", 7, 5)).
			Expect(s.GitHubMergedNothing())
	})

	f.Run("a draft is not waited for", func(s *extensions.Scenario) {
		draft := with(func(p *extensions.PullOnGitHub) { p.Draft = true; p.Mergeable = "null"; p.MergeableState = "unknown" })
		s.Covers("MERGE-3.1.5").
			Given(connected, mergeOn, created).
			GivenPullOnGitHub("acme/api", 7, draft).
			WhenSwept().
			Then("one read, and the draft is declined").
			ExpectFacts(
				draft.Snapshot("acme/api", 7),
				contract.MergeDeclined{Repository: "acme/api", Number: 7, Reason: "draft"},
			).
			Expect(s.GitHubReadPR("acme/api", 7, 1))
	})

	f.Run("the first failing condition gives the reason", func(s *extensions.Scenario) {
		pull := with(func(p *extensions.PullOnGitHub) { p.Draft = true; p.Mergeable = "false"; p.MergeableState = "dirty" })
		s.Covers("MERGE-3.1.2").
			Given(connected, mergeOn, created).
			GivenPullOnGitHub("acme/api", 7, pull).
			GivenRequiredChecks().
			WhenSwept().
			Then("a draft with conflicts and no required checks is declined as a draft").
			ExpectFacts(
				pull.Snapshot("acme/api", 7),
				contract.MergeDeclined{Repository: "acme/api", Number: 7, Reason: "draft"},
			)
	})

	f.Run("do not merge without required checks", func(s *extensions.Scenario) {
		s.Covers("MERGE-3.1.2").
			Given(connected, mergeOn, created).
			GivenPullOnGitHub("acme/api", 7, open).
			GivenRequiredChecks().
			WhenSwept().
			Then("the merge is declined, even though GitHub says clean").
			ExpectFacts(
				open.Snapshot("acme/api", 7),
				contract.MergeDeclined{Repository: "acme/api", Number: 7, Reason: "no required checks"},
			).
			Expect(s.GitHubMergedNothing())
	})

	f.Run("a required check given by app counts", func(s *extensions.Scenario) {
		s.Covers("MERGE-3.1.2").
			Given(connected, mergeOn, created).
			GivenPullOnGitHub("acme/api", 7, open).
			GivenRequiredCheckApps("ci/build").
			WhenSwept().
			Then("the PR is merged").
			ExpectFacts(
				open.Snapshot("acme/api", 7),
				contract.MergeApproved{Repository: "acme/api", Number: 7, HeadSHA: "abc123"},
				merged.Snapshot("acme/api", 7),
			)
	})

	f.Run("a base branch that GitHub does not give", func(s *extensions.Scenario) {
		s.Covers("MERGE-3.1.3").
			Given(connected, mergeOn, created).
			GivenPullOnGitHub("acme/api", 7, open).
			GivenBaseBranchUnreadable().
			WhenSwept().
			Then("the merge is declined").
			ExpectFacts(
				open.Snapshot("acme/api", 7),
				contract.MergeDeclined{Repository: "acme/api", Number: 7, Reason: "GitHub did not give the base branch"},
			).
			Expect(s.GitHubMergedNothing())
	})

	f.Run("GitHub refuses the merge", func(s *extensions.Scenario) {
		s.Covers("MERGE-3.2.3").
			Given(connected, mergeOn, created).
			GivenPullOnGitHub("acme/api", 7, open).
			GivenGitHubRefusesMerge(http.StatusConflict).
			WhenSwept().
			Then("the merge failed with GitHub's status, and the PR stays open").
			ExpectFacts(
				open.Snapshot("acme/api", 7),
				contract.MergeApproved{Repository: "acme/api", Number: 7, HeadSHA: "abc123"},
				contract.MergeFailed{Repository: "acme/api", Number: 7, Reason: "GitHub answered 409"},
			)
	})

	f.Run("GitHub does not answer the merge", func(s *extensions.Scenario) {
		s.Covers("MERGE-3.2.3").
			Given(connected, mergeOn, created).
			GivenPullOnGitHub("acme/api", 7, open).
			GivenMergeHangs().
			WhenSwept().
			Then("gc gives up after 60 seconds").
			ExpectFacts(
				open.Snapshot("acme/api", 7),
				contract.MergeApproved{Repository: "acme/api", Number: 7, HeadSHA: "abc123"},
				contract.MergeFailed{Repository: "acme/api", Number: 7, Reason: "GitHub did not answer"},
			).
			Expect(s.GitHubWaited(time.Minute))
	})

	f.Run("no GitHub answer in the journal after a sweep", func(s *extensions.Scenario) {
		s.Covers("MERGE-3.2.4").
			Given(connected, mergeOn, created).
			GivenPullOnGitHub("acme/api", 7, open).
			GivenGitHubRefusesMerge(http.StatusMethodNotAllowed).
			GivenGitHubEchoesToken().
			WhenSwept().
			Then("the failure has the status and no token").
			ExpectFacts(
				open.Snapshot("acme/api", 7),
				contract.MergeApproved{Repository: "acme/api", Number: 7, HeadSHA: "abc123"},
				contract.MergeFailed{Repository: "acme/api", Number: 7, Reason: "GitHub answered 405"},
			)
	})
}

func hangingSweep(repository string, numbers []int) []contract.Fact {
	open := extensions.OpenPullOnGitHub()
	var facts []contract.Fact
	for _, number := range numbers {
		facts = append(facts,
			open.Snapshot(repository, number),
			contract.MergeApproved{Repository: repository, Number: number, HeadSHA: "abc123"},
			contract.MergeFailed{Repository: repository, Number: number, Reason: "GitHub did not answer"},
		)
	}
	return facts
}

func numbersUpTo(n int) []int {
	numbers := make([]int, n)
	for i := range numbers {
		numbers[i] = i + 1
	}
	return numbers
}

func givenHangingPulls(s *extensions.Scenario, repository string, n int) *extensions.Scenario {
	s.GivenOpenPRs(repository, n)
	for _, number := range numbersUpTo(n) {
		s.GivenPullOnGitHub(repository, number, extensions.OpenPullOnGitHub())
	}
	return s.GivenMergeHangs()
}
