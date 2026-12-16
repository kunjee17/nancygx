package nancygx

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestBuiltInRouteConstraintsFromTaggedFixtures(t *testing.T) {
	for _, tc := range []struct {
		decl, raw string
		want      any
	}{{"int", "1", int32(1)}, {"long", "9223372036854775807", int64(9223372036854775807)}, {"bool", "true", true}, {"alpha", "é", "é"}, {"range(10,20)", "15", int32(15)}, {"length(20)", "foobar", "foobar"}} {
		t.Run(tc.decl, func(t *testing.T) {
			app := New("/").Get("/{v:"+tc.decl+"}", func(c *Context) string {
				if c.RouteValues["v"] != tc.want {
					t.Errorf("typed=%#v", c.RouteValues)
				}
				if c.Params["v"] != tc.raw {
					t.Error("raw")
				}
				return "ok"
			})
			w := httptest.NewRecorder()
			app.ServeHTTP(w, httptest.NewRequest("GET", "/"+tc.raw, nil))
			if w.Code != 200 {
				t.Fatal(w.Code)
			}
		})
	}
}

func TestConstraintInventoryAndBoundaries(t *testing.T) {
	tests := []struct {
		decl, raw string
		want      any
		ok        bool
	}{
		{"int", " +1 ", int32(1), true}, {"int", "2147483647", int32(2147483647), true}, {"int", "-2147483648", int32(-2147483648), true}, {"int", "2147483648", nil, false}, {"int", "1.0", nil, false}, {"int", "1e1", nil, false}, {"long", "9223372036854775808", nil, false},
		{"bool", " TrUe ", true, true}, {"bool", "FALSE", false, true}, {"bool", "1", nil, false}, {"bool", "t", nil, false}, {"alpha", "你好", "你好", true}, {"alpha", "𐐀", nil, false}, {"alpha", "a1", nil, false},
		{"min(4)", "4", int32(4), true}, {"min(4)", "3", nil, false}, {"max(6)", "6", int32(6), true}, {"max(6)", "7", nil, false}, {"range(-1,1)", "-1", int32(-1), true}, {"range(-1,1)", "1", int32(1), true}, {"range(-1,1)", "2", nil, false}, {"range(1,2)", "bad", nil, false},
		{"length(2)", "𐐀", "𐐀", true}, {"length(1)", "𐐀", nil, false}, {"length(1,2)", "é", "é", true}, {"minlength(2)", "a", nil, false}, {"maxlength(1)", "ab", nil, false},
		{"decimal", "79228162514264337593543950335", Decimal{"79228162514264337593543950335"}, true}, {"decimal", "79228162514264337593543950336", nil, false}, {"decimal", "0.0000000000000000000000000001", Decimal{"0.0000000000000000000000000001"}, true}, {"decimal", "0.00000000000000000000000000001", nil, false}, {"decimal", " +1,234.5000 ", Decimal{"1234.5"}, true}, {"decimal", "12.50-", Decimal{"-12.5"}, true}, {"decimal", "1e2", nil, false}, {"decimal", "NaN", nil, false}, {"decimal", "$1", nil, false}, {"decimal", ".5", Decimal{"0.5"}, true}, {"decimal", "-0.000", Decimal{"0"}, true},
		{"version", "1.2", Version{1, 2, -1, -1}, true}, {"version", "1.2.3", Version{1, 2, 3, -1}, true}, {"version", "+1. 2 .3.4", Version{1, 2, 3, 4}, true}, {"version", "1", nil, false}, {"version", "1.2.3.4.5", nil, false}, {"version", "1.-2", nil, false}, {"version", "1.2147483648", nil, false}, {"version", "1.2-beta", nil, false},
		{"datetime", "2024-02-29", time.Date(2024, 2, 29, 0, 0, 0, 0, time.UTC), true}, {"datetime", "2023-02-29", nil, false}, {"datetime", "2010-01-02+03:04:05", time.Date(2010, 1, 2, 3, 4, 5, 0, time.UTC), true}, {"datetime(yyyy-MM-dd)", "2013-10-02", time.Date(2013, 10, 2, 0, 0, 0, 0, time.UTC), true}, {"datetime(yyyy-MM-dd)", "2013-20-02", nil, false},
	}
	for _, tc := range tests {
		t.Run(tc.decl+"/"+tc.raw, func(t *testing.T) {
			p := compileConstraints("/{v:"+tc.decl+"}", builtInConstraints())
			m, ok, e := p.match([]pathSegment{{}, {escaped: url.PathEscape(tc.raw), decoded: tc.raw}})
			if e != nil || ok != tc.ok {
				t.Fatalf("match=%v err=%v", ok, e)
			}
			if ok {
				if !reflect.DeepEqual(m.values["v"], tc.want) || m.params["v"] != tc.raw || m.score != 2000 {
					t.Fatalf("match=%#v", m)
				}
			}
		})
	}
}
func TestGUIDFormatsAndValueOwnership(t *testing.T) {
	canonical := "87f8df5d-3c08-49fd-8961-d85b0984e006"
	for _, s := range []string{canonical, strings.ToUpper(canonical), strings.ReplaceAll(canonical, "-", ""), "{" + canonical + "}", "(" + canonical + ")", "{0x87f8df5d,0x3c08,0x49fd,{0x89,0x61,0xd8,0x5b,0x09,0x84,0xe0,0x06}}"} {
		v, ok := parseGUID(s)
		if !ok || v.String() != canonical {
			t.Errorf("GUID %q = %s %v", s, v, ok)
		}
	}
	for _, s := range []string{canonical + "d", "a", strings.ReplaceAll(canonical, "-", "_"), "{0x87f8df5dd,0x3c08,0x49fd,{0x89}}", strings.Repeat("g", 32)} {
		if _, ok := parseGUID(s); ok {
			t.Errorf("accepted %q", s)
		}
	}
	d, _ := parseDecimal("12.5")
	r := d.Rat()
	r.SetInt64(9)
	if d.Rat().String() != "25/2" || (Decimal{}).String() != "0" {
		t.Fatal("decimal mutated")
	}
	for _, s := range []string{"1.2", "1.2.3", "1.2.3.4"} {
		v, _ := parseVersion(s)
		if v.String() != s {
			t.Fatal(v)
		}
	}
}
func TestConstraintDeclarations(t *testing.T) {
	for _, decl := range []string{"unknown", "int()", "datetime()", "int(1)", "range(1)", "range(2,1)", "range(a,2)", "min()", "min(2147483648)", "length(-1)", "length(2,1)", "datetime(a,b)", "datetime(YYYY)", "datetime(yyyy-QQ)", "datetime(yyyy-\\)", "int:long", "range((1,2))", "int?", "int*"} {
		t.Run(decl, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Fatal("accepted")
				}
			}()
			New("/").Get("/{v:"+decl+"}", func() string { return "" })
		})
	}
	for _, call := range []func(){func() { New("/").WithConstraint("int", simpleConstraint("int")) }, func() { New("/").ReplaceConstraint("missing", simpleConstraint("int")) }, func() { New("/").WithConstraint("_bad", simpleConstraint("int")) }, func() { New("/").WithConstraint("x", nil) }, func() {
		New("/").WithConstraint("x", func([]string) (RouteConstraint, error) { return nil, nil }).Get("/{v:x}", func() string { return "" })
	}, func() {
		New("/").WithConstraint("x", func([]string) (RouteConstraint, error) { panic("secret") }).Get("/{v:x}", func() string { return "" })
	}} {
		func() {
			defer func() {
				v := recover()
				if e, ok := v.(error); !ok || !errors.Is(e, ErrInvalidRegistration) {
					t.Errorf("panic=%v", v)
				}
			}()
			call()
		}()
	}
}

type constraintModel struct{ Name string }

func TestCustomConstraintSelectionSnapshotsAndErrors(t *testing.T) {
	calls := 0
	factory := func(args []string) (RouteConstraint, error) {
		calls++
		return func(s string) (any, bool, error) { return constraintModel{args[0] + s}, s != "no", nil }, nil
	}
	base := New("/").WithConstraint("model", factory).Get("/{v}", func() string { return "fallback" })
	app := base.Get("/{v:MODEL(prefix)}", func(c *Context) string {
		v, e := Param[constraintModel](c, "v")
		raw, _ := Param[string](c, "v")
		if e != nil || v.Name != "prefixyes" || raw != "yes" {
			t.Error(v, e, raw)
		}
		_, e = Param[GUID](c, "v")
		if !errors.Is(e, ErrConversion) {
			t.Error(e)
		}
		return v.Name
	})
	if calls != 1 {
		t.Fatal(calls)
	}
	for _, tc := range []struct {
		app        *Nancy
		path, want string
	}{{app, "/yes", "prefixyes"}, {app, "/no", "fallback"}, {base, "/yes", "fallback"}} {
		w := httptest.NewRecorder()
		tc.app.ServeHTTP(w, httptest.NewRequest("GET", tc.path, nil))
		if w.Body.String() != tc.want {
			t.Fatal(w.Body.String())
		}
	}
	replacement := app.ReplaceConstraint("model", func([]string) (RouteConstraint, error) {
		return func(string) (any, bool, error) { return nil, false, nil }, nil
	})
	w := httptest.NewRecorder()
	replacement.ServeHTTP(w, httptest.NewRequest("GET", "/yes", nil))
	if w.Body.String() != "fallback" {
		t.Fatal(w.Body)
	}
	included := New("/").Include(app).WithConstraint("model", func([]string) (RouteConstraint, error) { return nil, errors.New("unused") })
	w = httptest.NewRecorder()
	included.ServeHTTP(w, httptest.NewRequest("GET", "/yes", nil))
	if w.Body.String() != "prefixyes" {
		t.Fatal(w.Body)
	}
	for _, mode := range []string{"nil", "error", "panic"} {
		t.Run(mode, func(t *testing.T) {
			hook := false
			app := New("/").WithConstraint("x", func([]string) (RouteConstraint, error) {
				return func(string) (any, bool, error) {
					switch mode {
					case "error":
						return nil, false, errors.New("secret")
					case "panic":
						panic("secret")
					}
					return nil, true, nil
				}, nil
			}).WithState(func(*Context) (any, error) { hook = true; return nil, nil }).Before(func(*Context) *Response { hook = true; return nil }).Get("/{v:x}", func(c *Context) string {
				_, e := Param[int](c, "v")
				if !errors.Is(e, ErrNullValue) || !c.RouteValues.Lookup("v").IsNull() {
					t.Error(e)
				}
				return "nil"
			})
			w := httptest.NewRecorder()
			app.ServeHTTP(w, httptest.NewRequest("GET", "/secret", nil))
			if mode == "nil" {
				if w.Code != 200 || !hook {
					t.Fatal(w.Code, hook)
				}
			} else if w.Code != 500 || w.Body.Len() != 0 || hook {
				t.Fatal(w.Code, w.Body, hook)
			}
		})
	}
}
func TestConstrainedCompositePrefixAndConcurrency(t *testing.T) {
	app := New("/{tenant:custom}").WithConstraint("custom", simpleConstraint("alpha")).Get("/{file:alpha}.{ext:length(3)}", func(c *Context) string { return c.Params["tenant"] + ":" + c.Params["file"] + ":" + c.Params["ext"] })
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			w := httptest.NewRecorder()
			app.ServeHTTP(w, httptest.NewRequest("GET", "/abc/report.pdf", nil))
			if w.Code != 200 || w.Body.String() != "abc:report:pdf" {
				t.Error(w.Code, w.Body)
			}
		}()
	}
	wg.Wait()
	for _, path := range []string{"/abc/report.long", "/abc/123.pdf", "/123/report.pdf", "/abc/re%2Fport.pdf"} {
		w := httptest.NewRecorder()
		app.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if w.Code != 404 {
			t.Error(path, w.Code)
		}
	}
	app = New("/").Get("/{x:datetime(yyyy/MM/dd)}", func() string { return "date" })
	w := httptest.NewRecorder()
	app.ServeHTTP(w, httptest.NewRequest("GET", "/2024%2F02%2F29", nil))
	if w.Code != 200 {
		t.Fatal(w.Code)
	}
}
func TestDateFormats(t *testing.T) {
	for _, tc := range []struct {
		format, text  string
		nanos, offset int
	}{
		{"yyyy-MM-dd'T'HH:mm:ss.fffffffzzz", "2024-02-29T16:01:02.1234567+05:30", 123456700, 19800},
		{"yy-MM-dd hh:mm:ss tt", "24-02-29 04:01:02 PM", 0, 0},
		{"yyyy-MM-dd HH:mm:ss zz", "2024-02-29 16:01:02 +05", 0, 18000},
		{"yyyy-MM-dd HH:mm:ss z", "2024-02-29 16:01:02 +5", 0, 18000},
		{"yyyy-MM-dd\\THH:mm:ss", "2024-02-29T16:01:02", 0, 0},
	} {
		f, e := dateConstraint([]string{tc.format})
		if e != nil {
			t.Fatal(e)
		}
		v, ok, e := f(tc.text)
		if !ok || e != nil {
			t.Fatal(tc, v, ok, e)
		}
		got := v.(time.Time)
		_, offset := got.Zone()
		want := time.Date(2024, 2, 29, 16, 1, 2, tc.nanos, time.FixedZone("", tc.offset))
		if !got.Equal(want) || offset != tc.offset || got.Hour() != 16 || got.Nanosecond() != tc.nanos {
			t.Fatal(tc, got, want, offset)
		}
	}
	f, _ := dateConstraint(nil)
	for _, hour := range []int{4, 16} {
		text := fmt.Sprintf("2024-02-29 %02d:01:02", hour)
		v, ok, e := f(text)
		if !ok || e != nil || !v.(time.Time).Equal(time.Date(2024, 2, 29, hour, 1, 2, 0, time.UTC)) {
			t.Fatal(text, v, ok, e)
		}
	}
}
func FuzzConstraintParsers(f *testing.F) {
	for _, s := range []string{"1", ".1", "79228162514264337593543950336", "87f8df5d-3c08-49fd-8961-d85b0984e006", "bad"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		if len(s) > 8192 {
			return
		}
		if d, ok := parseDecimal(s); ok {
			if d.Rat() == nil {
				t.Fatal("invalid rat")
			}
		}
		if g, ok := parseGUID(s); ok {
			again, valid := parseGUID(g.String())
			if !valid || again != g {
				t.Fatal("GUID roundtrip")
			}
		}
	})
}

var _ = http.MethodGet

func TestConstraintOwnershipAndAbort(t *testing.T) {
	var retained []string
	f := func(args []string) (RouteConstraint, error) {
		retained = args
		return func(s string) (any, bool, error) { return args[0] + s, true, nil }, nil
	}
	app := New("/").WithConstraint("x", f).Get("/{v:x(pre)}", func(c *Context) string { c.RouteValues["extra"] = "owned"; return c.RouteValues["v"].(string) })
	retained[0] = "changed" // Application-owned closure data intentionally remains visible.
	w := httptest.NewRecorder()
	app.ServeHTTP(w, httptest.NewRequest("GET", "/v", nil))
	if w.Body.String() != "changedv" {
		t.Fatal(w.Body)
	}
	rebuilt := app.ReplaceConstraint("x", f)
	if retained[0] != "pre" {
		t.Fatal("factory arguments contaminated later compilation")
	}
	_ = rebuilt
	for _, asError := range []bool{true, false} {
		func() {
			defer func() {
				if recover() != http.ErrAbortHandler {
					t.Error("abort swallowed")
				}
			}()
			callback := func(string) (any, bool, error) {
				if asError {
					return nil, false, http.ErrAbortHandler
				}
				panic(http.ErrAbortHandler)
			}
			callConstraint(callback, "secret")
		}()
	}
	skipped := false
	module := New("/").WithState(func(*Context) (any, error) { skipped = true; return nil, nil }).Before(func(*Context) *Response { skipped = true; return nil }).Get("/{v}", func() string { return "fallback" })
	winner := New("/").Get("/{v:int}", func(c *Context) string {
		v, e := Param[int64](c, "v")
		if e != nil || v != 1 {
			t.Error(v, e)
		}
		if _, e := Param[int](c, "missing"); e != ErrMissingValue {
			t.Error(e)
		}
		return "winner"
	}).Include(module)
	w = httptest.NewRecorder()
	winner.ServeHTTP(w, httptest.NewRequest("GET", "/1", nil))
	if skipped || w.Body.String() != "winner" {
		t.Fatal(skipped, w.Body)
	}
}

func TestDateExactnessAndOffsets(t *testing.T) {
	f, e := dateConstraint([]string{"yyyy-MM-dd'T'HH:mm:ss.fffzzz"})
	if e != nil {
		t.Fatal(e)
	}
	v, ok, _ := f("2024-02-29T16:01:02.123+05:30")
	if !ok {
		t.Fatal("date")
	}
	_, offset := v.(time.Time).Zone()
	if offset != 19800 {
		t.Fatal(offset)
	}
	for _, text := range []string{"2024-02-29T16:01:02.12+05:30", "2024-02-29T16:01:02.1234+05:30", "2024-02-29T24:01:02.123+05:30", "2024-02-29T16:01:02.123+25:00"} {
		if _, ok, _ := f(text); ok {
			t.Error("accepted", text)
		}
	}
	for _, format := range []string{"", "yyyy'broken", "yyyy-MM-dd ffffffff"} {
		if _, e := dateConstraint([]string{format}); e == nil {
			t.Error("accepted format", format)
		}
	}
}

func TestGUIDXVariableWidths(t *testing.T) {
	g, ok := parseGUID("{0x1,0x2,0x3,{0x4,0x5,0x6,0x7,0x8,0x9,0xa,0xb}}")
	if !ok || g.String() != "00000001-0002-0003-0405-060708090a0b" {
		t.Fatal(g, ok)
	}
}

func TestDateQuotedParentheses(t *testing.T) {
	app := New("/").Get("/{x:datetime(yyyy'('MM')'dd)}", func() string { return "yes" })
	w := httptest.NewRecorder()
	app.ServeHTTP(w, httptest.NewRequest("GET", "/2024(02)29", nil))
	if w.Code != 200 {
		t.Fatal(w.Code)
	}
}

func TestDateGoLayoutWordsRemainLiteral(t *testing.T) {
	f, e := dateConstraint([]string{"yyyy-MM-dd'PM2006Jan'HH:mm:ss"})
	if e != nil {
		t.Fatal(e)
	}
	v, ok, _ := f("2024-02-29PM2006Jan16:01:02")
	if !ok || v.(time.Time).Hour() != 16 {
		t.Fatal(v, ok)
	}
}

func TestConstraintFormatGrammarCombinations(t *testing.T) {
	for _, tc := range []struct {
		pattern, path, raw string
		want               time.Time
	}{
		{"/pre{x:datetime(yyyy'(/'MM'/)'dd)}", "/pre2024(%2F02%2F)29", "2024(/02/)29", time.Date(2024, 2, 29, 0, 0, 0, 0, time.UTC)},
		{"/pre{x:datetime(yyyy/MM/dd)}", "/pre2024%2F02%2F29", "2024/02/29", time.Date(2024, 2, 29, 0, 0, 0, 0, time.UTC)},
		{"/pre{x:datetime(yyyy'('MM')'dd)}", "/pre2024(02)29", "2024(02)29", time.Date(2024, 2, 29, 0, 0, 0, 0, time.UTC)},
		{"/pre{x:datetime(yyyy')'MM)}", "/pre2024)02", "2024)02", time.Date(2024, 2, 1, 0, 0, 0, 0, time.UTC)},
		{"/{x:datetime(yyyy'?'MM)}", "/2024%3F02", "2024?02", time.Date(2024, 2, 1, 0, 0, 0, 0, time.UTC)},
		{"/{x:datetime(yyyy'*'MM)}", "/2024*02", "2024*02", time.Date(2024, 2, 1, 0, 0, 0, 0, time.UTC)},
		{"/{x:datetime(yyyy\\?MM)}", "/2024%3F02", "2024?02", time.Date(2024, 2, 1, 0, 0, 0, 0, time.UTC)},
		{"/{x:datetime(yyyy\\*MM)}", "/2024*02", "2024*02", time.Date(2024, 2, 1, 0, 0, 0, 0, time.UTC)},
	} {
		t.Run(tc.pattern, func(t *testing.T) {
			defer func() {
				if v := recover(); v != nil {
					t.Fatalf("registration/dispatch panic: %v", v)
				}
			}()
			seen := false
			app := New("/").Get(tc.pattern, func(c *Context) string {
				seen = true
				v, e := Param[time.Time](c, "x")
				if e != nil || v != tc.want {
					t.Errorf("date=%v err=%v want=%v", v, e, tc.want)
				}
				raw, _ := Param[string](c, "x")
				if raw != tc.raw || c.Params["x"] != tc.raw {
					t.Errorf("raw=%q params=%v", raw, c.Params)
				}
				return "ok"
			})
			w := httptest.NewRecorder()
			app.ServeHTTP(w, httptest.NewRequest("GET", tc.path, nil))
			if w.Code != 200 || w.Body.String() != "ok" || !seen {
				t.Fatalf("status=%d body=%q seen=%v", w.Code, w.Body.String(), seen)
			}
		})
	}
}

func TestEmptyConstrainedCompositeAndOptionalDefaults(t *testing.T) {
	for _, tc := range []struct {
		pattern, path string
		want          Dictionary
	}{
		{"/{x:alpha}.txt", "/.txt", Dictionary{"x": ""}},
		{"/{x?fallback}/end", "/end", Dictionary{"x": "fallback"}},
		{"/{x?}/end", "/end", Dictionary{}},
		{"/{x?fallback}/end", "/provided/end", Dictionary{"x": "provided"}},
	} {
		app := New("/").Get(tc.pattern, func(c *Context) string {
			if !reflect.DeepEqual(c.RouteValues, tc.want) {
				t.Errorf("%s: got %#v want %#v", tc.pattern, c.RouteValues, tc.want)
			}
			return "ok"
		})
		w := httptest.NewRecorder()
		app.ServeHTTP(w, httptest.NewRequest("GET", tc.path, nil))
		if w.Code != 200 || w.Body.String() != "ok" {
			t.Fatal(tc, w)
		}
	}
}
