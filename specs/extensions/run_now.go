package extensions

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/andybalholm/cascadia"
	"golang.org/x/net/html"

	"github.com/Andrew-Sem/gc/framework/spec"
	"github.com/Andrew-Sem/gc/internal/store"
)

const (
	runEndLimit  = 20 * time.Second
	decisionWait = 200 * time.Millisecond
)

func (l *Launch) ThenAWhilePasses() *Launch {
	l.pause = decisionWait
	return l
}

func (l *Launch) ThenTheRunEnds() *Launch {
	l.waitRun = true
	return l
}

func (l *Launch) ExpectJournalKinds(kinds ...string) *Launch {
	l.journalKinds = kinds
	return l
}

func (l *Launch) waitRunEnd() []spec.Problem {
	deadline := time.Now().Add(runEndLimit)
	for time.Now().Before(deadline) {
		resp, err := operatorGet("http://" + l.addr + "/runs/panel")
		if err == nil {
			page, err := html.Parse(resp.Body)
			resp.Body.Close()
			if err == nil && runsEnded(page) {
				return nil
			}
		}
		time.Sleep(100 * time.Millisecond)
	}
	return []spec.Problem{launchProblem(fmt.Sprintf("expected the run to end within %s", runEndLimit))}
}

var runStatus = cascadia.MustCompile(`#runs tr[data-run] td[data-cell="status"]`)

func runsEnded(page *html.Node) bool {
	statuses := cascadia.QueryAll(page, runStatus)
	for _, status := range statuses {
		if strings.Join(strings.Fields(nodeText(status)), " ") == "running" {
			return false
		}
	}
	return len(statuses) > 0
}

func nodeText(n *html.Node) string {
	if n.Type == html.TextNode {
		return n.Data
	}
	var text strings.Builder
	for child := n.FirstChild; child != nil; child = child.NextSibling {
		text.WriteString(nodeText(child))
	}
	return text.String()
}

func (l *Launch) journalKindProblems() []spec.Problem {
	journal, err := store.Open(l.path, func(err error) { panic(err) })
	if err != nil {
		return []spec.Problem{launchProblem(fmt.Sprintf("cannot open the journal file: %v", err))}
	}
	defer journal.Close()
	var got []string
	for _, fact := range journal.Facts() {
		got = append(got, reflect.TypeOf(fact).Name())
	}
	if !slices.Equal(got, l.journalKinds) {
		return []spec.Problem{launchProblem(fmt.Sprintf("expected the journal to hold %v, got %v", l.journalKinds, got))}
	}
	return nil
}
