package nancygx

import (
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

func TestBindingStructuredBodies(t *testing.T) {
	type model struct {
		Name  string `json:"name" xml:"name"`
		Count int    `json:"count" xml:"count"`
	}
	for _, tc := range []struct{ media, body string }{{"application/json", `{"name":"body","count":42}`}, {"application/xml", `<model><name>body</name><count>42</count></model>`}} {
		c := bindingContext(tc.body)
		c.Request.Header.Set("Content-Type", tc.media)
		v, e := Bind[model](c, BindingOptions{BodyOnly: true})
		if e != nil || v.Name != "body" || v.Count != 42 {
			t.Fatalf("%+v %v", v, e)
		}
	}
	c := bindingContext("Name=x")
	old := struct{ Name string }{"old"}
	if e := BindInto(c, &old, BindingOptions{Exclude: []string{".Name"}}); e == nil || old.Name != "old" {
		t.Fatal("malformed exclusion accepted")
	}
	_ = strings.Compare
}

func bodyContext(media, raw string) *Context {
	c := bindingContext(raw)
	c.Request.Header.Set("Content-Type", media)
	c.rawQuery = ""
	c.Params = nil
	c.RouteValues = nil
	return c
}
func TestBindingJSONSafety(t *testing.T) {
	type model struct {
		N     int64  `json:"n"`
		S     int    `json:"s,string"`
		Bytes []byte `json:"bytes"`
		Name  string `json:"name"`
	}
	c := bodyContext("application/problem+json; charset=UTF8", `{"n":9007199254740993,"s":"12","bytes":"YWJj"}`)
	v, e := Bind[model](c)
	if e != nil || v.N != 9007199254740993 || v.S != 12 || string(v.Bytes) != "abc" {
		t.Fatalf("%+v %v", v, e)
	}
	for _, raw := range []string{`{"n":1,"n":2}`, `{"n":1,"N":2}`, `{"x":1,"x":2}`, `{"n":"1"}`, `{"n":9223372036854775808}`, `{"name":"` + string([]byte{255}) + `"}`, `{} {}`, `{"n":`, `null`} {
		old := model{Name: "old"}
		if e := BindInto(bodyContext("text/json", raw), &old); e == nil || old.Name != "old" {
			t.Fatalf("accepted %q: %+v %v", raw, old, e)
		}
	}
	c = bodyContext("application/json", `{"name":"body","n":"bad"}`)
	c.rawQuery = "Name=query"
	old := model{Name: "old", N: 7}
	if e := BindInto(c, &old, BindingOptions{IgnoreErrors: true}); e != nil || old.Name != "query" || old.N != 7 {
		t.Fatalf("%+v %v", old, e)
	}
}
func TestBindingXMLSafety(t *testing.T) {
	type model struct {
		XMLName xml.Name `xml:"urn:example root"`
		ID      int      `xml:"id,attr"`
		Name    string   `xml:"profile>name"`
		Tags    []string `xml:"tag"`
	}
	input := model{ID: 9, Name: "Ada", Tags: []string{"a", "b"}}
	raw, e := xml.Marshal(input)
	if e != nil {
		t.Fatal(e)
	}
	v, e := Bind[model](bodyContext("application/problem+xml", string(raw)))
	if e != nil || v.Name != "Ada" || v.ID != 9 || len(v.Tags) != 2 {
		t.Fatalf("%+v %v %s", v, e, raw)
	}
	for _, raw := range []string{`<!DOCTYPE root><root/>`, `<!DOCTYPE root [<!ENTITY x "a">]><root>&x;</root>`, `<root>&unknown;</root>`, `<root>`, `<root/><root/>`, `outside<root/>`} {
		if _, e := Bind[model](bodyContext("application/xml", raw), BindingOptions{IgnoreErrors: strings.HasPrefix(raw, "<!")}); e == nil {
			t.Fatalf("accepted %s", raw)
		}
	}
}
func TestBindingStructuredPresence(t *testing.T) {
	type item struct {
		ID   int `bind:"-"`
		Name string
	}
	type model struct {
		Items []item
		Child *item
		N     int
	}
	oldChild := &item{ID: 8, Name: "old"}
	old := model{Items: []item{{ID: 1, Name: "old"}, {ID: 2, Name: "tail"}}, Child: oldChild, N: 5}
	if e := BindInto(bodyContext("application/json", `{"Items":[{"ID":999,"Name":"new"}],"Child":null,"N":0}`), &old); e != nil || old.Items[0].ID != 1 || old.Items[0].Name != "new" || len(old.Items) != 2 || old.Child != oldChild || old.N != 0 {
		t.Fatalf("%+v %v", old, e)
	}
	n := 7
	if e := BindInto(bodyContext("application/json", `42`), &n); e != nil || n != 42 {
		t.Fatal(n, e)
	}
	p := new(int)
	if e := BindInto(bodyContext("application/json", `null`), &p); e != nil || p != nil {
		t.Fatal(p, e)
	}
}
func FuzzBindingJSON(f *testing.F) {
	for _, s := range []string{`{}`, `{"Name":"x"}`, `[]`, `null`} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		if len(s) > 4096 {
			return
		}
		_, _ = Bind[struct{ Name string }](bodyContext("application/json", s))
	})
}
func FuzzBindingXML(f *testing.F) {
	for _, s := range []string{`<root/>`, `<root><Name>x</Name></root>`, `<!DOCTYPE x>`} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		if len(s) > 4096 {
			return
		}
		_, _ = Bind[struct{ Name string }](bodyContext("application/xml", s))
	})
}

type bindingJSONHook struct {
	ID   int `bind:"-"`
	Name string
}

func (v *bindingJSONHook) UnmarshalJSON(data []byte) error { v.ID = 999; v.Name = "hook"; return nil }

type bindingXMLHook struct {
	ID   int `bind:"-"`
	Name string
}

func (v *bindingXMLHook) UnmarshalXML(d *xml.Decoder, start xml.StartElement) error {
	if e := d.Skip(); e != nil {
		return e
	}
	v.ID = 999
	v.Name = "hook"
	return nil
}
func TestBindingBodyHooks(t *testing.T) {
	j := struct{ Hook bindingJSONHook }{Hook: bindingJSONHook{ID: 7}}
	if e := BindInto(bodyContext("application/json", `{"Hook":{}}`), &j); e != nil || j.Hook.ID != 7 || j.Hook.Name != "hook" {
		t.Fatal(j, e)
	}
	x := struct{ Hook bindingXMLHook }{Hook: bindingXMLHook{ID: 7}}
	if e := BindInto(bodyContext("application/xml", `<root><Hook/></root>`), &x); e != nil || x.Hook.ID != 7 || x.Hook.Name != "hook" {
		t.Fatal(x, e)
	}
}
func TestBindingBodyEmptyAndMedia(t *testing.T) {
	for _, media := range []string{"application/json", "TEXT/JSON; charset=utf-8", "application/vnd.a+json", "application/xml", "text/xml", "application/a+xml"} {
		for _, raw := range []string{"", " \n\t"} {
			n := 5
			if e := BindInto(bodyContext(media, raw), &n, BindingOptions{BodyOnly: true}); e != nil || n != 5 {
				t.Fatal(media, n, e)
			}
		}
	}
	for _, media := range []string{"application/jsonp", "application/json; charset=latin1", "text/xml; charset=ascii", "broken"} {
		if _, e := Bind[int](bodyContext(media, "5"), BindingOptions{IgnoreErrors: true}); e == nil {
			t.Fatal(media)
		}
	}
}
func TestBindingBodyLimits(t *testing.T) {
	for _, tc := range []struct {
		media, raw string
		cfg        BindingConfig
	}{{"application/json", `{"unknown":{"a":1}}`, BindingConfig{MaxFields: 1}}, {"application/json", `{"unknown":[1,2]}`, BindingConfig{MaxCollectionElements: 1}}, {"application/json", `{"unknown":{"a":1}}`, BindingConfig{MaxDepth: 1}}, {"application/xml", `<root><unknown><a/></unknown></root>`, BindingConfig{MaxDepth: 2}}, {"application/xml", `<root a="1" b="2"/>`, BindingConfig{MaxFields: 2}}} {
		c := bodyContext(tc.media, tc.raw)
		c.configuration, _ = New("/").Configure(WithConfig(tc.cfg))
		if _, e := Bind[struct{ Name string }](c, BindingOptions{IgnoreErrors: true}); !errors.Is(e, ErrBindingLimit) {
			t.Fatal(tc, e)
		}
	}
}

func TestBindingXMLExternalEntities(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { calls.Add(1); fmt.Fprint(w, "private-network-sentinel") }))
	defer server.Close()
	file := filepath.Join(t.TempDir(), "sentinel")
	if e := os.WriteFile(file, []byte("private-file-sentinel"), 0600); e != nil {
		t.Fatal(e)
	}
	for _, target := range []string{server.URL, "file://" + file} {
		raw := `<!DOCTYPE root [<!ENTITY ext SYSTEM "` + target + `">]><root><Name>&ext;</Name></root>`
		old := struct{ Name string }{"old"}
		if e := BindInto(bodyContext("application/xml", raw), &old, BindingOptions{IgnoreErrors: true}); e == nil || old.Name != "old" {
			t.Fatal(old, e)
		}
	}
	if calls.Load() != 0 {
		t.Fatal("external entity requested")
	}
}
func TestBindingStructuredCache(t *testing.T) {
	c := bodyContext("application/json", `{"Name":"wire","Count":3}`)
	c.Request.ContentLength = 0
	var wg sync.WaitGroup
	for range 12 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			v, e := Bind[struct{ Name string }](c, BindingOptions{BodyOnly: true})
			if e != nil || v.Name != "wire" {
				t.Errorf("%+v %v", v, e)
			}
		}()
	}
	wg.Wait()
	v, e := Bind[struct{ Count int }](c)
	if e != nil || v.Count != 3 {
		t.Fatal(v, e)
	}
	c.Request.Header.Set("Content-Type", "application/xml")
	if _, e := Bind[struct{ Name string }](c); e == nil {
		t.Fatal("parser switch accepted")
	}
}

type bindingFailureJSON string

func (v *bindingFailureJSON) UnmarshalJSON(data []byte) error {
	switch string(data) {
	case `"cancel"`:
		return fmt.Errorf("callback: %w", context.Canceled)
	case `"deadline"`:
		return context.DeadlineExceeded
	case `"panic"`:
		panic("private panic")
	case `"abort"`:
		return http.ErrAbortHandler
	default:
		return errors.New("private callback failure")
	}
}
func TestBindingBodyCallbackFailures(t *testing.T) {
	for _, mode := range []string{"cancel", "deadline", "panic"} {
		old := struct {
			Value bindingFailureJSON
			Name  string
		}{Name: "old"}
		e := BindInto(bodyContext("application/json", `{"Value":"`+mode+`","Name":"new"}`), &old, BindingOptions{IgnoreErrors: true})
		if e == nil || old.Name != "old" {
			t.Fatal(mode, old, e)
		}
		if strings.Contains(e.Error(), "private") {
			t.Fatal(e)
		}
	}
	c := bodyContext("application/json", `{"Value":"abort"}`)
	func() {
		defer func() {
			if recover() != http.ErrAbortHandler {
				t.Error("lost abort")
			}
		}()
		_, _ = Bind[struct{ Value bindingFailureJSON }](c)
		t.Error("missing abort")
	}()
	old := struct {
		Value bindingFailureJSON
		Name  string
	}{Name: "old"}
	if e := BindInto(bodyContext("application/json", `{"Value":"panic"}`), &old, BindingOptions{Exclude: []string{"Value"}}); e != nil || old.Name != "old" {
		t.Fatal(old, e)
	}
}
func TestBindingBodySchemaPreflight(t *testing.T) {
	for _, target := range []func() error{
		func() error {
			_, e := Bind[struct {
				Raw string `xml:",innerxml"`
			}](bodyContext("application/xml", `<root/>`), BindingOptions{IgnoreErrors: true})
			return e
		},
		func() error {
			_, e := Bind[struct{ Map map[string]string }](bodyContext("application/xml", `<root/>`), BindingOptions{IgnoreErrors: true})
			return e
		},
		func() error {
			_, e := Bind[struct {
				A string `json:"same"`
				B string `json:"SAME"`
			}](bodyContext("application/json", `{}`), BindingOptions{IgnoreErrors: true})
			return e
		},
	} {
		if e := target(); e == nil {
			t.Fatal("invalid schema accepted")
		}
	}
}

type bindingNamespaceHook struct{ Value string }

func (v *bindingNamespaceHook) UnmarshalXML(d *xml.Decoder, start xml.StartElement) error {
	if start.Name.Space != "urn:custom" {
		return errors.New("namespace lost")
	}
	var wire struct {
		Value string `xml:"urn:custom value"`
	}
	if e := d.DecodeElement(&wire, &start); e != nil {
		return e
	}
	v.Value = wire.Value
	return nil
}
func TestBindingXMLInheritedCustomNamespace(t *testing.T) {
	v, e := Bind[struct {
		Hook bindingNamespaceHook `xml:"urn:custom hook"`
	}](bodyContext("application/xml", `<root xmlns:c="urn:custom"><c:hook><c:value>resolved</c:value></c:hook></root>`))
	if e != nil || v.Hook.Value != "resolved" {
		t.Fatal(v, e)
	}
}

func TestBindingStructuredExactByteLimits(t *testing.T) {
	for _, tc := range []struct{ media, raw string }{{"application/json", `{"Name":"x"}`}, {"application/xml", `<root><Name>x</Name></root>`}} {
		for _, delta := range []int64{0, -1} {
			c := bodyContext(tc.media, tc.raw)
			cap := int64(len(tc.raw)) + delta
			var option ConfigurationOption
			if tc.media == "application/json" {
				option = WithConfig(JSONConfig{MaxBodyBytes: cap})
			} else {
				option = WithConfig(XMLConfig{MaxBodyBytes: cap})
			}
			c.configuration, _ = New("/").Configure(option)
			_, e := Bind[struct{ Name string }](c, BindingOptions{IgnoreErrors: true})
			if delta == 0 && e != nil || delta < 0 && !errors.Is(e, ErrBindingLimit) {
				t.Fatal(tc.media, delta, e)
			}
		}
	}
}

type bindingFailureXML string

func (v *bindingFailureXML) UnmarshalXML(d *xml.Decoder, start xml.StartElement) error {
	var mode string
	if e := d.DecodeElement(&mode, &start); e != nil {
		return e
	}
	*v = bindingFailureXML(mode)
	switch mode {
	case "cancel":
		return fmt.Errorf("callback: %w", context.Canceled)
	case "deadline":
		return errors.Join(errors.New("private"), context.DeadlineExceeded)
	case "panic":
		panic("private non-error panic")
	case "abort":
		return http.ErrAbortHandler
	case "wrapped-abort":
		return fmt.Errorf("wrapped: %w", http.ErrAbortHandler)
	default:
		return errors.New("private ordinary failure")
	}
}
func TestBindingXMLCallbackFailures(t *testing.T) {
	type child struct{ Name string }
	type model struct {
		Child *child
		Value bindingFailureXML
		Name  string
	}
	makeOld := func() (model, *child) {
		p := &child{Name: "old-child"}
		return model{Child: p, Value: "old-value", Name: "old"}, p
	}
	body := func(mode string) *Context {
		return bodyContext("application/xml", `<root><Child><Name>new-child</Name></Child><Name>body-name</Name><Value>`+mode+`</Value></root>`)
	}
	for _, mode := range []string{"ordinary", "wrapped-abort", "cancel", "deadline", "panic"} {
		for _, ignore := range []bool{false, true} {
			old, alias := makeOld()
			c := body(mode)
			c.rawQuery = "Name=query"
			e := BindInto(c, &old, BindingOptions{IgnoreErrors: ignore})
			ordinary := mode == "ordinary" || mode == "wrapped-abort"
			if ordinary && ignore {
				if e != nil || old.Name != "query" || old.Child != alias || old.Value != "old-value" {
					t.Fatalf("%s %+v %v", mode, old, e)
				}
			} else {
				if e == nil || old.Name != "old" || old.Child != alias || old.Value != "old-value" {
					t.Fatalf("%s %+v %v", mode, old, e)
				}
			}
			if alias.Name != "old-child" {
				t.Fatal("mutated original alias")
			}
			if mode == "cancel" && !errors.Is(e, context.Canceled) {
				t.Fatal(e)
			}
			if mode == "deadline" && !errors.Is(e, context.DeadlineExceeded) {
				t.Fatal(e)
			}
			if mode == "panic" {
				var fault *BindingError
				if !errors.As(e, &fault) || fault.Kind != BindingErrorConfiguration || strings.Contains(e.Error(), "private") {
					t.Fatal(e)
				}
			}
		}
	}
	old, alias := makeOld()
	func() {
		defer func() {
			if recover() != http.ErrAbortHandler {
				t.Error("lost exact abort")
			}
		}()
		_ = BindInto(body("abort"), &old, BindingOptions{IgnoreErrors: true})
		t.Error("missing abort")
	}()
	if old.Child != alias || old.Name != "old" || alias.Name != "old-child" {
		t.Fatal(old)
	}
	old, alias = makeOld()
	if e := BindInto(body("panic"), &old, BindingOptions{Exclude: []string{"Value"}}); e != nil || old.Value != "old-value" || old.Name != "body-name" || alias.Name != "old-child" {
		t.Fatal(old, e)
	}
}
func TestBindingCategoryDepthCaps(t *testing.T) {
	for _, tc := range []struct {
		media, raw string
		depth      int
	}{{"application/json", `{"unknown":{"leaf":1}}`, 2}, {"application/xml", `<root><unknown><leaf/></unknown></root>`, 3}} {
		for _, category := range []bool{false, true} {
			for _, delta := range []int{0, -1} {
				c := bodyContext(tc.media, tc.raw)
				bindingDepth, categoryDepth := 10, 10
				if category {
					categoryDepth = tc.depth + delta
				} else {
					bindingDepth = tc.depth + delta
				}
				var opt ConfigurationOption
				if tc.media == "application/json" {
					opt = WithConfig(JSONConfig{MaxDepth: categoryDepth})
				} else {
					opt = WithConfig(XMLConfig{MaxDepth: categoryDepth})
				}
				c.configuration, _ = New("/").Configure(opt, WithConfig(BindingConfig{MaxDepth: bindingDepth}))
				_, e := Bind[struct{ Name string }](c, BindingOptions{IgnoreErrors: true})
				if delta == 0 && e != nil || delta < 0 && !errors.Is(e, ErrBindingLimit) {
					t.Fatal(tc.media, category, delta, e)
				}
			}
		}
	}
}

var bindingNonIdempotentCalls int

type bindingNonIdempotent string

func (v *bindingNonIdempotent) UnmarshalText(data []byte) error {
	bindingNonIdempotentCalls++
	if !strings.HasPrefix(string(data), "wire:") {
		return errors.New("already decoded")
	}
	*v = bindingNonIdempotent(strings.TrimPrefix(string(data), "wire:"))
	return nil
}

type bindingDecodedJSON struct {
	Value  bindingNonIdempotent
	Values []bindingNonIdempotent
}

func (v *bindingDecodedJSON) UnmarshalJSON([]byte) error {
	v.Value = "expanded"
	v.Values = []bindingNonIdempotent{"collection"}
	return nil
}

type bindingDecodedXML struct {
	Value  bindingNonIdempotent
	Values []bindingNonIdempotent
}

func (v *bindingDecodedXML) UnmarshalXML(d *xml.Decoder, start xml.StartElement) error {
	v.Value = "expanded"
	v.Values = []bindingNonIdempotent{"collection"}
	return d.Skip()
}
func TestBindingDecodedResultsOnce(t *testing.T) {
	for _, tc := range []struct{ media, raw string }{{"application/json", `{"Value":"wire:value"}`}, {"application/xml", `<root><Value>wire:value</Value></root>`}} {
		bindingNonIdempotentCalls = 0
		v, e := Bind[struct{ Value bindingNonIdempotent }](bodyContext(tc.media, tc.raw))
		if e != nil || v.Value != "value" || bindingNonIdempotentCalls != 1 {
			t.Fatal(tc.media, v, e, bindingNonIdempotentCalls)
		}
	}
	bindingNonIdempotentCalls = 0
	j, e := Bind[bindingDecodedJSON](bodyContext("application/json", `{}`))
	if e != nil || j.Value != "expanded" || len(j.Values) != 1 || j.Values[0] != "collection" || bindingNonIdempotentCalls != 0 {
		t.Fatal(j, e, bindingNonIdempotentCalls)
	}
	bindingNonIdempotentCalls = 0
	x, e := Bind[bindingDecodedXML](bodyContext("application/xml", `<root/>`))
	if e != nil || x.Value != "expanded" || len(x.Values) != 1 || x.Values[0] != "collection" || bindingNonIdempotentCalls != 0 {
		t.Fatal(x, e, bindingNonIdempotentCalls)
	}
}
func TestBindingEmptyStructPresence(t *testing.T) {
	type child struct {
		ID   int
		Name string
	}
	type model struct{ Child *child }
	for _, tc := range []struct{ media, raw string }{{"application/json", `{"Child":{}}`}, {"application/xml", `<root><Child/></root>`}} {
		v, e := Bind[model](bodyContext(tc.media, tc.raw))
		if e != nil || v.Child == nil {
			t.Fatal(tc.media, v, e)
		}
		v, e = Bind[model](bodyContext(tc.media, tc.raw), BindingOptions{Exclude: []string{"Child.ID"}})
		if e != nil || v.Child == nil {
			t.Fatal(tc.media, v, e)
		}
		alias := &child{ID: 7, Name: "old"}
		v = model{alias}
		if e := BindInto(bodyContext(tc.media, tc.raw), &v, BindingOptions{Exclude: []string{"Child.ID"}}); e != nil || v.Child.ID != 7 || v.Child.Name != "old" || alias.Name != "old" {
			t.Fatal(v, e)
		}
		v, e = Bind[model](bodyContext(tc.media, tc.raw), BindingOptions{Exclude: []string{"Child"}})
		if e != nil || v.Child != nil {
			t.Fatal(v, e)
		}
	}
}

type bindingCollectionItem struct {
	ID   int `bind:"-"`
	Name string
}
type bindingXMLCollection []bindingCollectionItem

func (v *bindingXMLCollection) UnmarshalXML(d *xml.Decoder, start xml.StartElement) error {
	var mode string
	if e := d.DecodeElement(&mode, &start); e != nil {
		return e
	}
	if mode == "bad" {
		return errors.New("bad collection")
	}
	*v = bindingXMLCollection{{ID: 999, Name: "decoded"}}
	return nil
}
func TestBindingXMLCollectionCustomFirst(t *testing.T) {
	type model struct {
		Items bindingXMLCollection
		Name  string
	}
	old := model{Items: bindingXMLCollection{{ID: 7, Name: "old"}, {ID: 8, Name: "tail"}}, Name: "old"}
	alias := old.Items
	if e := BindInto(bodyContext("application/xml", `<root><Items>good</Items></root>`), &old); e != nil || old.Items[0].Name != "decoded" || old.Items[0].ID != 7 || len(old.Items) != 2 || alias[0].Name != "old" {
		t.Fatal(old, e)
	}
	for _, ignore := range []bool{false, true} {
		before := old
		c := bodyContext("application/xml", `<root><Items>bad</Items><Name>body</Name></root>`)
		c.rawQuery = "Name=query"
		e := BindInto(c, &old, BindingOptions{IgnoreErrors: ignore})
		if ignore {
			if e != nil || old.Name != "query" {
				t.Fatal(old, e)
			}
		} else if e == nil || old.Name != before.Name {
			t.Fatal(old, e)
		}
		if alias[0].Name != "old" {
			t.Fatal("mutated alias")
		}
	}
}

type bindingNonfiniteJSON struct{ Number float64 }

func (v *bindingNonfiniteJSON) UnmarshalJSON([]byte) error { v.Number = math.NaN(); return nil }
func TestBindingDecodedGuards(t *testing.T) {
	for _, tc := range []struct{ media, raw string }{{"application/json", `"wire:pointer"`}, {"application/xml", `<value>wire:pointer</value>`}} {
		bindingNonIdempotentCalls = 0
		v, e := Bind[*bindingNonIdempotent](bodyContext(tc.media, tc.raw), BindingOptions{BodyOnly: true})
		if e != nil || v == nil || *v != "pointer" || bindingNonIdempotentCalls != 1 {
			t.Fatal(v, e, bindingNonIdempotentCalls)
		}
	}
	old := bindingNonfiniteJSON{Number: 5}
	if e := BindInto(bodyContext("application/json", `{}`), &old); e == nil || old.Number != 5 {
		t.Fatal(old, e)
	}
	if e := BindInto(bodyContext("application/json", `{}`), &old, BindingOptions{Exclude: []string{"Number"}}); e != nil || old.Number != 5 {
		t.Fatal(old, e)
	}
	if e := BindInto(bodyContext("application/json", `{}`), &old, BindingOptions{NoOverwrite: true}); e != nil || old.Number != 5 {
		t.Fatal(old, e)
	}
}

func TestBindingDecodedSourceReplacement(t *testing.T) {
	type item struct{ Value bindingNonIdempotent }
	type model struct {
		Value bindingNonIdempotent
		Items []item
	}
	for _, tc := range []struct{ media, raw string }{{"application/json", `{"Value":"wire:body","Items":[{"Value":"wire:item"}]}`}, {"application/xml", `<root><Value>wire:body</Value><Items><Value>wire:item</Value></Items></root>`}} {
		bindingNonIdempotentCalls = 0
		c := bodyContext(tc.media, tc.raw)
		c.rawQuery = "Value=wire:query&Items[0].Value=wire:query-item"
		v, e := Bind[model](c)
		if e != nil || v.Value != "query" || len(v.Items) != 1 || v.Items[0].Value != "query-item" || bindingNonIdempotentCalls != 4 {
			t.Fatal(tc.media, v, e, bindingNonIdempotentCalls)
		}
		bindingNonIdempotentCalls = 0
		c = bodyContext(tc.media, tc.raw)
		c.rawQuery = "Value=wire:query"
		v, e = Bind[model](c)
		if e != nil || v.Value != "query" || v.Items[0].Value != "item" || bindingNonIdempotentCalls != 3 {
			t.Fatal("selected body sibling", tc.media, v, e, bindingNonIdempotentCalls)
		}
		bindingNonIdempotentCalls = 0
		c = bodyContext(tc.media, tc.raw)
		v, e = Bind[model](c)
		if e != nil || v.Value != "body" || v.Items[0].Value != "item" || bindingNonIdempotentCalls != 2 {
			t.Fatal("retained body", tc.media, v, e, bindingNonIdempotentCalls)
		}
	}
}
func TestBindingDecodedFormReplacement(t *testing.T) {
	type model struct {
		Value  bindingNonIdempotent
		Values []bindingNonIdempotent
	}
	cfg := DefaultBindingConfig()
	root := bindingNode()
	if e := bindingExpand(root, nil, reflect.ValueOf(model{Value: "body", Values: []bindingNonIdempotent{"body-item"}}), 0, cfg, 0); e != nil {
		t.Fatal(e)
	}
	bindingMarkDecoded(root)
	if e := bindingAdd(root, reflect.TypeFor[model](), Dictionary{"Value": "wire:form", "Values": []string{"wire:first", "wire:second"}}, 3, cfg); e != nil {
		t.Fatal(e)
	}
	bindingNonIdempotentCalls = 0
	p := bindingPolicy{config: cfg}
	v, e := p.apply(reflect.ValueOf(model{}), root, "", 0)
	if e != nil {
		t.Fatal(e)
	}
	result := v.Interface().(model)
	if result.Value != "form" || len(result.Values) != 2 || result.Values[0] != "first" || result.Values[1] != "second" || bindingNonIdempotentCalls != 3 {
		t.Fatal(result, bindingNonIdempotentCalls)
	}
}
