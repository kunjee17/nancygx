package components

import (
	"bytes"
	"testing"
)

func TestTemplComponentCompositionAndEscaping(t *testing.T) {
	var rendered bytes.Buffer
	if err := card(`<b>Hello</b>`, `javascript:void(0)`).Render(t.Context(), &rendered); err != nil {
		t.Fatal(err)
	}
	if got, want := rendered.String(), `<main><a href="about:invalid#TemplFailedSanitizationURL">&lt;b&gt;Hello&lt;/b&gt;</a></main>`; got != want {
		t.Errorf("rendered %q, want %q", got, want)
	}
}
