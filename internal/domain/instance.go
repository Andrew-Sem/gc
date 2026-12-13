package domain

import (
	"net/url"
	"slices"
	"strings"
	"unicode"

	"github.com/Andrew-Sem/gc/specs/contract"
)

type InstanceSettings struct {
	OpenAIBaseURL string
	Model         string
	Reasoning     string
}

const DefaultModel = "gpt-6.2-sol"

var validReasoningEfforts = []string{"", "none", "minimal", "low", "medium", "high", "xhigh", "max"}

func NormalizeBaseURL(submitted string) (string, bool) {
	trimmed := strings.TrimSpace(submitted)
	if trimmed == "" {
		return "", true
	}
	if strings.ContainsAny(trimmed, "?#") {
		return trimmed, false
	}
	parsed, err := url.Parse(trimmed)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" || parsed.User != nil {
		return trimmed, false
	}
	return parsed.Scheme + "://" + strings.ToLower(parsed.Host) + strings.TrimRight(parsed.EscapedPath(), "/"), true
}

func NormalizeModel(submitted string) (string, bool) {
	trimmed := strings.TrimSpace(submitted)
	if strings.HasPrefix(trimmed, "-") {
		return submitted, false
	}
	for _, r := range trimmed {
		if unicode.IsSpace(r) || unicode.IsControl(r) {
			return submitted, false
		}
	}
	return trimmed, true
}

func NormalizeReasoning(submitted string) (string, bool) {
	normalized := strings.ToLower(strings.TrimSpace(submitted))
	if !slices.Contains(validReasoningEfforts, normalized) {
		return submitted, false
	}
	return normalized, true
}

func InstanceSettingsOf(facts []contract.Fact) InstanceSettings {
	var value InstanceSettings
	for _, f := range facts {
		if changed, ok := f.(contract.SettingsChanged); ok {
			value = InstanceSettings{
				OpenAIBaseURL: changed.OpenAIBaseURL,
				Model:         changed.Model,
				Reasoning:     changed.Reasoning,
			}
		}
	}
	return value
}

func OpenAIBaseURL(facts []contract.Fact) string {
	return InstanceSettingsOf(facts).OpenAIBaseURL
}
