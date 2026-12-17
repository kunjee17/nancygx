// Run with go run ./examples/validation; POST JSON to /customers or /tagged.
package main

import (
	"context"
	n "github.com/kunjee17/nancygx"
	"github.com/kunjee17/nancygx/validationtags"
	"log"
	"net/http"
	"strings"
)

type customer struct {
	Name  string `validate:"required,min=1,max=5"`
	Score int    `validate:"gte=0,lte=10"`
}

func application() (*n.Nancy, error) {
	fluent := n.Rules[customer]().Use(n.Required("Name", func(m customer) string { return m.Name })).Use(n.Length("Name", func(m customer) string { return m.Name }, 1, 5)).Use(n.Range("Score", func(m customer) int { return m.Score }, 0, 10)).Check("Name", "nonblank", "name must contain text", func(_ context.Context, m customer) (bool, error) { return strings.TrimSpace(m.Name) != "", nil })
	app, e := n.New("/").ConfigureValidation(n.WithValidator("customer", fluent))
	if e != nil {
		return nil, e
	}
	app = app.Post("/customers", n.BindValidated(func(_ *n.Context, m customer) (n.Response, error) {
		return n.Text("created " + m.Name).WithStatus(201), nil
	}))
	// Optional maintained validate-tag adapter implements the very same contract.
	tagged, e := validationtags.New[customer]()
	if e != nil {
		return nil, e
	}
	return app.Post("/tagged", func(c *n.Context) (n.Response, error) {
		m, e := n.Bind[customer](c)
		if e != nil {
			return n.Response{}, e
		}
		r, e := n.ValidateWith(c.Request.Context(), m, tagged)
		if e != nil {
			return n.Response{}, e
		}
		if !r.IsValid() {
			return n.Text("invalid tagged customer").WithStatus(422), nil
		}
		return n.Text("created " + m.Name).WithStatus(201), nil
	}), nil
}
func main() {
	app, e := application()
	if e != nil {
		log.Fatal(e)
	}
	log.Fatal(http.ListenAndServe(":8080", app))
}
