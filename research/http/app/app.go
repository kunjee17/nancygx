package app

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"strings"
)

const bodyLimit = 1024

type Lookup func(ctx context.Context, name string) (string, error)

func Hello(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	if r.Method != http.MethodHead {
		_, _ = io.WriteString(w, "Hello, world!\n")
	}
}

func HelloOptions(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Allow", "GET, HEAD, OPTIONS")
	w.WriteHeader(http.StatusNoContent)
}

func Observe(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Demo-Pipeline", "request")
		next.ServeHTTP(w, r)
	})
}

type Greetings struct {
	prefix string
	lookup Lookup
}

func NewGreetings(prefix string, lookup Lookup) Greetings {
	if lookup == nil {
		lookup = func(_ context.Context, name string) (string, error) { return name, nil }
	}
	return Greetings{prefix: prefix, lookup: lookup}
}

// Allow is a demo guard owned by the greeting module. The header is a test
// input for showing order and short-circuiting.
func (Greetings) Allow(w http.ResponseWriter, r *http.Request) bool {
	mark(w, "guard")
	if r.Header.Get("X-Demo-Access") == "allow" {
		return true
	}
	writeError(w, r, http.StatusForbidden, "forbidden")
	return false
}

func (g Greetings) Guard(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if g.Allow(w, r) {
			next(w, r)
		}
	}
}

func (g Greetings) Greet(w http.ResponseWriter, r *http.Request, name string) {
	mark(w, "greet")
	g.greet(w, r, name)
}

func (g Greetings) Bind(w http.ResponseWriter, r *http.Request) {
	mark(w, "greet")
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		writeError(w, r, http.StatusUnsupportedMediaType, "expected application/json")
		return
	}

	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, bodyLimit))
	decoder.DisallowUnknownFields()
	var input struct {
		Name string `json:"name"`
	}
	err = decoder.Decode(&input)
	if err == nil {
		// Check for a second value and read any trailing space through the limit.
		err = decoder.Decode(new(json.RawMessage))
		if err == io.EOF {
			g.greet(w, r, input.Name)
			return
		}
	}
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		writeError(w, r, http.StatusRequestEntityTooLarge, "body too large")
		return
	}
	writeError(w, r, http.StatusBadRequest, "invalid JSON")
}

func (g Greetings) greet(w http.ResponseWriter, r *http.Request, name string) {
	name = strings.TrimSpace(name)
	if name == "" || len(name) > 80 {
		writeError(w, r, http.StatusBadRequest, "invalid name")
		return
	}
	ctx := r.Context()
	if ctx.Err() != nil {
		writeError(w, r, http.StatusServiceUnavailable, "request stopped")
		return
	}
	label, err := g.lookup(ctx, name)
	switch {
	case ctx.Err() != nil:
		writeError(w, r, http.StatusServiceUnavailable, "request stopped")
	case err != nil:
		writeError(w, r, http.StatusInternalServerError, "greeting unavailable")
	default:
		writeJSON(w, r, http.StatusOK, "message", g.prefix+", "+label+"!")
	}
}

type Health struct{}

func (Health) Status(w http.ResponseWriter, r *http.Request) {
	mark(w, "health")
	writeJSON(w, r, http.StatusOK, "status", "ok")
}

func mark(w http.ResponseWriter, stage string) {
	const pipeline = "X-Demo-Pipeline"
	w.Header().Set(pipeline, w.Header().Get(pipeline)+","+stage)
}

func writeError(w http.ResponseWriter, r *http.Request, status int, message string) {
	writeJSON(w, r, status, "error", message)
}

func writeJSON(w http.ResponseWriter, r *http.Request, status int, field, value string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if r.Method != http.MethodHead {
		_ = json.NewEncoder(w).Encode(map[string]string{field: value})
	}
}
