package extensions

import (
	"context"
	"net"
	"net/http"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Andrew-Sem/gc/framework/spec"
	"github.com/Andrew-Sem/gc/specs/contract"
)

func TestSlowApprovalWorksWithMutexAndCatchesUnsynchronizedDisconnect(t *testing.T) {
	serveWith := func(serialized bool) func(context.Context, net.Listener, contract.Dependencies) error {
		return func(ctx context.Context, listener net.Listener, deps contract.Dependencies) error {
			var mu sync.Mutex
			server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if serialized {
					mu.Lock()
					defer mu.Unlock()
				}
				deps.Journal.Append(contract.RepositoryDisconnected{FullName: "acme/api"})
				w.WriteHeader(http.StatusOK)
			})}
			stop := context.AfterFunc(ctx, func() { server.Close() })
			defer stop()
			var wg sync.WaitGroup
			wg.Go(func() {
				time.Sleep(time.Minute)
				if serialized {
					mu.Lock()
					defer mu.Unlock()
				}
				deps.Journal.Append(contract.AdmissionApproved{Repository: "acme/api"})
				deps.Journal.Append(contract.AgentRunStarted{Run: 1, Repository: "acme/api", At: time.Now().UTC()})
			})
			err := server.Serve(listener)
			wg.Wait()
			return err
		}
	}

	t.Run("sync.Mutex does not freeze synctest", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			at1500 := At("2000-01-01 15:00")
			s := newScenario(&spec.Scenario[contract.Fact]{})
			s.whenRunning("14:59", 2*time.Minute, running{
				agent:         s.agent,
				approvalDelay: 2 * time.Second,
				requestAt:     "15:00:01",
				request:       spec.Post("/repositories/acme/api/disconnect"),
				serve:         serveWith(true),
			}).ExpectFacts(
				contract.AdmissionApproved{Repository: "acme/api"},
				contract.AgentRunStarted{Run: 1, Repository: "acme/api", At: at1500.Add(2 * time.Second)},
				contract.RepositoryDisconnected{FullName: "acme/api"},
			)
			if problems := s.Run(nil); len(problems) != 0 {
				t.Fatalf("unexpected problems: %v", problems)
			}
		})
	})

	t.Run("unsynchronized disconnect still fails", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			at1500 := At("2000-01-01 15:00")
			s := newScenario(&spec.Scenario[contract.Fact]{})
			s.whenRunning("14:59", 2*time.Minute, running{
				agent:         s.agent,
				approvalDelay: 2 * time.Second,
				requestAt:     "15:00:01",
				request:       spec.Post("/repositories/acme/api/disconnect"),
				serve:         serveWith(false),
			}).ExpectFacts(
				contract.AdmissionApproved{Repository: "acme/api"},
				contract.AgentRunStarted{Run: 1, Repository: "acme/api", At: at1500.Add(2 * time.Second)},
				contract.RepositoryDisconnected{FullName: "acme/api"},
			)
			if problems := s.Run(nil); len(problems) == 0 {
				t.Fatal("expected unsynchronized disconnect to fail fact order check")
			}
		})
	})
}
