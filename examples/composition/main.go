package main

import (
	"log"
	"sync/atomic"
)

func main() {
	log.Fatal(application(new(atomic.Uint64)).Run("127.0.0.1:3000"))
}
