// Lifecycle serves a bounded application using the native HTTP host.
package main

import (
	"context"
	nancy "github.com/kunjee17/nancygx"
	"log"
	"net/http"
	"time"
)

func main() {
	n, err := nancy.New("/").Configure(nancy.WithConfig(nancy.AdmissionConfig{MaxConcurrent: 16, MaxQueued: 32, QueueTimeout: time.Second, RequestTimeout: 5 * time.Second}))
	if err != nil {
		log.Print(err)
		return
	}
	n = n.WithStartup("ready", func(ctx context.Context, a *nancy.Application) error {
		log.Print("application starting")
		return a.DeferCleanup(func(context.Context) error { log.Print("application stopped"); return nil })
	}).WithRequestStartup("request", func(c *nancy.Context) error {
		return c.DeferCleanup(func(ctx context.Context) error { log.Printf("request finished: %v", ctx.Err()); return nil })
	}).Get("/", func(c *nancy.Context) (string, error) { return "lifecycle ready", c.Request.Context().Err() })
	a, err := n.Build(context.Background())
	if err != nil {
		log.Print(err)
		return
	}
	defer a.Close()
	server := &http.Server{Addr: ":8080", Handler: a, ReadHeaderTimeout: 5 * time.Second}
	log.Print(server.ListenAndServe())
}
