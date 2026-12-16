package nancygx_test

import (
	"net/url"
	"testing"
	"unicode/utf8"

	nancy "github.com/kunjee17/nancygx"
)

func FuzzCapturedPathRoundTrip(f *testing.F) {
	for _, seed := range []string{"Nancy", "雪", "a/b", "a%2Fb", "a+b", "a?b", "", "\xff"} {
		f.Add(seed)
	}
	app := nancy.New("/hello").Get("/{value}", func(c *nancy.Context) string { return c.Params["value"] })
	f.Fuzz(func(t *testing.T, value string) {
		if len(value) > 4096 {
			t.Skip()
		}
		got := request(app, "GET", "/hello/"+url.PathEscape(value))
		if !utf8.ValidString(value) {
			if got.Code != 400 {
				t.Fatalf("invalid UTF-8 returned %d", got.Code)
			}
			return
		}
		if value == "" {
			if got.Code != 404 {
				t.Fatalf("empty capture returned %d", got.Code)
			}
			return
		}
		if got.Code != 200 || got.Body.String() != value {
			t.Fatalf("round trip %q = %d %q", value, got.Code, got.Body.String())
		}
	})
}
