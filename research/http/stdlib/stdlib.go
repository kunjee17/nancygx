package stdlib

import (
	"net/http"

	"nancygx.dev/research/http/app"
)

func Hello() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /hello", app.Hello)
	// ServeMux supplies GET-to-HEAD method selection.
	mux.HandleFunc("OPTIONS /hello", app.HelloOptions)
	return mux
}

func Composition(prefix string, lookup app.Lookup) http.Handler {
	mux := http.NewServeMux()
	greetings := app.NewGreetings(prefix, lookup)
	mux.HandleFunc("GET /greetings/{name}", greetings.Guard(func(w http.ResponseWriter, r *http.Request) {
		greetings.Greet(w, r, r.PathValue("name"))
	}))
	mux.HandleFunc("GET /greetings/featured", greetings.Guard(func(w http.ResponseWriter, r *http.Request) {
		greetings.Greet(w, r, "world")
	}))
	mux.HandleFunc("POST /greetings", greetings.Guard(greetings.Bind))
	health := app.Health{}
	mux.HandleFunc("GET /health", health.Status)
	return app.Observe(mux)
}
