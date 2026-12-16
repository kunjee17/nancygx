package gin

import (
	"net/http"

	framework "github.com/gin-gonic/gin"

	"nancygx.dev/research/http/app"
)

func newEngine() *framework.Engine {
	engine := framework.New()
	engine.HandleMethodNotAllowed = true
	return engine
}

func init() {
	// The isolated probe emits comparable server logs for all candidates.
	framework.SetMode(framework.ReleaseMode)
}

func Hello() http.Handler {
	engine := newEngine()
	engine.GET("/hello", framework.WrapF(app.Hello))
	engine.HEAD("/hello", framework.WrapF(app.Hello))
	engine.OPTIONS("/hello", framework.WrapF(app.HelloOptions))
	return engine
}

func Composition(prefix string, lookup app.Lookup) http.Handler {
	engine := newEngine()
	greetings := app.NewGreetings(prefix, lookup)
	group := engine.Group("/greetings", func(c *framework.Context) {
		if !greetings.Allow(c.Writer, c.Request) {
			c.Abort()
			return
		}
		c.Next()
	})
	named := func(c *framework.Context) {
		greetings.Greet(c.Writer, c.Request, c.Param("name"))
	}
	featured := func(c *framework.Context) {
		greetings.Greet(c.Writer, c.Request, "world")
	}
	group.GET("/:name", named)
	group.HEAD("/:name", named)
	group.GET("/featured", featured)
	group.HEAD("/featured", featured)
	group.POST("", framework.WrapF(greetings.Bind))
	health := app.Health{}
	engine.GET("/health", framework.WrapF(health.Status))
	engine.HEAD("/health", framework.WrapF(health.Status))
	return app.Observe(engine)
}
