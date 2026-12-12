package extensions

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Andrew-Sem/gc/framework/journal"
	"github.com/Andrew-Sem/gc/framework/spec"
	"github.com/Andrew-Sem/gc/internal/web"
	"github.com/Andrew-Sem/gc/specs/contract"
)

var (
	PullCreatedAt = At("1999-12-31 10:00")
	PullUpdatedAt = At("1999-12-31 11:00")
	PullMergedAt  = At("1999-12-31 12:00")
)

// PullOnGitHub is a PR as GitHub gives it. Mergeable is "true", "false", or "null".
type PullOnGitHub struct {
	Closed         bool
	Merged         bool
	Draft          bool
	Head           string
	Base           string
	Mergeable      string
	MergeableState string
	UpdatedAt      time.Time
	Unreadable     bool
	Incomplete     bool
	// CheckingReads is how many reads answer with mergeable null before the PR's own values.
	CheckingReads int
}

func OpenPullOnGitHub() PullOnGitHub {
	return PullOnGitHub{Head: "abc123", Base: "main", Mergeable: "true", MergeableState: "clean", UpdatedAt: PullUpdatedAt}
}

// Snapshot is the PrStateChanged that the PR read gives.
func (p PullOnGitHub) Snapshot(repository string, number int) contract.PrStateChanged {
	mergeable := contract.MergeableUnknown
	switch p.Mergeable {
	case "true":
		mergeable = contract.MergeableYes
	case "false":
		mergeable = contract.MergeableNo
	}
	merged := contract.MergedNo
	if p.Merged {
		merged = contract.MergedYes
	}
	return contract.PrStateChanged{
		Number: number, Repository: repository, HeadSHA: p.Head, Base: p.Base, Draft: p.Draft,
		Open: !p.Closed, Merged: merged, Mergeable: mergeable, CreatedAt: PullCreatedAt, UpdatedAt: p.UpdatedAt,
	}
}

type mergeCall struct {
	Repository string
	Number     int
	SHA        string `json:"sha"`
	Method     string `json:"merge_method"`
}

func (s *Scenario) GivenPullOnGitHub(repository string, number int, pull PullOnGitHub) *Scenario {
	s.github.given(func(g *fakeGitHub) {
		if g.pulls == nil {
			g.pulls = map[string]PullOnGitHub{}
		}
		g.pulls[repository+"#"+strconv.Itoa(number)] = pull
	})
	return s
}

func (s *Scenario) GivenRequiredChecks(contexts ...string) *Scenario {
	s.github.given(func(g *fakeGitHub) {
		g.required = contexts
		g.requiredSet = true
	})
	return s
}

func (s *Scenario) GivenRequiredCheckApps(apps ...string) *Scenario {
	s.github.given(func(g *fakeGitHub) {
		g.requiredApps = apps
		g.required = nil
		g.requiredSet = true
	})
	return s
}

func (s *Scenario) GivenCheckRunsOnGitHub(repository, head string, runs ...contract.CheckRun) *Scenario {
	s.github.given(func(g *fakeGitHub) {
		if g.checkRuns == nil {
			g.checkRuns = map[string][]contract.CheckRun{}
		}
		g.checkRuns[repository+"@"+head] = append([]contract.CheckRun{}, runs...)
	})
	return s
}

func (s *Scenario) GivenMoreCheckRunsThanAPage(repository, head string) *Scenario {
	s.github.given(func(g *fakeGitHub) {
		if g.checkRunsBeyondPage == nil {
			g.checkRunsBeyondPage = map[string]bool{}
		}
		g.checkRunsBeyondPage[repository+"@"+head] = true
	})
	return s
}

func (s *Scenario) GivenBaseBranchUnreadable() *Scenario {
	s.github.given(func(g *fakeGitHub) { g.branchUnreadable = true })
	return s
}

func (s *Scenario) GivenGitHubRefusesMerge(status int) *Scenario {
	s.github.given(func(g *fakeGitHub) { g.mergeStatus = status })
	return s
}

func (s *Scenario) GivenMergeHangs() *Scenario {
	s.github.given(func(g *fakeGitHub) { g.mergeHangs = true })
	return s
}

func (s *Scenario) WhenSwept() *Scenario {
	s.WhenAction(func(j *journal.Journal[contract.Fact]) {
		web.Sweep(context.Background(), s.dependencies(j))
	})
	return s
}

func (s *Scenario) WhenSweptWithAnswer(path, body string) *Scenario {
	s.WhenAction(func(j *journal.Journal[contract.Fact]) {
		deps := s.dependencies(j)
		deps.GitHub.Transport = handlerTransport{http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == path {
				fmt.Fprint(w, body)
				return
			}
			s.github.serve(w, r)
		})}
		web.Sweep(context.Background(), deps)
	})
	return s
}

func (s *Scenario) WhenSweptWithChangeDuringChecks(change contract.PrStateChanged) *Scenario {
	s.WhenAction(func(j *journal.Journal[contract.Fact]) {
		deps := s.dependencies(j)
		deps.GitHub.Transport = handlerTransport{http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if strings.HasSuffix(r.URL.Path, "/check-runs") {
				j.Append(change)
			}
			s.github.serve(w, r)
		})}
		web.Sweep(context.Background(), deps)
	})
	return s
}

func (s *Scenario) WhenSweptWithChangeAfter(delay time.Duration, change func()) *Scenario {
	s.WhenAction(func(j *journal.Journal[contract.Fact]) {
		timer := time.AfterFunc(delay, change)
		defer timer.Stop()
		web.Sweep(context.Background(), s.dependencies(j))
	})
	return s
}

func (s *Scenario) GitHubMerged(repository string, number int, sha string) func() spec.Problem {
	return func() spec.Problem {
		want := []mergeCall{{Repository: repository, Number: number, SHA: sha, Method: "squash"}}
		if got := s.github.mergesSoFar(); !slices.Equal(got, want) {
			return githubMerged{want: want, got: got}
		}
		return nil
	}
}

func (s *Scenario) GitHubReadPR(repository string, number, times int) func() spec.Problem {
	return func() spec.Problem {
		s.github.mu.Lock()
		got := s.github.reads[repository+"#"+strconv.Itoa(number)]
		s.github.mu.Unlock()
		if got != times {
			return githubRead{repository: repository, number: number, want: times, got: got}
		}
		return nil
	}
}

type githubRead struct {
	repository        string
	number, want, got int
}

func (p githubRead) String() string {
	return fmt.Sprintf("expected GitHub to be asked for %s#%d %d times, got %d", p.repository, p.number, p.want, p.got)
}

func (s *Scenario) GitHubMergedNothing() func() spec.Problem {
	return func() spec.Problem {
		if got := s.github.mergesSoFar(); len(got) != 0 {
			return githubMerged{got: got}
		}
		return nil
	}
}

type githubMerged struct {
	want, got []mergeCall
}

func (p githubMerged) String() string {
	return fmt.Sprintf("expected GitHub to be asked to merge %+v, got %+v", p.want, p.got)
}

func (g *fakeGitHub) mergesSoFar() []mergeCall {
	g.mu.Lock()
	defer g.mu.Unlock()
	return slices.Clone(g.merges)
}

func (g *fakeGitHub) servePullsAPI(w http.ResponseWriter, r *http.Request, fail func(int, string)) bool {
	rest, _ := strings.CutPrefix(r.URL.Path, "/repos/")
	parts := strings.Split(rest, "/")
	if len(parts) < 4 {
		return false
	}
	repository := parts[0] + "/" + parts[1]
	switch {
	case r.Method == http.MethodGet && parts[2] == "branches" && len(parts) == 4:
		g.serveBranch(w, parts[3], fail)
		return true
	case r.Method == http.MethodGet && parts[2] == "commits" && len(parts) == 5 && parts[4] == "check-runs":
		if r.Header.Get("Authorization") != "Bearer "+fakeChecksToken {
			fail(http.StatusForbidden, "Checks read permission required")
			return true
		}
		return g.serveCheckRuns(w, repository+"@"+parts[3], r.URL.Query().Get("filter") == "all")
	case parts[2] != "pulls":
		return false
	}
	number, err := strconv.Atoi(parts[3])
	if err != nil {
		return false
	}
	key := repository + "#" + parts[3]
	g.mu.Lock()
	pull, known := g.pulls[key]
	g.mu.Unlock()
	switch {
	case !known:
		return false
	case r.Method == http.MethodGet && len(parts) == 4:
		g.mu.Lock()
		if g.reads == nil {
			g.reads = map[string]int{}
		}
		g.reads[key]++
		if g.reads[key] <= pull.CheckingReads {
			pull.Mergeable, pull.MergeableState = "null", "unknown"
		}
		g.mu.Unlock()
		servePull(w, pull, number, fail)
	case r.Method == http.MethodPut && len(parts) == 5 && parts[4] == "merge":
		g.merge(w, r, repository, number, key, fail)
	default:
		return false
	}
	return true
}

func servePull(w http.ResponseWriter, pull PullOnGitHub, number int, fail func(int, string)) {
	if pull.Unreadable {
		fail(http.StatusInternalServerError, "Server Error")
		return
	}
	state := "open"
	if pull.Closed {
		state = "closed"
	}
	fields := map[string]any{
		"number":          number,
		"state":           state,
		"merged":          pull.Merged,
		"draft":           pull.Draft,
		"head":            map[string]string{"sha": pull.Head},
		"base":            map[string]string{"ref": pull.Base},
		"mergeable":       json.RawMessage(pull.Mergeable),
		"mergeable_state": pull.MergeableState,
		"created_at":      PullCreatedAt.Format(time.RFC3339),
		"updated_at":      pull.UpdatedAt.Format(time.RFC3339),
	}
	if pull.Incomplete {
		delete(fields, "head")
	}
	json.NewEncoder(w).Encode(fields)
}

func (g *fakeGitHub) serveBranch(w http.ResponseWriter, name string, fail func(int, string)) {
	g.mu.Lock()
	unreadable, required, apps, set := g.branchUnreadable, g.required, g.requiredApps, g.requiredSet
	g.mu.Unlock()
	if unreadable {
		fail(http.StatusInternalServerError, "Server Error")
		return
	}
	if !set {
		required = []string{"test"}
	}
	checks := []map[string]any{}
	for _, app := range apps {
		checks = append(checks, map[string]any{"context": app, "app_id": 15368})
	}
	if required == nil {
		required = []string{}
	}
	json.NewEncoder(w).Encode(map[string]any{
		"name":      name,
		"protected": len(required)+len(checks) > 0,
		"protection": map[string]any{
			"enabled": len(required)+len(checks) > 0,
			"required_status_checks": map[string]any{
				"enforcement_level": "non_admins",
				"contexts":          required,
				"checks":            checks,
			},
		},
	})
}

func (g *fakeGitHub) merge(w http.ResponseWriter, r *http.Request, repository string, number int, key string, fail func(int, string)) {
	call := mergeCall{Repository: repository, Number: number}
	json.NewDecoder(r.Body).Decode(&call)
	g.mu.Lock()
	g.merges = append(g.merges, call)
	status, hangs := g.mergeStatus, g.mergeHangs
	g.mu.Unlock()
	if hangs {
		g.hang(r)
		return
	}
	if status != 0 {
		fail(status, http.StatusText(status))
		return
	}
	g.mu.Lock()
	pull := g.pulls[key]
	pull.Closed, pull.Merged, pull.UpdatedAt = true, true, PullMergedAt
	g.pulls[key] = pull
	g.mu.Unlock()
	fmt.Fprint(w, `{"merged":true}`)
}

func (g *fakeGitHub) serveCheckRuns(w http.ResponseWriter, key string, all bool) bool {
	g.mu.Lock()
	runs, known := g.checkRuns[key]
	beyond := g.checkRunsBeyondPage[key]
	g.mu.Unlock()
	if !known {
		return false
	}
	list := []map[string]any{}
	seen := map[string]bool{}
	for _, run := range runs {
		if !all && seen[run.Name] {
			continue
		}
		seen[run.Name] = true
		var conclusion, completedAt any
		if run.Conclusion != "" {
			conclusion = run.Conclusion
		}
		if !run.CompletedAt.IsZero() {
			completedAt = run.CompletedAt.Format(time.RFC3339)
		}
		list = append(list, map[string]any{
			"id": run.ID, "name": run.Name, "app": map[string]any{"id": run.AppID}, "head_sha": run.HeadSHA,
			"status": run.Status, "conclusion": conclusion, "started_at": run.StartedAt.Format(time.RFC3339),
			"completed_at": completedAt,
		})
	}
	total := len(list)
	if beyond {
		total += 100
	}
	json.NewEncoder(w).Encode(map[string]any{"total_count": total, "check_runs": list})
	return true
}
