package contract

import "time"

type Fact interface {
	fact()
}

type RepositoryConnected struct {
	FullName string
}

type RepositoryDisconnected struct {
	FullName string
}

type PrCreated struct {
	Number     int
	Repository string
}

type Mergeable string

const (
	MergeableYes     Mergeable = "yes"
	MergeableNo      Mergeable = "no"
	MergeableUnknown Mergeable = "unknown"
)

type Merged string

const (
	MergedYes Merged = "yes"
	MergedNo  Merged = "no"
)

type PrStateChanged struct {
	Number     int
	Repository string
	HeadSHA    string
	Base       string
	Draft      bool
	Open       bool
	Merged     Merged
	Mergeable  Mergeable
	CreatedAt  time.Time
	UpdatedAt  time.Time
}

type CheckRun struct {
	ID          int64
	Name        string
	AppID       int64
	HeadSHA     string
	Status      string
	Conclusion  string
	StartedAt   time.Time
	CompletedAt time.Time
}

type CheckRunStateChanged struct {
	Repository string
	Number     int
	CheckRun   CheckRun
}

type RequiredCheck struct {
	Name  string
	AppID int64
}

type RequiredChecksObserved struct {
	Repository string
	Number     int
	HeadSHA    string
	Required   []RequiredCheck
}

type RepositorySettingsChanged struct {
	Repository          string
	Pace                int
	Limit               int
	Merge               bool
	ReportInDescription bool
	At                  time.Time
}

type SweepRequested struct {
	Repository string
}

type RunRequested struct {
	Repository string
}

type AdmissionApproved struct {
	Repository          string
	OpenAIBaseURL       string
	Model               string
	Reasoning           string
	ReportInDescription bool
}

type SettingsChanged struct {
	OpenAIBaseURL string
	Model         string
	Reasoning     string
	At            time.Time
}

type LoginSaved struct {
	At time.Time
}

type GitHubAppCreated struct {
	AppID string
	Slug  string
	At    time.Time
}

type GitHubAppInstalled struct {
	At time.Time
}

type OpenAIKeySaved struct {
	At time.Time
}

type AdmissionDeclined struct {
	Repository string
	Open       int
	Limit      int
	Running    int
}

type MergeApproved struct {
	Repository string
	Number     int
	HeadSHA    string
}

type MergeDeclined struct {
	Repository string
	Number     int
	Reason     string
}

type MergeFailed struct {
	Repository string
	Number     int
	Reason     string
}

type Outcome string

const (
	OutcomePR       Outcome = "PR"
	OutcomeNoPR     Outcome = "no PR"
	OutcomeFailed   Outcome = "failed"
	OutcomeTimedOut Outcome = "timed out"

	OutcomeInterrupted Outcome = "interrupted"
)

type AgentRunStarted struct {
	Run        int
	Repository string
	At         time.Time
}

type AgentRunFinished struct {
	Run         int
	Repository  string
	Outcome     Outcome
	Number      int
	Explanation string
	// Reason is why a failed run failed.
	Reason string
	Tokens TokenUsage
	At     time.Time
}

func (RepositoryConnected) fact()       {}
func (RepositoryDisconnected) fact()    {}
func (PrCreated) fact()                 {}
func (RunRequested) fact()              {}
func (RepositorySettingsChanged) fact() {}
func (PrStateChanged) fact()            {}
func (AdmissionApproved) fact()         {}
func (AdmissionDeclined) fact()         {}
func (AgentRunStarted) fact()           {}
func (AgentRunFinished) fact()          {}
func (MergeApproved) fact()             {}
func (MergeDeclined) fact()             {}
func (MergeFailed) fact()               {}
func (SweepRequested) fact()            {}
func (CheckRunStateChanged) fact()      {}
func (RequiredChecksObserved) fact()    {}
func (SettingsChanged) fact()           {}
func (LoginSaved) fact()                {}
func (GitHubAppCreated) fact()          {}
func (GitHubAppInstalled) fact()        {}
func (OpenAIKeySaved) fact()            {}
