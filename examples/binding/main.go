// Command binding demonstrates optional typed binding extensions.
package main

import (
	"context"
	"errors"
	n "github.com/kunjee17/nancygx"
	"log"
	"net/http"
	"strings"
)

type user struct{ Name string }
type message struct{ Text string }
type sku string
type product struct {
	DisplayName string
	Code        sku
}

func application() *n.Nancy {
	app, e := n.New("/").ConfigureBinding(
		n.WithModelBinder[user]("user-name", func(_ context.Context, in n.ModelBindingInput) (n.BindingResult[user], error) {
			first, _ := in.Values["FirstName"].(string)
			last, _ := in.Values["LastName"].(string)
			return n.BindingResult[user]{Value: user{Name: strings.TrimSpace(first + " " + last)}, Present: true}, nil
		}),
		n.WithBodyDeserializer[message]("plain-message", "application/x-message", n.BodyDeserializerConfig{MaxBodyBytes: 4096, MaxDepth: 8}, func(_ context.Context, in n.BodyBindingInput) (n.BindingResult[message], error) {
			return n.BindingResult[message]{Value: message{Text: string(in.Body)}, Present: true}, nil
		}),
		n.WithBindingConverter[sku]("sku", func(_ context.Context, in n.BindingValueInput) (sku, error) {
			text, ok := in.Value.(string)
			if !ok {
				return "", errors.New("expected text")
			}
			return sku(strings.ToUpper(text)), nil
		}),
		n.WithFieldNameConverter("snake", func(_ context.Context, field string) (string, error) {
			if field == "display_name" {
				return "DisplayName", nil
			}
			return field, nil
		}),
	)
	if e != nil {
		panic(e)
	}
	return app.Post("/users", func(c *n.Context) (n.Response, error) { v, e := n.Bind[user](c); return n.Text(v.Name), e }).Post("/messages", func(c *n.Context) (n.Response, error) { v, e := n.Bind[message](c); return n.Text(v.Text), e }).Post("/products", func(c *n.Context) (n.Response, error) {
		v, e := n.Bind[product](c)
		return n.Text(v.DisplayName + ":" + string(v.Code)), e
	})
}
func main() { log.Fatal(http.ListenAndServe(":8080", application())) }
