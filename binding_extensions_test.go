package nancygx

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"

	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

func TestExtensionModelRawSelectionAndGuards(t *testing.T) {
	type child struct {
		ID   int
		Name string
	}
	type model struct {
		Count int
		Name  string
		Child *child
	}
	calls := 0
	app, err := New("/").ConfigureBinding(WithModelBinder[model]("custom", func(_ context.Context, in ModelBindingInput) (BindingResult[model], error) {
		calls++
		if in.Values["Count"] != "not-an-int" || in.Values["FirstName"] != "Ada" {
			t.Fatalf("raw snapshot: %#v", in.Values)
		}
		in.Header.Set("X-Input", "mutated")
		in.Options.Exclude[0] = "Name"
		return BindingResult[model]{Value: model{Count: 42, Name: "derived", Child: &child{ID: 999, Name: "new"}}, Present: true}, nil
	}))
	if err != nil {
		t.Fatal(err)
	}
	c := newContext(httptest.NewRequest("POST", "/", strings.NewReader(`{"Count":"not-an-int","FirstName":"Ada"}`)), Route{}, nil)
	c.Request.Header.Set("Content-Type", "application/json")
	c.Request.Header.Set("X-Input", "original")
	c.scope = &requestScope{}
	c.configuration = app
	old := &child{ID: 7, Name: "old"}
	got := model{Child: old}
	if err = BindInto(c, &got, BindingOptions{Exclude: []string{"Child.ID"}}); err != nil {
		t.Fatal(err)
	}
	if got.Child.ID != 7 || got.Child.Name != "new" || got.Name != "derived" || got.Count != 42 || old.Name != "old" || calls != 1 || c.Request.Header.Get("X-Input") != "original" {
		t.Fatalf("policy: %+v old=%+v calls=%d", got, old, calls)
	}
}

func TestExtensionConverterStructuredNoOverwrite(t *testing.T) {
	type child struct {
		ID   int
		Name string
	}
	type model struct{ Child child }
	calls := 0
	app, err := New("/").ConfigureBinding(WithBindingConverter[child]("child", func(_ context.Context, in BindingValueInput) (child, error) {
		calls++
		return child{ID: 99, Name: "fill"}, nil
	}))
	if err != nil {
		t.Fatal(err)
	}
	c := bindingContext("Child.Name=wire")
	c.configuration = app
	got := model{Child: child{ID: 7}}
	if err = BindInto(c, &got, BindingOptions{NoOverwrite: true}); err != nil {
		t.Fatal(err)
	}
	if calls != 1 || got.Child.ID != 7 || got.Child.Name != "fill" {
		t.Fatalf("%+v calls=%d", got, calls)
	}
}

func TestExtensionBodyAndConverterCounts(t *testing.T) {
	type model struct {
		A int
		B int
	}
	counts := map[string]int{}
	app, e := New("/").ConfigureBinding(WithBindingConverter[int]("int", func(_ context.Context, in BindingValueInput) (int, error) {
		counts[in.Field]++
		switch v := in.Value.(type) {
		case json.Number:
			n, _ := v.Int64()
			return int(n), nil
		case string:
			if v == "3" {
				return 3, nil
			}
		}
		return 0, fmt.Errorf("bad")
	}))
	if e != nil {
		t.Fatal(e)
	}
	c := newContext(httptest.NewRequest("POST", "/?A=3", strings.NewReader(`{"A":1,"B":2}`)), Route{}, nil)
	c.Request.Header.Set("Content-Type", "application/json")
	c.scope = &requestScope{}
	c.configuration = app
	got, e := Bind[model](c)
	if e != nil || got.A != 3 || got.B != 2 || counts["A"] != 2 || counts["B"] != 1 {
		t.Fatalf("%+v counts=%v err=%v", got, counts, e)
	}
}
func TestExtensionErrorsAreFatal(t *testing.T) {
	type model struct{ Name string }
	cases := []struct {
		name string
		f    func() error
		kind BindingErrorKind
	}{
		{"cancel", func() error { return errors.Join(errors.New("ordinary"), context.Canceled) }, BindingErrorCanceled},
		{"paniccancel", func() error { panic(context.Canceled) }, BindingErrorConfiguration},
		{"wrappedconfig", func() error {
			return &ExecutionError{Stage: StageHandler, Cause: &BindingError{Kind: BindingErrorConfiguration, Cause: errors.New("secret")}}
		}, BindingErrorConfiguration},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			app, e := New("/").ConfigureBinding(WithBindingConverter[string]("string", func(context.Context, BindingValueInput) (string, error) { return "", tc.f() }))
			if e != nil {
				t.Fatal(e)
			}
			c := bindingContext("Name=input")
			c.configuration = app
			got := model{Name: "old"}
			e = BindInto(c, &got, BindingOptions{IgnoreErrors: true})
			var b *BindingError
			var x *ExecutionError
			if !errors.As(e, &b) || b.Kind != tc.kind || !errors.As(e, &x) || x.Stage != StageBinding || got.Name != "old" {
				t.Fatalf("%+v %v %#v", got, e, b)
			}
		})
	}
}
func TestExtensionCustomMediaOwnership(t *testing.T) {
	type model struct {
		Name string
		ID   int
	}
	calls := 0
	app, e := New("/").ConfigureBinding(WithBodyDeserializer[model]("custom", "application/x-demo", BodyDeserializerConfig{MaxBodyBytes: 4}, func(_ context.Context, in BodyBindingInput) (BindingResult[model], error) {
		calls++
		name := string(in.Body)
		in.Body[0] = 'X'
		in.Parameters["charset"] = "bad"
		in.Options.Exclude[0] = "Name"
		return BindingResult[model]{Value: model{Name: name, ID: 999}, Present: true}, nil
	}))
	if e != nil {
		t.Fatal(e)
	}
	c := newContext(httptest.NewRequest("POST", "/", strings.NewReader("data")), Route{}, nil)
	c.Request.Header.Set("Content-Type", "application/x-demo")
	c.scope = &requestScope{}
	c.configuration = app
	for i := 0; i < 2; i++ {
		m := model{ID: 7}
		if e = BindInto(c, &m, BindingOptions{Exclude: []string{"ID"}}); e != nil || m.Name != "data" || m.ID != 7 {
			t.Fatalf("%+v %v", m, e)
		}
	}
	if calls != 2 {
		t.Fatal(calls)
	}
}
func TestExtensionHostParsedForm(t *testing.T) {
	type model struct{ Name string }
	c := newContext(httptest.NewRequest("POST", "/?Name=query", strings.NewReader("Name=body")), Route{}, nil)
	c.Request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	c.scope = &requestScope{}
	if e := c.Request.ParseForm(); e != nil {
		t.Fatal(e)
	}
	got, e := Bind[model](c, BindingOptions{BodyOnly: true})
	if e != nil || got.Name != "body" {
		t.Fatalf("%+v %v", got, e)
	}
}

func TestExtensionRegistrationAndInclude(t *testing.T) {
	f := func(context.Context, BindingValueInput) (string, error) { return "custom", nil }
	base := New("/")
	one, e := base.ConfigureBinding(WithBindingConverter[string]("string", f))
	if e != nil {
		t.Fatal(e)
	}
	for _, o := range []BindingExtensionOption{WithBindingConverter[string]("other", f), WithBindingConverter[int]("string", func(context.Context, BindingValueInput) (int, error) { return 0, nil }), ReplaceBindingConverter[string]("missing", f), WithBindingConverter[string]("nil", nil)} {
		if _, e := one.ConfigureBinding(o); !errors.Is(e, ErrInvalidConfiguration) || !errors.Is(e, ErrInvalidBinding) {
			t.Fatalf("invalid: %v", e)
		}
	}
	replaced, e := one.ConfigureBinding(ReplaceBindingConverter[string]("string", f))
	if e != nil || len(replaced.bindingExtensions) != 1 || len(base.bindingExtensions) != 0 {
		t.Fatal(e)
	}
	included := base.Include(one)
	if len(included.bindingExtensions) != 1 || len(base.bindingExtensions) != 0 {
		t.Fatal("include isolation")
	}
	defer func() {
		if recover() == nil {
			t.Fatal("duplicate Include accepted")
		}
	}()
	included.Include(one)
}
func TestExtensionPointersAndExcluded(t *testing.T) {
	type model struct {
		A      *int
		B      *int
		Secret int
	}
	pointer, pointee := 0, 0
	app, e := New("/").ConfigureBinding(WithBindingConverter[int]("int", func(context.Context, BindingValueInput) (int, error) { pointee++; return 4, nil }), WithBindingConverter[*int]("ptr", func(_ context.Context, in BindingValueInput) (*int, error) {
		pointer++
		if in.Value == nil {
			return nil, nil
		}
		v := 5
		return &v, nil
	}))
	if e != nil {
		t.Fatal(e)
	}
	c := newContext(httptest.NewRequest("POST", "/", strings.NewReader(`{"A":1,"B":null,"Secret":2}`)), Route{}, nil)
	c.scope = &requestScope{}
	c.configuration = app
	c.Request.Header.Set("Content-Type", "application/json")
	got, e := Bind[model](c, BindingOptions{Exclude: []string{"Secret"}})
	if e != nil || got.A == nil || *got.A != 5 || got.B != nil || pointer != 2 || pointee != 0 {
		t.Fatalf("%+v %d/%d %v", got, pointer, pointee, e)
	}
}
func TestExtensionRawUnknownCollectionsAndBodyOnly(t *testing.T) {
	type model struct {
		Name string
		N    int
	}
	calls := 0
	app, e := New("/").ConfigureBinding(WithModelBinder[model]("model", func(_ context.Context, in ModelBindingInput) (BindingResult[model], error) {
		calls++
		if in.Values["First"] != "Ada" || in.Values["Last"] != "Lovelace" {
			t.Fatalf("%#v", in.Values)
		}
		if arr, ok := in.Values["Extra"].([]any); !ok || len(arr) != 1 {
			t.Fatalf("collection: %#v", in.Values)
		}
		return BindingResult[model]{Value: model{Name: "Ada Lovelace"}, Present: true}, nil
	}))
	if e != nil {
		t.Fatal(e)
	}
	c := newContext(httptest.NewRequest("POST", "/", strings.NewReader(`{"First":"Ada","Last":"Lovelace","Extra":[1]}`)), Route{}, nil)
	c.Request.Header.Set("Content-Type", "application/json")
	c.scope = &requestScope{}
	c.configuration = app
	if _, e = Bind[model](c); e != nil {
		t.Fatal(e)
	}
	empty := newContext(httptest.NewRequest("GET", "/", nil), Route{}, nil)
	empty.scope = &requestScope{}
	empty.configuration = app
	if _, e = Bind[model](empty, BindingOptions{BodyOnly: true}); e != nil || calls != 1 {
		t.Fatalf("calls=%d %v", calls, e)
	}
}
func TestExtensionPreparsedMultipartBorrowedLifetime(t *testing.T) {
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	part, e := w.CreateFormFile("Files[0].File", "host.txt")
	if e != nil {
		t.Fatal(e)
	}
	io.WriteString(part, "payload")
	w.Close()
	c := newContext(httptest.NewRequest("POST", "/", &body), Route{}, nil)
	c.Request.Header.Set("Content-Type", w.FormDataContentType())
	c.scope = &requestScope{}
	if e = c.Request.ParseMultipartForm(0); e != nil {
		t.Fatal(e)
	}
	defer c.Request.MultipartForm.RemoveAll()
	fh := c.Request.MultipartForm.File["Files[0].File"][0]
	host, e := fh.Open()
	if e != nil {
		t.Fatal(e)
	}
	defer host.Close()
	type item struct{ File UploadedFile }
	type model struct{ Files []*item }
	var got model
	var files []UploadedFile
	var bindErr, uploadErr error
	var wg sync.WaitGroup
	wg.Add(2)
	go func() { defer wg.Done(); got, bindErr = Bind[model](c) }()
	go func() { defer wg.Done(); files, uploadErr = Uploads(c) }()
	wg.Wait()
	if bindErr != nil || uploadErr != nil || len(got.Files) != 1 || len(files) != 1 {
		t.Fatalf("%+v %v %v", got, bindErr, uploadErr)
	}
	guarded := model{Files: []*item{{File: UploadedFile{filename: "server-owned"}}}}
	oldItem := guarded.Files[0]
	if err := BindInto(c, &guarded, BindingOptions{Exclude: []string{"Files[].File"}}); err != nil || guarded.Files[0].File.Filename() != "server-owned" || oldItem.File.Filename() != "server-owned" {
		t.Fatalf("nested guard: %+v %v", guarded, err)
	}
	a, e := got.Files[0].File.Open()
	if e != nil {
		t.Fatal(e)
	}
	b, e := files[0].Open()
	if e != nil {
		t.Fatal(e)
	}
	data, _ := io.ReadAll(a)
	other, _ := io.ReadAll(b)
	if string(data) != "payload" || string(other) != "payload" {
		t.Fatal("independent readers")
	}
	New("/").finishRequest(c)
	if _, e = a.Read(make([]byte, 1)); !errors.Is(e, ErrUploadClosed) {
		t.Fatal(e)
	}
	again, e := fh.Open()
	if e != nil {
		t.Fatalf("host resource removed: %v", e)
	}
	again.Close()
	if _, e = host.Seek(0, io.SeekStart); e != nil {
		t.Fatal(e)
	}

}

func TestExtensionCustomBodyBoundsAndPreflight(t *testing.T) {
	type model struct{ Name string }
	for _, tc := range []struct {
		name, media, body string
		limit             int64
		kind              BindingErrorKind
		calls             int
	}{
		{"cap", "application/x-custom", "12345", 4, BindingErrorLimit, 0},
		{"jsonsyntax", "application/json", `{"Name":`, 100, BindingErrorInput, 0},
		{"xmlunsafe", "application/xml", `<!DOCTYPE x><x/>`, 100, BindingErrorConfiguration, 0},
		{"whitespacecustom", "application/x-custom", "   ", 100, "", 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			app, e := New("/").ConfigureBinding(WithBodyDeserializer[model]("body", tc.media, BodyDeserializerConfig{MaxBodyBytes: tc.limit}, func(context.Context, BodyBindingInput) (BindingResult[model], error) {
				calls++
				return BindingResult[model]{Value: model{Name: "ok"}, Present: true}, nil
			}))
			if e != nil {
				t.Fatal(e)
			}
			c := newContext(httptest.NewRequest("POST", "/", strings.NewReader(tc.body)), Route{}, nil)
			c.Request.Header.Set("Content-Type", tc.media)
			c.scope = &requestScope{}
			c.configuration = app
			_, e = Bind[model](c)
			var b *BindingError
			if tc.kind != "" && (!errors.As(e, &b) || b.Kind != tc.kind) {
				t.Fatalf("%v %#v", e, b)
			}
			if tc.kind == "" && e != nil {
				t.Fatal(e)
			}
			if calls != tc.calls {
				t.Fatal(calls)
			}
		})
	}
}
func TestExtensionGuardedStructuredConvertersAcrossSources(t *testing.T) {
	type child struct {
		ID     int
		Secret string `bind:"-"`
		Name   string
	}
	type model struct{ Child *child }
	for _, tc := range []struct{ media, body string }{{"application/json", `{"Child":{"ID":1,"Name":"wire"}}`}, {"application/xml", `<model><Child><ID>1</ID><Name>wire</Name></Child></model>`}, {"application/x-www-form-urlencoded", "Child.Name=wire"}} {
		t.Run(tc.media, func(t *testing.T) {
			calls := 0
			app, e := New("/").ConfigureBinding(WithBindingConverter[child]("child", func(context.Context, BindingValueInput) (child, error) {
				calls++
				return child{ID: 999, Secret: "attack", Name: "converted"}, nil
			}))
			if e != nil {
				t.Fatal(e)
			}
			c := newContext(httptest.NewRequest("POST", "/", strings.NewReader(tc.body)), Route{}, nil)
			c.Request.Header.Set("Content-Type", tc.media)
			c.scope = &requestScope{}
			c.configuration = app
			old := &child{ID: 7, Secret: "protected", Name: "old"}
			got := model{Child: old}
			if e = BindInto(c, &got, BindingOptions{Exclude: []string{"Child.ID"}}); e != nil || got.Child.ID != 7 || got.Child.Secret != "protected" || got.Child.Name != "converted" || old.Name != "old" || calls != 1 {
				t.Fatalf("%+v calls=%d %v", got.Child, calls, e)
			}
		})
	}
}
func TestExtensionUnknownCanonicalCollision(t *testing.T) {
	type model struct {
		Name string `json:"wire"`
	}
	app, e := New("/").ConfigureBinding(WithModelBinder[model]("model", func(context.Context, ModelBindingInput) (BindingResult[model], error) {
		t.Fatal("collision reached callback")
		return BindingResult[model]{}, nil
	}))
	if e != nil {
		t.Fatal(e)
	}
	c := newContext(httptest.NewRequest("POST", "/", strings.NewReader(`{"wire":"a","Name":"b"}`)), Route{}, nil)
	c.scope = &requestScope{}
	c.configuration = app
	c.Request.Header.Set("Content-Type", "application/json")
	if _, e = Bind[model](c); e == nil {
		t.Fatal("collision accepted")
	}
}

func TestExtensionSnapshotTypedOwnership(t *testing.T) {
	type child struct {
		Name  string
		Tags  []string
		Map   map[string][]string
		Array [1]string
	}
	type model struct{ Child child }
	route := child{Name: "original", Tags: []string{"tag"}, Map: map[string][]string{"a": {"map"}}, Array: [1]string{"array"}}
	app, e := New("/").ConfigureBinding(WithModelBinder[model]("model", func(_ context.Context, in ModelBindingInput) (BindingResult[model], error) {
		extra := in.Values["Extra"].(Dictionary)
		extra["Name"] = "mutated"
		d := in.Values["Child"].(Dictionary)
		d["Tags"].([]any)[0] = "changed"
		d["Map"].(Dictionary)["a"].([]any)[0] = "changed"
		d["Array"].([]any)[0] = "changed"
		return BindingResult[model]{}, nil
	}))
	if e != nil {
		t.Fatal(e)
	}
	c := newContext(httptest.NewRequest("GET", "/", nil), Route{}, nil)
	c.scope = &requestScope{}
	c.configuration = app
	extra := map[string]string{"Name": "original"}
	c.RouteValues = Dictionary{"Child": route, "Extra": extra}
	if _, e = Bind[model](c); e != nil {
		var b *BindingError
		errors.As(e, &b)
		t.Fatalf("%v %#v", e, b)
	}
	if extra["Name"] != "original" {
		t.Fatal("unknown route snapshot mutated")
	}
	if route.Tags[0] != "tag" || route.Map["a"][0] != "map" || route.Array[0] != "array" {
		t.Fatal("snapshot mutated route")
	}
}
func TestExtensionXMLRawCanonicalSnapshot(t *testing.T) {
	type nested struct{ Name string }
	type model struct {
		Count int    `xml:"count,attr"`
		Child nested `xml:"nested"`
		Text  string `xml:",chardata"`
	}
	app, e := New("/").ConfigureBinding(WithModelBinder[model]("model", func(_ context.Context, in ModelBindingInput) (BindingResult[model], error) {
		if in.Values["Count"] != "not-an-int" || in.Values["Child"].(Dictionary)["Name"] != "Ada" || in.Values["Unknown"].(Dictionary)["Leaf"] != "raw" {
			t.Fatalf("%#v", in.Values)
		}
		return BindingResult[model]{Value: model{Count: 42}, Present: true}, nil
	}))
	if e != nil {
		t.Fatal(e)
	}
	c := newContext(httptest.NewRequest("POST", "/", strings.NewReader(`<model count="not-an-int"><nested><Name>Ada</Name></nested><Unknown><Leaf>raw</Leaf></Unknown></model>`)), Route{}, nil)
	c.Request.Header.Set("Content-Type", "application/xml")
	c.scope = &requestScope{}
	c.configuration = app
	if got, e := Bind[model](c); e != nil || got.Count != 42 {
		t.Fatalf("%+v %v", got, e)
	}
}

func TestExtensionNestedFatalErrorTrees(t *testing.T) {
	for _, kind := range []BindingErrorKind{BindingErrorConfiguration, BindingErrorLimit, BindingErrorCanceled} {
		t.Run(string(kind), func(t *testing.T) {
			cause := errors.New("private-original")
			fatal := &BindingError{Kind: kind, Cause: cause}
			original := &ExecutionError{Stage: StageHandler, Cause: &BindingError{Kind: BindingErrorInput, Cause: errors.Join(errors.New("ordinary"), fatal)}}
			app, e := New("/").ConfigureBinding(WithBindingConverter[string]("value", func(context.Context, BindingValueInput) (string, error) { return "bad", original }))
			if e != nil {
				t.Fatal(e)
			}
			c := bindingContext("Name=value")
			c.configuration = app
			got := struct{ Name string }{"old"}
			e = BindInto(c, &got, BindingOptions{IgnoreErrors: true})
			var b *BindingError
			var x *ExecutionError
			if !errors.As(e, &b) || b.Kind != kind || !errors.As(e, &x) || x.Stage != StageBinding || !errors.Is(e, cause) || got.Name != "old" {
				t.Fatalf("%+v %v %#v", got, e, b)
			}
		})
	}
}
func TestExtensionHeaderOnlyAndConcurrentSnapshots(t *testing.T) {
	type model struct {
		Name string
		ID   int
	}
	app, e := New("/").ConfigureBinding(WithModelBinder[model]("headers", func(_ context.Context, in ModelBindingInput) (BindingResult[model], error) {
		if in.Header.Get("X-Name") != "Ada" {
			t.Error("header alias")
		}
		in.Header.Set("X-Name", "mutated")
		return BindingResult[model]{Value: model{Name: "Ada", ID: 99}, Present: true}, nil
	}))
	if e != nil {
		t.Fatal(e)
	}
	c := newContext(httptest.NewRequest("GET", "/", nil), Route{}, nil)
	c.Request.Header.Set("X-Name", "Ada")
	c.scope = &requestScope{}
	c.configuration = app
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			got := model{ID: 7}
			if e := BindInto(c, &got, BindingOptions{Exclude: []string{"ID"}}); e != nil || got.Name != "Ada" || got.ID != 7 {
				t.Errorf("%+v %v", got, e)
			}
		}()
	}
	wg.Wait()
	if c.Request.Header.Get("X-Name") != "Ada" {
		t.Fatal("request mutated")
	}
}

func TestExtensionInvalidMediaDeclarations(t *testing.T) {
	type model struct{ Name string }
	f := func(context.Context, BodyBindingInput) (BindingResult[model], error) {
		return BindingResult[model]{}, nil
	}
	for _, tc := range []struct {
		media  string
		limits BodyDeserializerConfig
	}{{"bad", BodyDeserializerConfig{}}, {"application/*", BodyDeserializerConfig{}}, {"application/json; charset=utf-8", BodyDeserializerConfig{}}, {"multipart/form-data", BodyDeserializerConfig{}}, {"application/x-test", BodyDeserializerConfig{MaxBodyBytes: -1}}, {"application/x-test", BodyDeserializerConfig{MaxDepth: 257}}} {
		if _, e := New("/").ConfigureBinding(WithBodyDeserializer[model]("body", tc.media, tc.limits, f)); !errors.Is(e, ErrInvalidConfiguration) {
			t.Fatalf("%+v %v", tc, e)
		}
	}
	if _, e := New("/").ConfigureBinding(WithFieldNameConverter("names", nil)); !errors.Is(e, ErrInvalidBinding) {
		t.Fatal(e)
	}
	if _, e := New("/").ConfigureBinding(WithBindingConverter[string]("  ", func(context.Context, BindingValueInput) (string, error) { return "", nil })); !errors.Is(e, ErrInvalidBinding) {
		t.Fatal(e)
	}
}

func TestExtensionAbortAndNoFallback(t *testing.T) {
	type model struct{ Name string }
	for _, panicAbort := range []bool{false, true} {
		t.Run(fmt.Sprint(panicAbort), func(t *testing.T) {
			app, e := New("/").ConfigureBinding(WithModelBinder[model]("abort", func(context.Context, ModelBindingInput) (BindingResult[model], error) {
				if panicAbort {
					panic(http.ErrAbortHandler)
				}
				return BindingResult[model]{}, http.ErrAbortHandler
			}))
			if e != nil {
				t.Fatal(e)
			}
			c := bindingContext("Name=wire")
			c.configuration = app
			defer func() {
				if p := recover(); p != http.ErrAbortHandler {
					t.Fatalf("abort: %v", p)
				}
			}()
			Bind[model](c, BindingOptions{IgnoreErrors: true})
		})
	}
	app, e := New("/").ConfigureBinding(WithModelBinder[model]("declared", func(context.Context, ModelBindingInput) (BindingResult[model], error) {
		return BindingResult[model]{}, nil
	}))
	if e != nil {
		t.Fatal(e)
	}
	c := bindingContext("Name=wire")
	c.configuration = app
	if got, e := Bind[model](c); e != nil || got.Name != "" {
		t.Fatalf("fell back: %+v %v", got, e)
	}
}
func TestExtensionPointeeFallbackAndMissingMedia(t *testing.T) {
	type model struct{ N *int }
	calls := 0
	app, e := New("/").ConfigureBinding(WithBindingConverter[int]("int", func(context.Context, BindingValueInput) (int, error) { calls++; return 9, nil }))
	if e != nil {
		t.Fatal(e)
	}
	c := bindingContext("N=wire")
	c.configuration = app
	got, e := Bind[model](c)
	if e != nil || got.N == nil || *got.N != 9 || calls != 1 {
		t.Fatalf("%+v calls%d %v", got, calls, e)
	}
	app, e = app.ConfigureBinding(WithBodyDeserializer[model]("media", "application/x-model", BodyDeserializerConfig{}, func(context.Context, BodyBindingInput) (BindingResult[model], error) {
		t.Fatal("wrong type selected")
		return BindingResult[model]{}, nil
	}))
	if e != nil {
		t.Fatal(e)
	}
	c = newContext(httptest.NewRequest("POST", "/", strings.NewReader("data")), Route{}, nil)
	c.Request.Header.Set("Content-Type", "application/x-model")
	c.scope = &requestScope{}
	c.configuration = app
	if _, e = Bind[struct{ Name string }](c); e == nil || c.scope.bindingRead {
		t.Fatalf("missing schema consumed: %v", e)
	}
}

func FuzzBindingExtensions(f *testing.F) {
	f.Add(`{"Name":"value","ID":99}`, true)
	f.Add("Name=value&ID=99", false)
	f.Add(`{"Name":[1,2]}`, true)
	type model struct {
		ID   int
		Name string
	}
	app, e := New("/").ConfigureBinding(WithModelBinder[model]("model", func(_ context.Context, in ModelBindingInput) (BindingResult[model], error) {
		return BindingResult[model]{Value: model{ID: 99, Name: "candidate"}, Present: true}, nil
	}))
	if e != nil {
		f.Fatal(e)
	}
	app, e = app.Configure(WithConfig(BindingConfig{MaxFormBytes: 512, MaxQueryBytes: 512, MaxDepth: 8, MaxFields: 20, MaxCollectionElements: 20}), WithConfig(JSONConfig{MaxBodyBytes: 512, MaxDepth: 8}))
	if e != nil {
		f.Fatal(e)
	}
	f.Fuzz(func(t *testing.T, raw string, jsonBody bool) {
		if len(raw) > 512 {
			return
		}
		c := newContext(httptest.NewRequest("POST", "/", strings.NewReader(raw)), Route{}, nil)
		media := "application/x-www-form-urlencoded"
		if jsonBody {
			media = "application/json"
		}
		c.Request.Header.Set("Content-Type", media)
		c.scope = &requestScope{}
		c.configuration = app
		got := model{ID: 7, Name: "old"}
		e := BindInto(c, &got, BindingOptions{Exclude: []string{"ID"}})
		if got.ID != 7 || (e != nil && got.Name != "old") {
			t.Fatalf("guard/transaction: %+v %v", got, e)
		}
	})
}

func TestExtensionConversionErrorHasCanonicalField(t *testing.T) {
	app, e := New("/").ConfigureBinding(WithBindingConverter[int]("int", func(context.Context, BindingValueInput) (int, error) {
		return 0, &ExecutionError{Stage: StageHandler, Cause: errors.New("private")}
	}))
	if e != nil {
		t.Fatal(e)
	}
	c := bindingContext("Count=bad")
	c.configuration = app
	_, e = Bind[struct{ Count int }](c)
	var b *BindingError
	var x *ExecutionError
	if !errors.As(e, &b) || len(b.Fields) != 1 || b.Fields[0].Field != "Count" || !errors.As(e, &x) || x.Stage != StageBinding {
		t.Fatalf("%v %#v", e, b)
	}
}

func TestExtensionUploadConverterAtomicAndGuarded(t *testing.T) {
	type model struct{ File UploadedFile }
	calls := 0
	app, e := New("/").ConfigureBinding(WithBindingConverter[UploadedFile]("file", func(_ context.Context, in BindingValueInput) (UploadedFile, error) {
		calls++
		f, ok := in.Value.(UploadedFile)
		if !ok {
			t.Fatalf("file scalar: %T", in.Value)
		}
		return f, nil
	}))
	if e != nil {
		t.Fatal(e)
	}
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, _ := writer.CreateFormFile("File", "input.txt")
	io.WriteString(part, "content")
	writer.Close()
	c := newContext(httptest.NewRequest("POST", "/", &body), Route{}, nil)
	c.Request.Header.Set("Content-Type", writer.FormDataContentType())
	c.scope = &requestScope{}
	c.configuration = app
	defer New("/").finishRequest(c)
	got, e := Bind[model](c)
	if e != nil || got.File.Filename() != "input.txt" || calls != 1 {
		t.Fatalf("%+v %d %v", got, calls, e)
	}
	if _, e = Bind[model](c, BindingOptions{Exclude: []string{"File"}}); e != nil || calls != 1 {
		t.Fatalf("guarded callback %d %v", calls, e)
	}
}
