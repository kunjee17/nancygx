package nancygx_test

import (
	n "github.com/kunjee17/nancygx"
	"github.com/kunjee17/nancygx/nancytest"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
)

func TestMountedRoutingPublicAndNativeHTTP(t *testing.T) {
	for _, policy := range []struct {
		name                     string
		pathPolicy               n.PathPolicy
		target, capture, escaped string
	}{
		{"strict", n.StrictPath, "/mount/%C3%A4/item/A%2FB?q=a+b&raw=%2F", "A/B", "/%C3%A4/item/A%2FB"},
		{"nancy", n.NancyPath, "/mount//%C3%A4//item//A+B///?q=a+b&raw=%2F", "A B", "//%C3%A4//item//A+B///"},
	} {
		t.Run(policy.name, func(t *testing.T) {
			included := n.New("/Ä").Get("/item/{id}", func(c *n.Context) n.Response {
				query, err := n.Query[string](c, "q")
				if err != nil {
					return n.Status(500)
				}
				expanded, err := n.ExpandPath("/mount", "~/api/hello")
				if err != nil {
					return n.Status(500)
				}
				return n.Text(strings.Join([]string{c.Params["id"], c.Route.Path, c.RawURI(), c.RawQuery(), query, expanded, c.Request.URL.EscapedPath()}, "|")).WithHeader("X-Route", "included").WithStatus(202)
			})
			app := n.New("/api").Get("/hello", func() n.Response { return n.Text("mounted hello").WithHeader("X-Route", "local").WithStatus(201) }).Include(included).WithRouting(n.RoutingConfig{IgnoreCase: true, PathPolicy: policy.pathPolicy})
			host := http.StripPrefix("/mount", app)
			server := httptest.NewServer(host)
			defer server.Close()
			cases := []struct {
				name, target, body, route, allow, nosniff string
				status                                    int
			}{
				{name: "local prefix", target: "/mount/api/hello", status: 201, body: "mounted hello", route: "local"},
				{name: "included Unicode and original metadata", target: policy.target, status: 202, body: strings.Join([]string{policy.capture, "/Ä/item/{id}", policy.target, "q=a+b&raw=%2F", "a b", "/mount/api/hello", policy.escaped}, "|"), route: "included"},
				{name: "host rejects missing mount", target: "/api/hello", status: 404, body: "404 page not found\n", nosniff: "nosniff"},
				{name: "mounted unknown route", target: "/mount/missing", status: 404, body: "Not found\n"},
				{name: "mounted method policy", target: "/mount/api/hello", status: 405, body: "Method not allowed\n", allow: "GET"},
			}
			if policy.pathPolicy == n.StrictPath {
				cases = append(cases, struct {
					name, target, body, route, allow, nosniff string
					status                                    int
				}{name: "strict trailing slash", target: "/mount/api/hello/", status: 404, body: "Not found\n"})
			}
			for _, tc := range cases {
				t.Run(tc.name, func(t *testing.T) {
					method := "GET"
					if tc.allow != "" {
						method = "POST"
					}
					t.Run("public harness", func(t *testing.T) {
						result, err := nancytest.New(host).Request(method, tc.target).Do()
						if err != nil {
							t.Fatal(err)
						}
						defer result.Response.Body.Close()
						result.AssertStatus(t, tc.status)
						result.AssertBody(t, tc.body)
						result.AssertHeader(t, "Content-Type", "text/plain; charset=utf-8")
						result.AssertHeader(t, "X-Route", tc.route)
						result.AssertHeader(t, "Allow", tc.allow)
						result.AssertHeader(t, "X-Content-Type-Options", tc.nosniff)
						if tc.nosniff == "" {
							result.AssertHeader(t, "Content-Length", strconv.Itoa(len(tc.body)))
						}
					})
					t.Run("native HTTP", func(t *testing.T) {
						request, err := http.NewRequest(method, server.URL+tc.target, nil)
						if err != nil {
							t.Fatal(err)
						}
						response, err := server.Client().Do(request)
						if err != nil {
							t.Fatal(err)
						}
						defer response.Body.Close()
						body, err := io.ReadAll(response.Body)
						if err != nil {
							t.Fatal(err)
						}
						if response.StatusCode != tc.status || string(body) != tc.body {
							t.Fatalf("status/body: %d %q; want %d %q", response.StatusCode, body, tc.status, tc.body)
						}
						for key, want := range map[string]string{"Content-Type": "text/plain; charset=utf-8", "Content-Length": strconv.Itoa(len(tc.body)), "X-Route": tc.route, "Allow": tc.allow, "X-Content-Type-Options": tc.nosniff} {
							if got := response.Header.Get(key); got != want {
								t.Errorf("%s: got %q want %q", key, got, want)
							}
						}
					})
				})
			}
		})
	}
}
