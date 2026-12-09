package web

import (
	"net/http"
	"slices"
	"strconv"
	"time"

	"github.com/Andrew-Sem/gc/internal/domain"
	"github.com/a-h/templ"
)

func (s *server) runPage(w http.ResponseWriter, r *http.Request) {
	s.renderRun(w, r, runView)
}

func (s *server) runPanel(w http.ResponseWriter, r *http.Request) {
	s.renderRun(w, r, runPanel)
}

func (s *server) renderRun(w http.ResponseWriter, r *http.Request, view func(domain.Run, time.Time) templ.Component) {
	run, found := s.findRun(r.PathValue("number"))
	if !found {
		http.Error(w, "No such run", http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := view(run, time.Now()).Render(r.Context(), w); err != nil {
		http.Error(w, "cannot render the page", http.StatusInternalServerError)
	}
}

func (s *server) findRun(number string) (domain.Run, bool) {
	n, err := strconv.Atoi(number)
	if err != nil || strconv.Itoa(n) != number {
		return domain.Run{}, false
	}
	runs := domain.Runs(s.journal.Facts())
	i := slices.IndexFunc(runs, func(run domain.Run) bool { return run.Number == n })
	if i < 0 {
		return domain.Run{}, false
	}
	return runs[i], true
}

func runPagePath(number int) string {
	return "/runs/" + strconv.Itoa(number)
}

// fullCount writes a count in full with a comma every three digits.
func fullCount(n int) string {
	digits := strconv.Itoa(n)
	var out []byte
	for i := range len(digits) {
		if i > 0 && (len(digits)-i)%3 == 0 {
			out = append(out, ',')
		}
		out = append(out, digits[i])
	}
	return string(out)
}
