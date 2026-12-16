package nancytest_test

import (
	"fmt"
	nancy "github.com/kunjee17/nancygx"
	"github.com/kunjee17/nancygx/nancytest"
	"strings"
	"testing"
	"time"
)

type product struct{ Code string }

func TestTypedConstraintsThroughPublicHarness(t *testing.T) {
	app := nancy.New("/").WithConstraint("product", func(args []string) (nancy.RouteConstraint, error) {
		return func(s string) (any, bool, error) {
			return product{strings.ToUpper(s)}, strings.HasPrefix(s, args[0]), nil
		}, nil
	}).Get("/{id:int}", func(c *nancy.Context) string {
		id, e := nancy.Param[int32](c, "id")
		if e != nil {
			t.Fatal(e)
		}
		raw, _ := nancy.Param[string](c, "id")
		return fmt.Sprint(id, ":", raw)
	}).Get("/{p:product(p)}", func(c *nancy.Context) string {
		p, e := nancy.Param[product](c, "p")
		if e != nil {
			t.Fatal(e)
		}
		return p.Code
	})
	client := nancytest.New(app)
	for _, tc := range []struct {
		path, body string
		status     int
	}{{"/01", "1:01", 200}, {"/pencil", "PENCIL", 200}, {"/bad", "Not found\n", 404}} {
		r, e := client.Request("GET", tc.path).Do()
		if e != nil {
			t.Fatal(e)
		}
		r.AssertStatus(t, tc.status)
		r.AssertBody(t, tc.body)
	}
}
func Example_typedConstraints() {
	app := nancy.New("/").Get("/price/{amount:decimal}", func(c *nancy.Context) string {
		amount, _ := nancy.Param[nancy.Decimal](c, "amount")
		return amount.String()
	})
	result, _ := nancytest.New(app).Request("GET", "/price/12.500").Do()
	fmt.Println(string(result.Body))
	// Output: 12.5
}

func TestCompositeDateConstraintWithLiteralPrefix(t *testing.T) {
	for _, tc := range []struct {
		pattern, path, raw string
		want               time.Time
	}{
		{"/pre{x:datetime(yyyy/MM/dd)}", "/pre2024%2F02%2F29", "2024/02/29", time.Date(2024, 2, 29, 0, 0, 0, 0, time.UTC)},
		{"/{x:datetime(yyyy'?'MM'*'dd)}", "/2024%3F02*29", "2024?02*29", time.Date(2024, 2, 29, 0, 0, 0, 0, time.UTC)},
	} {
		t.Run(tc.pattern, func(t *testing.T) {
			app := nancy.New("/").Get(tc.pattern, func(c *nancy.Context) string {
				value, e := nancy.Param[time.Time](c, "x")
				raw, _ := nancy.Param[string](c, "x")
				if e != nil || value != tc.want || raw != tc.raw {
					t.Errorf("value=%v raw=%q err=%v", value, raw, e)
				}
				return "matched"
			})
			result, e := nancytest.New(app).Request("GET", tc.path).Do()
			if e != nil {
				t.Fatal(e)
			}
			result.AssertStatus(t, 200)
			result.AssertBody(t, "matched")
		})
	}
}
