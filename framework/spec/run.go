package spec

import (
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/Andrew-Sem/gc/framework/journal"
)

func factList[F any](facts ...F) string {
	var parts []string
	for _, f := range facts {
		parts = append(parts, fmt.Sprintf("%T%+v", f, f))
	}
	return "[" + strings.Join(parts, ", ") + "]"
}

type Problem interface {
	String() string
}

type statusMismatch struct {
	expected, got int
}

func (p statusMismatch) String() string {
	return fmt.Sprintf("expected status %d, got %d", p.expected, p.got)
}

type factsMismatch[F any] struct {
	expected, got []F
}

func (p factsMismatch[F]) String() string {
	return fmt.Sprintf("expected facts %s, got %s", factList(p.expected...), factList(p.got...))
}

type headerMismatch struct {
	name, expected, got string
}

func (p headerMismatch) String() string {
	return fmt.Sprintf("expected the header %s to be %q, got %q", p.name, p.expected, p.got)
}

type bodyMissing struct {
	text string
	got  string
}

func (p bodyMissing) String() string {
	return fmt.Sprintf("expected the response to contain %q, got %q", p.text, p.got)
}

type bodyContains struct {
	text string
	got  string
}

func (p bodyContains) String() string {
	return fmt.Sprintf("expected the response not to contain %q, got %q", p.text, p.got)
}

type callCountMismatch struct {
	method string
	got    int
}

func (p callCountMismatch) String() string {
	return fmt.Sprintf("expected one %s call, got %d", p.method, p.got)
}

type requestBeforeAction struct{}

func (requestBeforeAction) String() string {
	return "expected no GivenRequest: an action has no application to send it to"
}

type noResponse struct{}

func (noResponse) String() string {
	return "expected no ExpectStatus or body and element checks: an action has no response"
}

func (s *Scenario[F]) shapeProblems() []Problem {
	calls := []struct {
		method string
		count  int
	}{
		{"When", s.whenCalls},
		{"ExpectStatus", s.statusCalls},
		{"ExpectFacts", s.factsCalls},
	}
	var problems []Problem
	for _, c := range calls {
		if c.method == "ExpectStatus" && s.action != nil {
			continue
		}
		if c.count != 1 {
			problems = append(problems, callCountMismatch{method: c.method, got: c.count})
		}
	}
	if s.action != nil && len(s.requests) > 0 {
		problems = append(problems, requestBeforeAction{})
	}
	if s.action != nil && s.statusCalls+len(s.elements)+len(s.noElements)+len(s.texts)+len(s.counts)+len(s.bodyTexts)+len(s.absentText) > 0 {
		problems = append(problems, noResponse{})
	}
	return problems
}

func (s *Scenario[F]) Run(newApp func(*journal.Journal[F]) http.Handler) []Problem {
	if problems := s.shapeProblems(); len(problems) > 0 {
		return problems
	}

	var problems []Problem
	j := &journal.Journal[F]{}
	j.Append(s.given...)
	before := len(j.Facts())

	if s.action != nil {
		s.action(j)
		if written := j.Facts()[before:]; !sameFacts(written, s.expected) {
			problems = append(problems, factsMismatch[F]{expected: s.expected, got: written})
		}
		for _, check := range s.checks {
			if p := check(); p != nil {
				problems = append(problems, p)
			}
		}
		return problems
	}

	app := newApp(j)
	for _, request := range s.requests {
		app.ServeHTTP(httptest.NewRecorder(), request.httpRequest())
	}
	before = len(j.Facts())

	response := httptest.NewRecorder()
	app.ServeHTTP(response, s.request.httpRequest())

	if response.Code != s.status {
		problems = append(problems, statusMismatch{expected: s.status, got: response.Code})
	}

	written := j.Facts()[before:]
	if !sameFacts(written, s.expected) {
		problems = append(problems, factsMismatch[F]{expected: s.expected, got: written})
	}

	for _, name := range slices.Sorted(maps.Keys(s.headers)) {
		if got := response.Header().Get(name); got != s.headers[name] {
			problems = append(problems, headerMismatch{name: name, expected: s.headers[name], got: got})
		}
	}

	for _, text := range s.bodyTexts {
		if !strings.Contains(response.Body.String(), text) {
			problems = append(problems, bodyMissing{text: text, got: response.Body.String()})
		}
	}

	for _, text := range s.absentText {
		if strings.Contains(response.Body.String(), text) {
			problems = append(problems, bodyContains{text: text, got: response.Body.String()})
		}
	}

	for _, check := range s.checks {
		if p := check(); p != nil {
			problems = append(problems, p)
		}
	}

	if len(s.elements) > 0 || len(s.noElements) > 0 || len(s.texts) > 0 || len(s.counts) > 0 {
		problems = append(problems, elementProblems(response.Body.String(), s.elements, s.noElements, s.texts, s.counts)...)
	}
	return problems
}

var timeType = reflect.TypeFor[time.Time]()

func sameFacts[F any](got, want []F) bool {
	return slices.EqualFunc(got, want, func(a, b F) bool {
		return equalValue(reflect.ValueOf(a), reflect.ValueOf(b))
	})
}

func equalValue(a, b reflect.Value) bool {
	if !a.IsValid() || !b.IsValid() {
		return a.IsValid() == b.IsValid()
	}
	if a.Type() != b.Type() {
		return false
	}
	if a.Type() == timeType && a.CanInterface() {
		return a.Interface().(time.Time).Equal(b.Interface().(time.Time))
	}
	switch a.Kind() {
	case reflect.Interface, reflect.Pointer:
		if a.IsNil() || b.IsNil() {
			return a.IsNil() == b.IsNil()
		}
		return equalValue(a.Elem(), b.Elem())
	case reflect.Struct:
		for i := range a.NumField() {
			if !equalValue(a.Field(i), b.Field(i)) {
				return false
			}
		}
		return true
	case reflect.Slice:
		if a.IsNil() != b.IsNil() || a.Len() != b.Len() {
			return false
		}
		for i := range a.Len() {
			if !equalValue(a.Index(i), b.Index(i)) {
				return false
			}
		}
		return true
	case reflect.Array:
		for i := range a.Len() {
			if !equalValue(a.Index(i), b.Index(i)) {
				return false
			}
		}
		return true
	case reflect.Map:
		if a.IsNil() != b.IsNil() || a.Len() != b.Len() {
			return false
		}
		for _, k := range a.MapKeys() {
			bv := b.MapIndex(k)
			if !bv.IsValid() || !equalValue(a.MapIndex(k), bv) {
				return false
			}
		}
		return true
	default:
		if a.CanInterface() {
			return reflect.DeepEqual(a.Interface(), b.Interface())
		}
		return a.Equal(b)
	}
}
