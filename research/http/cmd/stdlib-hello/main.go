package main

import (
	"nancygx.dev/research/http/internal/server"
	"nancygx.dev/research/http/stdlib"
)

func main() {
	server.Run(stdlib.Hello())
}
