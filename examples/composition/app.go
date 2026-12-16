package main

import (
	"fmt"
	"net/http"
	"sync/atomic"

	nancy "github.com/kunjee17/nancygx"
)

// greetings owns its prefix and guard, with ordinary captured Go state.
func greetings(visits *atomic.Uint64) *nancy.Nancy {
	return nancy.New("/greetings").
		Before(func(c *nancy.Context) *nancy.Response {
			if c.Request.Header.Get("X-Demo-Key") != "nancy" {
				return &nancy.Response{StatusCode: http.StatusForbidden}
			}
			return nil
		}).
		Get("/hello/{name}", func(c *nancy.Context) string {
			return fmt.Sprintf("Hello, %s! Visit %d.\n", c.Params["name"], visits.Add(1))
		})
}

// application is shared by the executable and its in-memory tests.
func application(visits *atomic.Uint64) *nancy.Nancy {
	stats := nancy.New("/stats").
		Get("/", func() string { return fmt.Sprintf("Visits: %d\n", visits.Load()) })
	return nancy.New("/").
		Get("/", func() string { return "Hello, world!\n" }).
		Include(greetings(visits), stats)
}
