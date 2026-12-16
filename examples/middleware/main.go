// Run with go run ./examples/middleware. It serves and requests one native HTTP call.
package main

import (
	"fmt"
	nancy "github.com/kunjee17/nancygx"
	"io"
	"net/http"
	"net/http/httptest"
)

func middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Middleware", "yes")
		next.ServeHTTP(w, r)
	})
}
func main() {
	app := nancy.New("/").WithID("hello").Get("/", func() string { return "Hello World!" })
	server := httptest.NewServer(middleware(app))
	defer server.Close()
	response, err := http.Get(server.URL)
	if err != nil {
		panic(err)
	}
	defer response.Body.Close()
	body, err := io.ReadAll(response.Body)
	if err != nil {
		panic(err)
	}
	fmt.Println(response.StatusCode, response.Header.Get("X-Middleware"), string(body))
}
