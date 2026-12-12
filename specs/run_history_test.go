package specs

import (
	"net/http"
	"strconv"
	"testing"

	"github.com/Andrew-Sem/gc/framework/spec"
	"github.com/Andrew-Sem/gc/specs/contract"
	"github.com/Andrew-Sem/gc/specs/extensions"
	"github.com/Andrew-Sem/gc/ui"
)

func runCell(run int, name string) string {
	return `#runs tr[data-run="` + strconv.Itoa(run) + `"] td[data-cell="` + name + `"]`
}

func TestRunHistory(t *testing.T) {
	t.Parallel()
	f := extensions.NewFeature(t, "run-history.md")
	started := extensions.At("1999-12-31 22:00")
	startedFact := contract.AgentRunStarted{Run: 1, Repository: "acme/api", At: started}

	f.Run("no runs yet", func(s *extensions.Scenario) {
		s.Covers("HISTORY-1.1.3", "HISTORY-1.1.5", "HISTORY-1.1.6").
			Given(contract.RepositoryConnected{FullName: "acme/api"}).
			When(spec.Get("/runs")).
			Then("the page says so and has no rows").
			ExpectStatus(http.StatusOK).
			ExpectFacts().
			ExpectBodyContaining("No runs yet").
			ExpectText(`#runs-panel a#runs-repositories[href="/repositories"]`, "Repositories").
			ExpectText(`#runs-panel`, "No runs yet Start a run from Repositories.").
			ExpectNoElement(`#runs-panel table`).
			ExpectElementCount(`#runs tr[data-run]`, 0)
	})

	for _, path := range []string{"/runs", "/runs/panel"} {
		f.Run("run labels and controls at "+path, func(s *extensions.Scenario) {
			s.Covers("HISTORY-1.2.6", "HISTORY-3.1.5", "HISTORY-3.1.6", "HISTORY-3.1.7", "HISTORY-3.1.8").
				Given(startedFact,
					contract.AgentRunFinished{Run: 1, Repository: "acme/api", Outcome: contract.OutcomeNoPR, Explanation: "Nothing to fix.", At: started},
					contract.AgentRunStarted{Run: 2, Repository: "acme/api", At: started},
					contract.AgentRunFinished{Run: 2, Repository: "acme/api", Outcome: contract.OutcomePR, Number: 42, At: started},
				).
				When(spec.Get(path)).
				Then("the cells carry their headings and each control identifies its run").
				ExpectStatus(http.StatusOK).
				ExpectFacts().
				ExpectElement(`table#runs[aria-label="Agent runs"]`).
				ExpectText(`#runs th[scope="col"]:nth-child(1)`, "Repository").
				ExpectText(`#runs th[scope="col"]:nth-child(2)`, "Started").
				ExpectText(`#runs th[scope="col"]:nth-child(3)`, "Duration").
				ExpectText(`#runs th[scope="col"]:nth-child(4)`, "Tokens").
				ExpectText(`#runs th[scope="col"]:nth-child(5)`, "Status").
				ExpectElementCount(`#runs td[data-cell="repository"][data-label="Repository"]:nth-child(1)`, 2).
				ExpectElementCount(`#runs td[data-cell="started"][data-label="Started"]:nth-child(2)`, 2).
				ExpectElementCount(`#runs td[data-cell="duration"][data-label="Duration"]:nth-child(3)`, 2).
				ExpectElementCount(`#runs td[data-cell="tokens"][data-label="Tokens"]:nth-child(4)`, 2).
				ExpectElementCount(`#runs td[data-cell="status"][data-label="Status"]:nth-child(5)`, 2).
				ExpectElement(runCell(1, "repository") + ` a#run-link-1[aria-label="acme/api, run #1"]`).
				ExpectElement(runCell(2, "repository") + ` a#run-link-2[aria-label="acme/api, run #2"]`).
				ExpectElement(runCell(1, "status") + ` details#run-explanation-1[data-explanation][hx-preserve] > summary#run-why-1[aria-label="Why run #1 opened no PR"]`).
				ExpectElement(runCell(2, "status") + ` a#run-pr-2[aria-label="PR #42 in acme/api on GitHub"]`)
		})
	}

	f.Run("a run is on the page", func(s *extensions.Scenario) {
		s.Covers("HISTORY-1.1.1", "HISTORY-1.1.5", "HISTORY-1.2.1", "HISTORY-1.2.2").
			Given(startedFact).
			When(spec.Get("/runs")).
			Then("its row shows the repository and the start in UTC").
			ExpectStatus(http.StatusOK).
			ExpectFacts().
			ExpectElementCount(`#runs tr[data-run]`, 1).
			ExpectText(runCell(1, "repository"), "acme/api").
			ExpectText(runCell(1, "started"), "1999-12-31 22:00 UTC")
	})

	f.Run("the newest run comes first", func(s *extensions.Scenario) {
		s.Covers("HISTORY-1.1.2").
			Given(
				contract.AgentRunStarted{Run: 1, Repository: "acme/api", At: started},
				contract.AgentRunStarted{Run: 2, Repository: "acme/web", At: started},
				contract.AgentRunStarted{Run: 3, Repository: "acme/api", At: started},
			).
			When(spec.Get("/runs")).
			Then("the rows go 3, 2, 1").
			ExpectStatus(http.StatusOK).
			ExpectFacts().
			ExpectElement(`#runs tr[data-run="3"]:first-of-type`).
			ExpectElement(`#runs tr[data-run="3"] + tr[data-run="2"] + tr[data-run="1"]`)
	})

	f.Run("the runs page uses the shared interface head", func(s *extensions.Scenario) {
		s.Covers("HISTORY-1.1.4").
			When(spec.Get("/runs")).
			Then("htmx and its response rules come from ui").
			ExpectStatus(http.StatusOK).
			ExpectFacts().
			ExpectElement(`meta[name="htmx-config"][content='` + ui.HTMXConfig + `']`).
			ExpectElement(`script[src="` + ui.HTMXPath + `"]`)
	})

	f.Run("a run of a disconnected repository stays", func(s *extensions.Scenario) {
		s.Covers("HISTORY-1.2.3").
			Given(
				startedFact,
				contract.AgentRunFinished{Run: 1, Repository: "acme/api", Outcome: contract.OutcomeNoPR, At: started},
				contract.RepositoryDisconnected{FullName: "acme/api"},
			).
			When(spec.Get("/runs")).
			Then("its row is still there").
			ExpectStatus(http.StatusOK).
			ExpectFacts().
			ExpectText(runCell(1, "repository"), "acme/api")
	})

	f.Run("two runs of one repository at the same time", func(s *extensions.Scenario) {
		s.Covers("HISTORY-1.2.4").
			Given(
				contract.AgentRunStarted{Run: 1, Repository: "acme/api", At: started},
				contract.AgentRunStarted{Run: 2, Repository: "acme/api", At: extensions.At("1999-12-31 23:00")},
				contract.AgentRunFinished{Run: 1, Repository: "acme/api", Outcome: contract.OutcomeNoPR, At: extensions.At("1999-12-31 23:30")},
			).
			When(spec.Get("/runs")).
			Then("the first has ended and the second is still running").
			ExpectStatus(http.StatusOK).
			ExpectFacts().
			ExpectElementCount(`#runs tr[data-run]`, 2).
			ExpectText(runCell(1, "status"), "no PR").
			ExpectText(runCell(2, "status"), "running")
	})

	f.Run("a running run", func(s *extensions.Scenario) {
		s.Covers("HISTORY-1.3.1", "HISTORY-1.4.2").
			Given(contract.AgentRunStarted{Run: 1, Repository: "acme/api", At: extensions.At("1999-12-31 23:48")}).
			When(spec.Get("/runs")).
			Then("it is running, for the 12 minutes until the page opened").
			ExpectStatus(http.StatusOK).
			ExpectFacts().
			ExpectText(runCell(1, "status"), "running").
			ExpectText(runCell(1, "duration"), "12 min")
	})

	f.Run("a run that opened a PR", func(s *extensions.Scenario) {
		s.Covers("HISTORY-1.3.2", "HISTORY-1.4.1").
			Given(
				startedFact,
				contract.AgentRunFinished{Run: 1, Repository: "acme/api", Outcome: contract.OutcomePR, Number: 42, At: extensions.At("1999-12-31 22:41")},
			).
			When(spec.Get("/runs")).
			Then("the status links to the PR, and the duration ends with the run").
			ExpectStatus(http.StatusOK).
			ExpectFacts().
			ExpectText(runCell(1, "status")+` a[href="https://github.com/acme/api/pull/42"]`, "PR #42").
			ExpectText(runCell(1, "duration"), "41 min")
	})

	for _, tt := range []struct {
		name    string
		clause  string
		outcome contract.Outcome
		status  string
	}{
		{"a run that opened no PR", "HISTORY-1.3.3", contract.OutcomeNoPR, "no PR"},
		{"a run that failed", "HISTORY-1.3.4", contract.OutcomeFailed, "failed"},
		{"a run that timed out", "HISTORY-1.3.5", contract.OutcomeTimedOut, "timed out"},
		{"a run that was interrupted", "HISTORY-1.3.7", contract.OutcomeInterrupted, "interrupted"},
	} {
		f.Run(tt.name, func(s *extensions.Scenario) {
			s.Covers(tt.clause).
				Given(
					startedFact,
					contract.AgentRunFinished{Run: 1, Repository: "acme/api", Outcome: tt.outcome, At: extensions.At("1999-12-31 22:41")},
				).
				When(spec.Get("/runs")).
				Then("the status says so, with no link").
				ExpectStatus(http.StatusOK).
				ExpectFacts().
				ExpectText(runCell(1, "status"), tt.status).
				ExpectNoElement(runCell(1, "status") + " a")
		})
	}

	f.Run("a run without a PR says why", func(s *extensions.Scenario) {
		s.Covers("HISTORY-1.5.1").
			Given(
				startedFact,
				contract.AgentRunFinished{Run: 1, Repository: "acme/api", Outcome: contract.OutcomeNoPR, Explanation: "## Finding\n\nNothing safe to fix.", At: started},
			).
			When(spec.Get("/runs")).
			Then("the status says no PR, and the explanation opens under it").
			ExpectStatus(http.StatusOK).
			ExpectFacts().
			ExpectText(runCell(1, "status"), "no PR why## Finding Nothing safe to fix.").
			ExpectText(runCell(1, "status")+" details[data-explanation] > summary", "why").
			ExpectText(runCell(1, "status")+" details[data-explanation] > pre", "## Finding Nothing safe to fix.").
			ExpectBodyContaining("<pre>## Finding\n\nNothing safe to fix.</pre>")
	})

	f.Run("a run without a PR and without an explanation", func(s *extensions.Scenario) {
		s.Covers("HISTORY-1.5.2").
			Given(
				startedFact,
				contract.AgentRunFinished{Run: 1, Repository: "acme/api", Outcome: contract.OutcomeNoPR, At: started},
			).
			When(spec.Get("/runs")).
			Then("the status is the words alone").
			ExpectStatus(http.StatusOK).
			ExpectFacts().
			ExpectText(runCell(1, "status"), "no PR").
			ExpectNoElement(runCell(1, "status") + " details")
	})

	f.Run("markup in an explanation is shown, not run", func(s *extensions.Scenario) {
		s.Covers("HISTORY-1.5.3").
			Given(
				startedFact,
				contract.AgentRunFinished{Run: 1, Repository: "acme/api", Outcome: contract.OutcomeNoPR, Explanation: `<script>alert(1)</script><b>bold</b>`, At: started},
			).
			When(spec.Get("/runs")).
			Then("the markup is text in the pre").
			ExpectStatus(http.StatusOK).
			ExpectFacts().
			ExpectText(runCell(1, "status")+" details[data-explanation] > pre", "<script>alert(1)</script><b>bold</b>").
			ExpectNoElement(runCell(1, "status") + " details script").
			ExpectNoElement(runCell(1, "status") + " details b")
	})

	for _, tt := range []struct {
		tokens contract.TokenUsage
		text   string
	}{
		{contract.TokenUsage{Input: 1214346, Cached: 1104640, Output: 9012}, "1.21M in (1.10M cached), 9.0k out"},
		{contract.TokenUsage{Input: 999999, Cached: 0, Output: 999}, "999.9k in (0 cached), 999 out"},
		{contract.TokenUsage{Input: 1000, Cached: 1999, Output: 1000000}, "1.0k in (1.9k cached), 1.00M out"},
	} {
		f.Run("tokens read "+tt.text, func(s *extensions.Scenario) {
			s.Covers("HISTORY-1.6.1", "HISTORY-1.6.2").
				Given(
					startedFact,
					contract.AgentRunFinished{Run: 1, Repository: "acme/api", Outcome: contract.OutcomeNoPR, Tokens: tt.tokens, At: started},
				).
				When(spec.Get("/runs")).
				Then("the tokens cell shows the counts").
				ExpectStatus(http.StatusOK).
				ExpectFacts().
				ExpectText(runCell(1, "tokens"), tt.text)
		})
	}

	f.Run("no tokens for a running run or a run without them", func(s *extensions.Scenario) {
		s.Covers("HISTORY-1.6.3").
			Given(
				startedFact,
				contract.AgentRunFinished{Run: 1, Repository: "acme/api", Outcome: contract.OutcomeFailed, At: started},
				contract.AgentRunStarted{Run: 2, Repository: "acme/api", At: started},
			).
			When(spec.Get("/runs")).
			Then("both tokens cells are empty").
			ExpectStatus(http.StatusOK).
			ExpectFacts().
			ExpectText(runCell(1, "tokens"), "").
			ExpectText(runCell(2, "tokens"), "")
	})

	f.Run("an interrupted run has no known duration", func(s *extensions.Scenario) {
		s.Covers("HISTORY-1.4.4").
			Given(
				startedFact,
				contract.AgentRunFinished{Run: 1, Repository: "acme/api", Outcome: contract.OutcomeInterrupted, At: extensions.At("1999-12-31 23:00")},
			).
			When(spec.Get("/runs")).
			Then("the duration reads unknown").
			ExpectStatus(http.StatusOK).
			ExpectFacts().
			ExpectText(runCell(1, "duration"), "unknown")
	})

	f.Run("a failed run shows no reason", func(s *extensions.Scenario) {
		s.Covers("HISTORY-1.3.6").
			Given(
				startedFact,
				contract.AgentRunFinished{Run: 1, Repository: "acme/api", Outcome: contract.OutcomeFailed, Reason: "the compiler is missing", At: started},
			).
			When(spec.Get("/runs")).
			Then("the row has only its five cells, and the status only the word").
			ExpectStatus(http.StatusOK).
			ExpectFacts().
			ExpectElementCount(`#runs tr[data-run="1"] td`, 5).
			ExpectText(runCell(1, "status"), "failed").
			ExpectBodyWithout("the compiler is missing")
	})

	for _, tt := range []struct {
		name     string
		end      string
		duration string
	}{
		{"a duration under a minute", "1999-12-31 22:00", "under a minute"},
		{"a duration of one minute", "1999-12-31 22:01", "1 min"},
		{"a duration under an hour", "1999-12-31 22:59", "59 min"},
		{"a duration on a whole hour", "1999-12-31 23:00", "1 h"},
		{"a duration with hours and minutes", "1999-12-31 23:05", "1 h 5 min"},
	} {
		f.Run(tt.name, func(s *extensions.Scenario) {
			s.Covers("HISTORY-1.4.3").
				Given(
					startedFact,
					contract.AgentRunFinished{Run: 1, Repository: "acme/api", Outcome: contract.OutcomeNoPR, At: extensions.At(tt.end)},
				).
				When(spec.Get("/runs")).
				Then("it reads "+tt.duration).
				ExpectStatus(http.StatusOK).
				ExpectFacts().
				ExpectText(runCell(1, "duration"), tt.duration)
		})
	}

	f.Run("the repositories page links to the runs", func(s *extensions.Scenario) {
		s.Covers("HISTORY-2.1.1").
			When(spec.Get("/repositories")).
			Then("the link is there").
			ExpectStatus(http.StatusOK).
			ExpectFacts().
			ExpectElement(`a[href="/runs"]`)
	})

	f.Run("the runs page links to the repositories", func(s *extensions.Scenario) {
		s.Covers("HISTORY-2.1.2").
			When(spec.Get("/runs")).
			Then("the link is there").
			ExpectStatus(http.StatusOK).
			ExpectFacts().
			ExpectElement(`a[href="/repositories"]`)
	})

	const livePanel = `#runs-panel[hx-get="/runs/panel"][hx-trigger="runs-changed from:body, every 60s"][hx-swap="outerHTML"]`
	connected := contract.RepositoryConnected{FullName: "acme/api"}
	disconnected := contract.RepositoryDisconnected{FullName: "acme/api"}

	f.Run("the panel alone shows the runs", func(s *extensions.Scenario) {
		s.Covers("HISTORY-3.1.1", "HISTORY-3.1.2", "HISTORY-3.1.4").
			Given(startedFact).
			When(spec.Get("/runs/panel")).
			Then("it has the same row and keeps updating, with no page around it").
			ExpectStatus(http.StatusOK).
			ExpectFacts().
			ExpectElement(livePanel).
			ExpectText(runCell(1, "repository"), "acme/api").
			ExpectNoElement(extensions.WholePage).
			ExpectBodyWithout("EventSource")
	})

	f.Run("the panel alone with no runs", func(s *extensions.Scenario) {
		s.Covers("HISTORY-3.1.1", "HISTORY-3.1.2", "HISTORY-1.1.6").
			When(spec.Get("/runs/panel")).
			Then("it says so and has no rows").
			ExpectStatus(http.StatusOK).
			ExpectFacts().
			ExpectElement(livePanel).
			ExpectBodyContaining("No runs yet").
			ExpectText(`#runs-panel a#runs-repositories[href="/repositories"]`, "Repositories").
			ExpectText(`#runs-panel`, "No runs yet Start a run from Repositories.").
			ExpectNoElement(`#runs-panel table`).
			ExpectElementCount(`#runs tr[data-run]`, 0)
	})

	f.Run("the page holds the live panel", func(s *extensions.Scenario) {
		s.Covers("HISTORY-3.1.2", "HISTORY-3.1.3").
			Given(startedFact).
			When(spec.Get("/runs")).
			Then("the panel updates on a signal and once a minute").
			ExpectStatus(http.StatusOK).
			ExpectFacts().
			ExpectElement(livePanel + ` #runs tr[data-run="1"]`).
			ExpectElement(`#runs-panel[hx-trigger$="every 60s"]`)
	})

	f.Run("the page listens to the stream", func(s *extensions.Scenario) {
		s.Covers("HISTORY-3.3.1", "HISTORY-3.3.2", "HISTORY-3.3.3").
			When(spec.Get("/runs")).
			Then("a signal and each connection fire runs-changed on the body").
			ExpectStatus(http.StatusOK).
			ExpectFacts().
			ExpectBodyContaining(`new EventSource("/runs/events")`).
			ExpectBodyContaining(`document.body.dispatchEvent(new Event("runs-changed"))`).
			ExpectBodyContaining(`.onmessage = runsChanged`).
			ExpectBodyContaining(`.onopen = runsChanged`)
	})

	f.Run("the repositories page does not listen to the stream", func(s *extensions.Scenario) {
		s.Covers("HISTORY-3.3.4").
			When(spec.Get("/repositories")).
			Then("it opens no stream").
			ExpectStatus(http.StatusOK).
			ExpectFacts().
			ExpectBodyWithout("EventSource")
	})

	f.Run("an open stream with no new facts", func(s *extensions.Scenario) {
		s.Covers("HISTORY-3.2.1", "HISTORY-3.2.4", "HISTORY-3.2.7", "HISTORY-3.2.8").
			Given(connected).
			WhenEventStreamsOpen(1).
			Then("the headers are out at once, nothing is sent, and it ends when the client leaves").
			ExpectFacts().
			Expect(s.StreamOpenedAtOnce()).
			Expect(s.StreamsSent(1, extensions.Signals(0))).
			Expect(s.StreamsEnded())
	})

	f.Run("each new fact sends a signal", func(s *extensions.Scenario) {
		s.Covers("HISTORY-3.2.2", "HISTORY-3.2.5").
			WhenEventStreamsOpen(1, []contract.Fact{connected}, []contract.Fact{startedFact}).
			Then("two signals are sent and nothing else").
			ExpectFacts(connected, startedFact).
			Expect(s.StreamsSent(1, extensions.Signals(2)))
	})

	f.Run("a fact unrelated to runs sends a signal too", func(s *extensions.Scenario) {
		s.Covers("HISTORY-3.2.2").
			Given(connected).
			WhenEventStreamsOpen(1, []contract.Fact{disconnected}).
			Then("one signal is sent").
			ExpectFacts(disconnected).
			Expect(s.StreamsSent(1, extensions.Signals(1)))
	})

	f.Run("a fact written while the stream is busy", func(s *extensions.Scenario) {
		s.Covers("HISTORY-3.2.3").
			WhenEventStreamBusyWhileWritten(connected, disconnected).
			Then("another signal follows the last fact").
			ExpectFacts(connected, disconnected).
			Expect(s.StreamsSent(1, extensions.Signals(2)))
	})

	f.Run("every open stream gets the signal", func(s *extensions.Scenario) {
		s.Covers("HISTORY-3.2.6", "HISTORY-3.2.8").
			WhenEventStreamsOpen(2, []contract.Fact{connected}).
			Then("both streams send it, and both end when their clients leave").
			ExpectFacts(connected).
			Expect(s.StreamsSent(2, extensions.Signals(1))).
			Expect(s.StreamsEnded())
	})

	f.RunLaunch("a signal reaches the client over the network", func(s *extensions.Launch) {
		s.GivenGitHubSees("acme/api").
			Covers("HISTORY-3.2.2").
			WhenEventStreamOpenDuring(spec.Post("/repositories").WithForm("repo", "acme/api")).
			Then("connecting a repository sends the signal right away").
			ExpectServing().
			ExpectStreamSent(extensions.Signals(1))
	})

	f.RunLaunch("an open stream does not hold gc back", func(s *extensions.Launch) {
		s.Covers("HISTORY-3.2.9").
			WhenEventStreamOpen().
			Then("gc stops with the client still connected").
			ExpectServing()
	})

	// HISTORY-4. The run page

	ended := extensions.At("1999-12-31 22:41")
	finished := func(f contract.AgentRunFinished) contract.AgentRunFinished {
		f.Run, f.Repository, f.At = 1, "acme/api", ended
		return f
	}
	detail := func(name string) string { return `#run-panel #run-details [data-detail="` + name + `"] dd` }

	for _, path := range []string{"/runs/1", "/runs/1/panel"} {
		f.Run("the PR link at "+path, func(s *extensions.Scenario) {
			s.Covers("HISTORY-4.3.3").
				Given(startedFact, finished(contract.AgentRunFinished{Outcome: contract.OutcomePR, Number: 42})).
				When(spec.Get(path)).
				Then("the link identifies the run and names its PR").
				ExpectStatus(http.StatusOK).
				ExpectFacts().
				ExpectText(detail("pr")+` a#run-pr-1[aria-label="PR #42 in acme/api on GitHub"]`, "PR #42")
		})
	}

	f.Run("the row links to its run page", func(s *extensions.Scenario) {
		s.Covers("HISTORY-1.2.5").
			Given(startedFact).
			When(spec.Get("/runs")).
			Then("the repository opens the run").
			ExpectStatus(http.StatusOK).
			ExpectFacts().
			ExpectText(runCell(1, "repository")+` a[href="/runs/1"]`, "acme/api")
	})

	f.Run("the page of a run with a PR", func(s *extensions.Scenario) {
		s.Covers("HISTORY-4.1.1", "HISTORY-4.1.3", "HISTORY-4.1.4", "HISTORY-4.2.1", "HISTORY-4.2.5").
			Given(startedFact, finished(contract.AgentRunFinished{Outcome: contract.OutcomePR, Number: 42, Tokens: contract.TokenUsage{Input: 1214346, Cached: 9012, Output: 999}})).
			When(spec.Get("/runs/1")).
			Then("it shows how the run went, its tokens in full, and its PR").
			ExpectStatus(http.StatusOK).
			ExpectFacts().
			ExpectElement(`script[src="`+ui.HTMXPath+`"]`).
			ExpectText(`h1`, "Run #1").
			ExpectText(`main a[href="/runs"]`, "Runs").
			ExpectText(detail("status"), "PR #42").
			ExpectText(detail("repository"), "acme/api").
			ExpectText(detail("started"), "1999-12-31 22:00 UTC").
			ExpectText(detail("finished"), "1999-12-31 22:41 UTC").
			ExpectText(detail("duration"), "41 min").
			ExpectText(detail("input"), "1,214,346").
			ExpectText(detail("cached"), "9,012").
			ExpectText(detail("output"), "999").
			ExpectText(detail("pr")+` a[href="https://github.com/acme/api/pull/42"]`, "PR #42").
			ExpectNoElement(`[data-reason]`)
	})

	f.Run("the page of a running run", func(s *extensions.Scenario) {
		s.Covers("HISTORY-4.1.3", "HISTORY-4.1.4", "HISTORY-4.2.5").
			Given(startedFact).
			When(spec.Get("/runs/1")).
			Then("it says running, with no end, tokens, or reason yet").
			ExpectStatus(http.StatusOK).
			ExpectFacts().
			ExpectText(detail("status"), "running").
			ExpectNoElement(`[data-detail="finished"]`).
			ExpectNoElement(`[data-detail="input"]`).
			ExpectNoElement(`[data-detail="pr"]`).
			ExpectNoElement(`[data-reason]`)
	})

	f.Run("the page of a failed run", func(s *extensions.Scenario) {
		s.Covers("HISTORY-4.2.2", "HISTORY-4.2.5").
			Given(startedFact, finished(contract.AgentRunFinished{Outcome: contract.OutcomeFailed, Reason: "the agent failed: exit status 1: <b>429</b> Too Many Requests"})).
			When(spec.Get("/runs/1")).
			Then("the reason is there as text").
			ExpectStatus(http.StatusOK).
			ExpectFacts().
			ExpectText(detail("status"), "failed").
			ExpectText(`pre[data-reason]`, "the agent failed: exit status 1: <b>429</b> Too Many Requests").
			ExpectNoElement(`pre[data-reason] b`)
	})

	f.Run("the page of a failed run from before reasons were kept", func(s *extensions.Scenario) {
		s.Covers("HISTORY-4.2.2").
			Given(startedFact, finished(contract.AgentRunFinished{Outcome: contract.OutcomeFailed})).
			When(spec.Get("/runs/1")).
			Then("it says no reason was kept").
			ExpectStatus(http.StatusOK).
			ExpectFacts().
			ExpectText(`[data-reason]`, "No reason was kept for this run.")
	})

	f.Run("the page of a run without a PR", func(s *extensions.Scenario) {
		s.Covers("HISTORY-4.2.3").
			Given(startedFact, finished(contract.AgentRunFinished{Outcome: contract.OutcomeNoPR, Explanation: "Nothing to clean."})).
			When(spec.Get("/runs/1")).
			Then("the explanation is there").
			ExpectStatus(http.StatusOK).
			ExpectFacts().
			ExpectText(`pre[data-reason]`, "Nothing to clean.")
	})

	for _, tt := range []struct {
		outcome contract.Outcome
		reason  string
	}{
		{contract.OutcomeTimedOut, "The run reached the run limit and was stopped."},
		{contract.OutcomeInterrupted, "gc stopped while the run was working."},
	} {
		f.Run("the page of a run that "+string(tt.outcome), func(s *extensions.Scenario) {
			s.Covers("HISTORY-4.1.3", "HISTORY-4.2.4").
				Given(startedFact, finished(contract.AgentRunFinished{Outcome: tt.outcome})).
				When(spec.Get("/runs/1")).
				Then("it says why the run stopped").
				ExpectStatus(http.StatusOK).
				ExpectFacts().
				ExpectText(detail("status"), string(tt.outcome)).
				ExpectText(`p[data-reason]`, tt.reason).
				ExpectNoElement(`pre[data-reason]`)
		})

		f.Run("the page of a run that "+string(tt.outcome)+" with the agent's last words", func(s *extensions.Scenario) {
			s.Covers("HISTORY-4.2.4").
				Given(startedFact, finished(contract.AgentRunFinished{Outcome: tt.outcome, Reason: "the agent was stopped: Reconnecting... 2/5 (429 Too Many Requests)"})).
				When(spec.Get("/runs/1")).
				Then("what the agent said last is under the sentence").
				ExpectStatus(http.StatusOK).
				ExpectFacts().
				ExpectText(`p[data-reason]`, tt.reason).
				ExpectText(`pre[data-reason]`, "the agent was stopped: Reconnecting... 2/5 (429 Too Many Requests)")
		})
	}

	f.Run("the interrupted run has no end", func(s *extensions.Scenario) {
		s.Covers("HISTORY-4.1.3").
			Given(startedFact, finished(contract.AgentRunFinished{Outcome: contract.OutcomeInterrupted})).
			When(spec.Get("/runs/1")).
			Then("its end and duration are unknown").
			ExpectStatus(http.StatusOK).
			ExpectFacts().
			ExpectNoElement(`[data-detail="finished"]`).
			ExpectText(detail("duration"), "unknown")
	})

	for _, path := range []string{"/runs/2", "/runs/01", "/runs/x", "/runs/2/panel"} {
		f.Run("no run at "+path, func(s *extensions.Scenario) {
			s.Covers("HISTORY-4.1.2").
				Given(startedFact).
				When(spec.Get(path)).
				Then("there is no such run").
				ExpectStatus(http.StatusNotFound).
				ExpectFacts().
				ExpectBodyContaining("No such run")
		})
	}

	const runPanel = `#run-panel[hx-get="/runs/1/panel"][hx-trigger="runs-changed from:body, every 60s"][hx-swap="outerHTML"]`

	f.Run("the run page listens for changes", func(s *extensions.Scenario) {
		s.Covers("HISTORY-4.3.1", "HISTORY-4.3.2", "HISTORY-3.3.4").
			Given(startedFact).
			When(spec.Get("/runs/1")).
			Then("its panel reloads on a signal and each minute").
			ExpectStatus(http.StatusOK).
			ExpectFacts().
			ExpectElement(runPanel).
			ExpectBodyContaining(`new EventSource("/runs/events")`).
			ExpectBodyContaining(`document.body.dispatchEvent(new Event("runs-changed"))`)
	})

	f.Run("the run panel alone", func(s *extensions.Scenario) {
		s.Covers("HISTORY-4.3.1").
			Given(startedFact).
			When(spec.Get("/runs/1/panel")).
			Then("only the panel comes back").
			ExpectStatus(http.StatusOK).
			ExpectFacts().
			ExpectNoElement(extensions.WholePage).
			ExpectElement(runPanel).
			ExpectText(detail("status"), "running")
	})
}
