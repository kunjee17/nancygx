package support

import (
	"bytes"
	"embed"
	"errors"
	"fmt"
	"html/template"
	"strings"
	"testing"
)

//go:embed views/*
var views embed.FS

type card struct {
	Name string
	URL  string
}

func TestHTMLTemplateEmbeddedComposition(t *testing.T) {
	base, err := template.ParseFS(views, "views/layout.tmpl")
	if err != nil {
		t.Fatal(err)
	}
	page, err := base.Clone()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := page.ParseFS(views, "views/card.tmpl"); err != nil {
		t.Fatal(err)
	}

	var fallback bytes.Buffer
	if err := base.ExecuteTemplate(&fallback, "layout", nil); err != nil {
		t.Fatal(err)
	}
	if got, want := fallback.String(), `<main>fallback</main>`; got != want {
		t.Fatalf("base rendered %q, want %q", got, want)
	}

	var rendered bytes.Buffer
	model := card{Name: `<b>Hello</b>`, URL: `javascript:void(0)`}
	if err := page.ExecuteTemplate(&rendered, "layout", model); err != nil {
		t.Fatal(err)
	}
	if got, want := rendered.String(), `<main><a href="#ZgotmplZ">&lt;b&gt;Hello&lt;/b&gt;</a></main>`; got != want {
		t.Errorf("page rendered %q, want %q", got, want)
	}
}

func TestHTMLTemplateContextualEscaping(t *testing.T) {
	page := template.Must(template.New("page").Parse(`<a href="/search?q={{.}}" title="{{.}}">{{.}}</a><script>const value = {{.}};</script>`))
	value := `"</script>&`
	var rendered bytes.Buffer
	if err := page.Execute(&rendered, value); err != nil {
		t.Fatal(err)
	}
	got := rendered.String()
	for _, want := range []string{
		`href="/search?q=%22%3c%2fscript%3e%26"`,
		`title="&#34;&lt;/script&gt;&amp;"`,
		`>&#34;&lt;/script&gt;&amp;</a>`,
		`const value = "\"\u003c/script\u003e\u0026"`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("rendered %q, missing %q", got, want)
		}
	}
}

func TestHTMLTemplateParallelRequests(t *testing.T) {
	page := template.Must(template.ParseFS(views, "views/layout.tmpl", "views/card.tmpl"))
	const requests = 16
	start := make(chan struct{})
	done := make(chan struct{}, requests)
	for i := range requests {
		go func() {
			defer func() { done <- struct{}{} }()
			<-start
			model := card{Name: fmt.Sprintf("caller-%d", i), URL: fmt.Sprintf("/items/%d", i)}
			var rendered bytes.Buffer
			if err := page.ExecuteTemplate(&rendered, "layout", model); err != nil {
				t.Errorf("render request %d: %v", i, err)
				return
			}
			if got, want := rendered.String(), fmt.Sprintf(`<main><a href="/items/%d">caller-%d</a></main>`, i, i); got != want {
				t.Errorf("request %d rendered %q, want %q", i, got, want)
			}
		}()
	}
	close(start)
	for range requests {
		<-done
	}
}

func TestHTMLTemplateOutputErrors(t *testing.T) {
	t.Run("writer failure is returned", func(t *testing.T) {
		page := template.Must(template.New("page").Parse(`<p>{{.}}</p>`))
		if err := page.Execute(failingWriter{}, "name"); !errors.Is(err, errOutput) {
			t.Errorf("execute error = %v, want %v", err, errOutput)
		}
	})

	t.Run("execution error can leave partial output", func(t *testing.T) {
		page := template.Must(template.New("page").Option("missingkey=error").Parse(`<p>{{.name}}</p>`))
		var rendered bytes.Buffer
		if err := page.Execute(&rendered, map[string]string{}); err == nil {
			t.Fatal("execute succeeded with a missing key")
		}
		if got, want := rendered.String(), `<p>`; got != want {
			t.Errorf("partial output = %q, want %q", got, want)
		}
	})
}

var errOutput = errors.New("output failed")

type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) {
	return 0, errOutput
}
