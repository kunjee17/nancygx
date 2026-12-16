package chi

import (
	"net/http"

	router "github.com/go-chi/chi/v5"

	"nancygx.dev/research/http/app"
)

func Hello() http.Handler {
	mux := router.NewRouter()
	mux.Get("/hello", app.Hello)
	mux.Head("/hello", app.Hello)
	mux.Options("/hello", app.HelloOptions)
	return mux
}

func Composition(prefix string, lookup app.Lookup) http.Handler {
	mux := router.NewRouter()
	mux.Use(app.Observe)
	greetings := app.NewGreetings(prefix, lookup)
	mux.Group(func(r router.Router) {
		r.Use(func(next http.Handler) http.Handler {
			return greetings.Guard(next.ServeHTTP)
		})
		named := func(w http.ResponseWriter, r *http.Request) {
			greetings.Greet(w, r, router.URLParam(r, "name"))
		}
		featured := func(w http.ResponseWriter, r *http.Request) {
			greetings.Greet(w, r, "world")
		}
		r.Get("/greetings/{name}", named)
		r.Head("/greetings/{name}", named)
		r.Get("/greetings/featured", featured)
		r.Head("/greetings/featured", featured)
		r.Post("/greetings", greetings.Bind)
	})
	health := app.Health{}
	mux.Get("/health", health.Status)
	mux.Head("/health", health.Status)
	return mux
}
