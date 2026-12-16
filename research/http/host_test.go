package researchhttp_test

import (
	"bufio"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/go-chi/chi/v5"
)

func TestHostBoundary(t *testing.T) {
	for _, candidate := range []struct {
		name string
		host func(app404, capabilities, downstream http.HandlerFunc) http.Handler
	}{
		{"net-http", serveMuxHost},
		{"chi", chiHost},
		{"gin", ginHost},
	} {
		t.Run(candidate.name, func(t *testing.T) {
			calls := 0
			capabilities := func(w http.ResponseWriter, _ *http.Request) {
				controller := http.NewResponseController(w)
				if err := controller.SetWriteDeadline(time.Time{}); !errors.Is(err, errProbeDeadline) {
					t.Errorf("SetWriteDeadline error = %v, want probe sentinel", err)
				}
				if _, _, err := controller.Hijack(); !errors.Is(err, errProbeHijack) {
					t.Errorf("Hijack error = %v, want probe sentinel", err)
				}
			}
			handler := candidate.host(func(w http.ResponseWriter, r *http.Request) {
				http.Error(w, "application 404", http.StatusNotFound)
			}, capabilities, func(w http.ResponseWriter, r *http.Request) {
				calls++
				if r.URL.Path != "/outside" {
					t.Errorf("downstream received unexpected path %s", r.URL.Path)
				}
				marker("downstream")(w, r)
			})
			assertRoute(t, handler, "/outside", 200, "downstream")
			assertRoute(t, handler, "/owned/intentional", 404, "application 404\n")
			wrongMethod := httptest.NewRecorder()
			handler.ServeHTTP(wrongMethod, httptest.NewRequest(http.MethodPost, "/owned/intentional", nil))
			if wrongMethod.Code != http.StatusMethodNotAllowed {
				t.Errorf("known path with wrong method returned %d, want 405", wrongMethod.Code)
			}
			if calls != 1 {
				t.Errorf("downstream calls = %d, want 1", calls)
			}
			writer := &hostWriter{ResponseRecorder: httptest.NewRecorder()}
			handler.ServeHTTP(writer, httptest.NewRequest(http.MethodGet, "/owned/capabilities", nil))
			if !writer.hijacked || !writer.deadline {
				t.Error("router did not pass both writer capabilities to the host writer")
			}
		})
	}
}

var (
	errProbeHijack   = errors.New("probe hijack")
	errProbeDeadline = errors.New("probe deadline")
)

type hostWriter struct {
	*httptest.ResponseRecorder
	hijacked, deadline bool
}

func (w *hostWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	w.hijacked = true
	return nil, nil, errProbeHijack
}

func (w *hostWriter) SetWriteDeadline(time.Time) error {
	w.deadline = true
	return errProbeDeadline
}

func serveMuxHost(app404, capabilities, downstream http.HandlerFunc) http.Handler {
	owned := http.NewServeMux()
	owned.HandleFunc("GET /owned/intentional", app404)
	owned.HandleFunc("GET /owned/capabilities", capabilities)
	host := http.NewServeMux()
	host.Handle("/owned/", owned)
	host.Handle("/", downstream)
	return host
}

func chiHost(app404, capabilities, downstream http.HandlerFunc) http.Handler {
	mux := chi.NewRouter()
	mux.Get("/owned/intentional", app404)
	mux.Get("/owned/capabilities", capabilities)
	mux.NotFound(downstream)
	return mux
}

func ginHost(app404, capabilities, downstream http.HandlerFunc) http.Handler {
	engine := gin.New()
	engine.HandleMethodNotAllowed = true
	engine.GET("/owned/intentional", gin.WrapF(app404))
	engine.GET("/owned/capabilities", gin.WrapF(capabilities))
	engine.NoRoute(func(c *gin.Context) {
		// Gin has selected 404 but has not committed it. A downstream
		// http.Handler that writes only a body expects an implicit 200.
		c.Status(http.StatusOK)
		downstream(c.Writer, c.Request)
	})
	return engine
}
