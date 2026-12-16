package main

import (
	"errors"
	"fmt"
	n "github.com/kunjee17/nancygx"
	"net/http/httptest"
)

func main() {
	base := n.New("/").Get("/", func() (string, error) { return "", errors.New("release-secret") })
	for _, app := range []*n.Nancy{base, base.WithStatusCodeHandler("custom", func(c *n.Context) (*n.Response, error) {
		r := n.Text("custom release").WithStatus(c.Response.StatusCode)
		return &r, nil
	})} {
		w := httptest.NewRecorder()
		app.ServeHTTP(w, httptest.NewRequest("GET", "/", nil))
		fmt.Printf("%d %q\n", w.Code, w.Body.String())
	}
}
