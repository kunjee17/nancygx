package nancygx_test

import (
	"encoding/json"
	"errors"
	nancy "github.com/kunjee17/nancygx"
	"github.com/kunjee17/nancygx/nancytest"
	"os"
	"reflect"
	"testing"
)

func TestCoreHTTPGolden(t *testing.T) {
	data, e := os.ReadFile("testdata/core-http.json")
	if e != nil {
		t.Fatal(e)
	}
	var rows []struct {
		Name, Method, Target, Body string
		Status                     int
		Headers                    map[string][]string
	}
	if e = json.Unmarshal(data, &rows); e != nil {
		t.Fatal(e)
	}
	app := nancy.New("/").Get("/hello/{name}", func(c *nancy.Context) string { name, _ := c.Param("name"); return "hello " + name }).Get("/panic", func() string { panic("secret") }).Get("/error", func() (string, error) { return "", errors.New("secret") }).Include(nancy.New("/").Before(func(*nancy.Context) *nancy.Response { r := nancy.Status(403); return &r }).Get("/blocked", func() string { return "unreachable" }))
	client := nancytest.New(app)
	for _, row := range rows {
		t.Run(row.Name, func(t *testing.T) {
			r, e := client.Request(row.Method, row.Target).Do()
			if e != nil {
				t.Fatal(e)
			}
			r.AssertStatus(t, row.Status)
			r.AssertBody(t, row.Body)
			if !reflect.DeepEqual(map[string][]string(r.Response.Header), row.Headers) {
				t.Errorf("headers got %#v want %#v", r.Response.Header, row.Headers)
			}
		})
	}
}
