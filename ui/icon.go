package ui

import (
	"embed"
	"strings"
)

// Lucide icons (ISC), the set shadcn/ui uses. To add one, copy its SVG from lucide-static
// into icons/ without the license comment, class, width and height, and name it here.

//go:embed icons/*.svg
var iconFiles embed.FS

type IconName string

const (
	IconPlay             IconName = "play"
	IconSweep            IconName = "brush-cleaning"
	IconDisconnect       IconName = "unplug"
	IconSettings         IconName = "settings"
	IconPlus             IconName = "plus"
	IconRepositories     IconName = "folder-git-2"
	IconRuns             IconName = "history"
	IconPullRequest      IconName = "git-pull-request"
	IconInstanceSettings IconName = "sliders-horizontal"
	IconExternal         IconName = "external-link"
	IconCheck            IconName = "check"
	IconCross            IconName = "x"
	IconClock            IconName = "clock"
	IconAlert            IconName = "circle-alert"
	IconCircleCheck      IconName = "circle-check"
	IconInfo             IconName = "info"
	IconSpinner          IconName = "loader-circle"
	IconLogo             IconName = "recycle"
	IconSetup            IconName = "list-checks"
	IconCircle           IconName = "circle"
	IconBack             IconName = "arrow-left"
	IconNext             IconName = "arrow-right"
	IconSignOut          IconName = "log-out"
	IconChevronDown      IconName = "chevron-down"
)

var icons = map[IconName]string{}

func init() {
	for _, name := range []IconName{
		IconPlay, IconSweep, IconDisconnect, IconSettings, IconPlus, IconRepositories, IconRuns,
		IconPullRequest, IconInstanceSettings, IconExternal, IconCheck, IconCross, IconClock,
		IconAlert, IconCircleCheck, IconInfo, IconSpinner, IconLogo, IconSetup, IconCircle,
		IconBack, IconNext, IconSignOut, IconChevronDown,
	} {
		svg, err := iconFiles.ReadFile("icons/" + string(name) + ".svg")
		if err != nil {
			panic("ui: no icon " + string(name))
		}
		icons[name] = strings.TrimSpace(string(svg))
	}
}

func iconSVG(name IconName, class string) string {
	return strings.Replace(icons[name], "<svg", `<svg aria-hidden="true" class="`+class+`"`, 1)
}
