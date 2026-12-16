package main

import (
	"nancygx.dev/research/http/gin"
	"nancygx.dev/research/http/internal/server"
)

func main() {
	server.Run(gin.Hello())
}
