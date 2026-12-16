package main

import (
	"fmt"
	"net/http"
	"sync/atomic"

	nancy "github.com/kunjee17/nancygx"
)

//go:generate go run ../../cmd/nancygen -output zz_nancy.gen.go

// Greetings owns its dependencies, routes and request guard.
//
//nancy:module /greetings
type Greetings struct {
	Visits *atomic.Uint64
}

//nancy:before
func (g *Greetings) Guard(c *nancy.Context) *nancy.Response {
	if c.Request.Header.Get("X-Demo-Key") != "nancy" {
		return &nancy.Response{StatusCode: http.StatusForbidden}
	}
	return nil
}

//nancy:get /hello/{name}
func (g *Greetings) Hello(name string) string {
	return fmt.Sprintf("Hello, %s! Visit %d.\n", name, g.Visits.Add(1))
}

// Stats shares the same dependency without inheriting the greeting guard.
//
//nancy:module /stats
type Stats struct{ Visits *atomic.Uint64 }

//nancy:get /
func (s *Stats) Index() string { return fmt.Sprintf("Visits: %d\n", s.Visits.Load()) }

func application(visits *atomic.Uint64) *nancy.Nancy {
	return nancy.New("/").Get("/", func() string { return "Hello, world!\n" }).
		Include((&Greetings{Visits: visits}).Module(), (&Stats{Visits: visits}).Module())
}
