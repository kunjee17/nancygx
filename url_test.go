package nancygx

import (
	"errors"
	"testing"
)

func TestExpandPathGolden(t *testing.T) {
	for _, c := range [][3]string{{"/base/path/", "~/scripts/test.js", "/base/path/scripts/test.js"}, {"/base", "/scripts/test.js", "/scripts/test.js"}, {"", "~/scripts/test.js", "/scripts/test.js"}, {"/base", "~/café", "/base/caf%C3%A9"}, {"/base", "~/a%2Fb?q=%252F#café", "/base/a%2Fb?q=%252F#caf%C3%A9"}, {"/base", "../a", "../a"}, {"/base", "https://example.org/a%2Fb", "https://example.org/a%2Fb"}, {"/base", "", ""}} {
		got, err := ExpandPath(c[0], c[1])
		if err != nil || got != c[2] {
			t.Errorf("%q: %q %v", c[1], got, err)
		}
	}
}
func TestExpandPathRejectsUnsafeInput(t *testing.T) {
	for _, s := range []string{"%xx", "a\n", "~/../secret", "~/%2e%2e/secret", "~//host", "~/a%2f..%2fsecret", "~/a%5c..", "a?q=hello world", "a%00", "~/a%2F..%2Fsecret", "a?q=%0A", "a#%xx", "a?q=é"} {
		if _, err := ExpandPath("/base", s); !errors.Is(err, ErrInvalidURL) {
			t.Errorf("accepted %q", s)
		}
	}
	for _, s := range []string{"base", "//host", "/a?x", "/a#x", "/a/../b"} {
		if _, err := ExpandPath(s, "x"); !errors.Is(err, ErrInvalidURL) {
			t.Errorf("base %q", s)
		}
	}
}

func TestOpaqueURLPolicy(t *testing.T) {
	for _, input := range []string{`mailto:a b`, `mailto:café`, `http:a b`, `mailto:a<b`, `mailto:a>b`, `mailto:a"b`, `mailto:a\b`, "mailto:a\nb"} {
		if got, err := ExpandPath("", input); !errors.Is(err, ErrInvalidURL) || got != "" {
			t.Errorf("accepted %q: %q %v", input, got, err)
		}
	}
	for _, input := range []string{`mailto:a%20b`, `mailto:caf%C3%A9`, `urn:example:item`, `mailto:a%2520b`, `mailto:a%3Cb%3E`} {
		got, err := ExpandPath("", input)
		want := input
		if err != nil || got != want {
			t.Errorf("%q: %q %v", input, got, err)
		}
	}
}
