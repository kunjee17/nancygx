package nancygx_test

import (
	"context"
	"errors"
	"fmt"
	nancy "github.com/kunjee17/nancygx"
	"github.com/kunjee17/nancygx/nancytest"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

type budgetService struct{ ctx context.Context }

func TestAdmissionPublicAndNativeDeadline(t *testing.T) {
	for _, native := range []bool{false, true} {
		cleaned := make(chan bool, 1)
		n, err := nancy.New("/").Configure(nancy.WithConfig(nancy.AdmissionConfig{MaxConcurrent: 1, RequestTimeout: time.Millisecond}))
		if err != nil {
			t.Fatal(err)
		}
		n, err = n.ConfigureDependencies(nancy.WithDependency[*budgetService](nancy.PerRequest, func(s *nancy.Scope) (*budgetService, error) {
			ctx := s.Context()
			err := s.DeferCleanup(func(ctx context.Context) error { cleaned <- ctx.Err() == context.DeadlineExceeded; return nil })
			return &budgetService{ctx}, err
		}))
		if err != nil {
			t.Fatal(err)
		}
		n = n.Get("/", func(c *nancy.Context) (string, error) {
			s, err := nancy.Resolve[*budgetService](c)
			if err != nil {
				return "", err
			}
			<-s.ctx.Done()
			return "", s.ctx.Err()
		})
		a, err := n.Build(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		if native {
			server := httptest.NewServer(a)
			r, err := http.Get(server.URL)
			if err != nil {
				t.Fatal(err)
			}
			body, err := io.ReadAll(r.Body)
			r.Body.Close()
			server.Close()
			if err != nil || r.StatusCode != 504 || len(body) != 0 {
				t.Fatal(r.StatusCode, string(body), err)
			}
		} else {
			r, err := nancytest.New(a).Request("GET", "/").Do()
			if err != nil || r.Response.StatusCode != 504 || len(r.Body) != 0 {
				t.Fatal(r, err)
			}
		}
		if !<-cleaned {
			t.Fatal("cleanup context not canceled")
		}
		a.Close()
	}
}

func TestPublicShutdownOwnsPendingStartup(t *testing.T) {
	for _, deadline := range []bool{false, true} {
		t.Run(fmt.Sprint(deadline), func(t *testing.T) {
			published := make(chan *nancy.Application, 1)
			release, cleaned := make(chan struct{}), make(chan struct{}, 2)
			canceled := make(chan struct{})
			later := make(chan struct{}, 1)
			n := nancy.New("/").WithStartup("pending", func(ctx context.Context, a *nancy.Application) error {
				a.DeferCleanup(func(context.Context) error { cleaned <- struct{}{}; return nil })
				published <- a
				if deadline {
					<-ctx.Done()
					close(canceled)
				}
				<-release
				select {
				case <-cleaned:
					t.Error("cleanup during startup")
				default:
				}
				return nil
			}).WithStartup("later", func(context.Context, *nancy.Application) error { later <- struct{}{}; return nil })
			done := make(chan error, 1)
			go func() {
				a, err := n.Build(context.Background())
				if a != nil {
					t.Error("Build returned stopped application")
				}
				done <- err
			}()
			a := <-published
			shutdown := make(chan error, 1)
			if deadline {
				ctx, cancel := context.WithTimeout(context.Background(), time.Millisecond)
				defer cancel()
				if err := a.Shutdown(ctx); !errors.Is(err, context.DeadlineExceeded) {
					t.Error(err)
				}
				select {
				case <-canceled:
				case <-time.After(time.Second):
					t.Error("startup context not canceled")
				}
			} else {
				stopping := make(chan struct{})
				go func() { close(stopping); shutdown <- a.Shutdown(context.Background()) }()
				<-stopping
				// A canceled drain is a synchronous public stopping-state barrier.
				barrier, cancel := context.WithCancel(context.Background())
				cancel()
				if err := a.Shutdown(barrier); !errors.Is(err, context.Canceled) {
					t.Error(err)
				}
				select {
				case err := <-shutdown:
					t.Error("shutdown returned during startup", err)
				default:
				}
			}
			select {
			case <-cleaned:
				t.Error("early cleanup")
			default:
			}
			close(release)
			select {
			case err := <-done:
				if !errors.Is(err, nancy.ErrApplicationStartup) || !errors.Is(err, nancy.ErrApplicationClosed) {
					t.Error(err)
				}
			case <-time.After(time.Second):
				t.Fatal("Build did not release startup ownership")
			}
			if !deadline {
				select {
				case err := <-shutdown:
					if err != nil {
						t.Error(err)
					}
				case <-time.After(time.Second):
					t.Fatal("background shutdown did not drain")
				}
			}
			if err := a.Shutdown(context.Background()); err != nil {
				t.Error(err)
			}
			select {
			case <-cleaned:
			case <-time.After(time.Second):
				t.Fatal("cleanup missing")
			}
			if err := a.Close(); err != nil {
				t.Error(err)
			}
			select {
			case <-cleaned:
				t.Error("duplicate cleanup")
			default:
			}
			select {
			case <-later:
				t.Error("later startup ran")
			default:
			}
			if a.Ready() {
				t.Error("stopped application ready")
			}
		})
	}
}

func TestPublicMatchingCancellationCustomOnError(t *testing.T) {
	cause := errors.New("client canceled")
	ctx, cancel := context.WithCancelCause(context.Background())
	n := nancy.New("/").Get("/", func(c *nancy.Context) (string, error) {
		cancel(cause)
		return "", errors.Join(errors.New("other"), fmt.Errorf("wrapped: %w", context.Cause(c.Request.Context())))
	}).WithApplicationPipelines(nancy.Pipelines{OnError: nancy.Pipeline[nancy.ErrorHandler]{}.Add("custom", func(*nancy.Context, *nancy.ExecutionError) (*nancy.Response, error) {
		r := nancy.Text("matching custom").WithStatus(418)
		return &r, nil
	})})
	a, err := n.Build(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	w := httptest.NewRecorder()
	a.ServeHTTP(w, httptest.NewRequest("GET", "/", nil).WithContext(ctx))
	if w.Code != 418 || w.Body.String() != "matching custom" {
		t.Fatal(w.Code, w.Body.String())
	}
}

// Constructors may retain their Scope context for owned service work.
func TestPublicSingletonConstructorContextLifetime(t *testing.T) {
	var captured context.Context
	n, err := nancy.New("/").ConfigureDependencies(nancy.WithDependency[*budgetService](nancy.Singleton, func(s *nancy.Scope) (*budgetService, error) {
		captured = s.Context()
		return &budgetService{captured}, nil
	}))
	if err != nil {
		t.Fatal(err)
	}
	n = n.Get("/", func(c *nancy.Context) (string, error) {
		service, err := nancy.Resolve[*budgetService](c)
		if err != nil {
			return "", err
		}
		return "service live", service.ctx.Err()
	})
	a, err := n.Build(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	if captured == nil || captured.Err() != nil {
		t.Fatalf("constructor context after Build: %v", captured)
	}
	w := httptest.NewRecorder()
	a.ServeHTTP(w, httptest.NewRequest("GET", "/", nil))
	if w.Code != 200 || w.Body.String() != "service live" {
		t.Fatal(w.Code, w.Body.String())
	}
	if err := a.Close(); err != nil {
		t.Fatal(err)
	}
	select {
	case <-captured.Done():
	case <-time.After(time.Second):
		t.Fatal("Close did not cancel constructor context")
	}
}
