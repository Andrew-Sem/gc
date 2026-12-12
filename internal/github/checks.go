package github

import (
	"context"
	"fmt"
	"time"

	"github.com/Andrew-Sem/gc/specs/contract"
)

const checkRunsPage = 100

type CheckRun struct {
	ID   *int64  `json:"id"`
	Name *string `json:"name"`
	App  *struct {
		ID *int64 `json:"id"`
	} `json:"app"`
	HeadSHA     *string    `json:"head_sha"`
	Status      *string    `json:"status"`
	Conclusion  *string    `json:"conclusion"`
	StartedAt   *time.Time `json:"started_at"`
	CompletedAt *time.Time `json:"completed_at"`
}

func (r CheckRun) Snapshot() (contract.CheckRun, bool) {
	if r.ID == nil || r.Name == nil || *r.Name == "" || r.App == nil || r.App.ID == nil ||
		r.HeadSHA == nil || *r.HeadSHA == "" || r.Status == nil || *r.Status == "" || r.StartedAt == nil {
		return contract.CheckRun{}, false
	}
	run := contract.CheckRun{
		ID: *r.ID, Name: *r.Name, AppID: *r.App.ID, HeadSHA: *r.HeadSHA, Status: *r.Status,
		StartedAt: r.StartedAt.UTC(),
	}
	if r.Conclusion != nil {
		run.Conclusion = *r.Conclusion
	}
	if r.CompletedAt != nil {
		run.CompletedAt = r.CompletedAt.UTC()
	}
	return run, true
}

func (c *Client) RequiredChecks(ctx context.Context, fullName, token, branch string) ([]contract.RequiredCheck, error) {
	var answer struct {
		Name       string `json:"name"`
		Protection struct {
			RequiredStatusChecks struct {
				Contexts []string `json:"contexts"`
				Checks   []struct {
					Context string `json:"context"`
					AppID   *int64 `json:"app_id"`
				} `json:"checks"`
			} `json:"required_status_checks"`
		} `json:"protection"`
	}
	if err := c.get(ctx, c.repositoryURL(fullName)+"/branches/"+escapeBranch(branch), token, &answer); err != nil {
		return nil, err
	}
	if answer.Name != branch {
		return nil, fmt.Errorf("%w: missing requested base branch", ErrFailed)
	}
	required := []contract.RequiredCheck{}
	checks := answer.Protection.RequiredStatusChecks
	named := make(map[string]bool, len(checks.Checks))
	for _, check := range checks.Checks {
		if check.Context == "" {
			return nil, fmt.Errorf("%w: unnamed required check", ErrFailed)
		}
		appID := int64(0)
		if check.AppID != nil && *check.AppID > 0 {
			appID = *check.AppID
		}
		required = append(required, contract.RequiredCheck{Name: check.Context, AppID: appID})
		named[check.Context] = true
	}
	for _, name := range checks.Contexts {
		if name == "" {
			return nil, fmt.Errorf("%w: unnamed required context", ErrFailed)
		}
		if !named[name] {
			required = append(required, contract.RequiredCheck{Name: name})
		}
	}
	return required, nil
}

func (c *Client) CheckRuns(ctx context.Context, fullName, token, head string) ([]contract.CheckRun, error) {
	var answer struct {
		TotalCount *int       `json:"total_count"`
		CheckRuns  []CheckRun `json:"check_runs"`
	}
	endpoint := fmt.Sprintf("%s/commits/%s/check-runs?per_page=%d&filter=all", c.repositoryURL(fullName), escapeBranch(head), checkRunsPage)
	if err := c.get(ctx, endpoint, token, &answer); err != nil {
		return nil, err
	}
	if answer.TotalCount == nil || answer.CheckRuns == nil || *answer.TotalCount != len(answer.CheckRuns) {
		return nil, fmt.Errorf("%w: incomplete check runs page", ErrFailed)
	}
	runs := []contract.CheckRun{}
	for _, raw := range answer.CheckRuns {
		run, complete := raw.Snapshot()
		if !complete || run.HeadSHA != head {
			return nil, fmt.Errorf("%w: invalid check run for this head", ErrFailed)
		}
		runs = append(runs, run)
	}
	return runs, nil
}
