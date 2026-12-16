package main

import (
	"nancygx.dev/research/http/chi"
	"nancygx.dev/research/http/internal/server"
)

func main() {
	server.Run(chi.Composition("Hello", nil))
}
