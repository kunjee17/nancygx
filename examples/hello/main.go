package main

import (
	"log"

	nancy "github.com/kunjee17/nancygx"
)

func main() {
	log.Fatal(nancy.New("/").
		Get("/", func() string { return "Hello, world!\n" }).
		Run("127.0.0.1:3000"))
}
