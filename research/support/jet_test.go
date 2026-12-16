package support

import (
	"bytes"
	"strings"
	"testing"

	"github.com/CloudyKit/jet/v6"
	"github.com/CloudyKit/jet/v6/loaders/embedfs"
)

func TestJetEmbeddedCompositionAndEscaping(t *testing.T) {
	set := jet.NewSet(embedfs.NewLoader("views", views))
	page, err := set.GetTemplate("card.jet")
	if err != nil {
		t.Fatal(err)
	}
	var rendered bytes.Buffer
	model := card{Name: `<b>Hello</b>`, URL: `javascript:void(0)`}
	if err := page.Execute(&rendered, nil, model); err != nil {
		t.Fatal(err)
	}
	got := strings.Join(strings.Fields(rendered.String()), " ")
	want := `<main><a href="javascript:void(0)">&lt;b&gt;Hello&lt;/b&gt;</a> </main>`
	if got != want {
		t.Errorf("rendered %q, want %q", got, want)
	}
}

func TestJetCacheAndDevelopmentMode(t *testing.T) {
	loader := jet.NewInMemLoader()
	loader.Set("page.jet", "first")
	production := jet.NewSet(loader)
	development := jet.NewSet(loader, jet.InDevelopmentMode())
	if got := renderJet(t, production); got != "first" {
		t.Fatalf("production rendered %q before update", got)
	}
	if got := renderJet(t, development); got != "first" {
		t.Fatalf("development rendered %q before update", got)
	}
	loader.Set("page.jet", "second")
	if got := renderJet(t, production); got != "first" {
		t.Errorf("production rendered %q after update, want first", got)
	}
	if got := renderJet(t, development); got != "second" {
		t.Errorf("development rendered %q after update, want second", got)
	}
}

func renderJet(t *testing.T, set *jet.Set) string {
	t.Helper()
	page, err := set.GetTemplate("page.jet")
	if err != nil {
		t.Fatal(err)
	}
	var rendered bytes.Buffer
	if err := page.Execute(&rendered, nil, nil); err != nil {
		t.Fatal(err)
	}
	return rendered.String()
}
