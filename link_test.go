package nancygx

import (
	"errors"
	"testing"
)

func TestLinkHeaderGoldenAndValidation(t *testing.T) {
	p := Dictionary{"parameter": nil, "empty": ""}
	got, err := LinkHeader(Link{URI: "http://nancyfx.org/", Rel: "up", Params: p}, Link{URI: "/café", Rel: "http://www.iana.org/assignments/relation/ALTERNATE", Type: "application/json", Title: "a\\b\"c"})
	want := `<http://nancyfx.org/>; rel="up"; empty=""; parameter, </caf%C3%A9>; rel="ALTERNATE"; title="a\\b\"c"; type="application/json"`
	if err != nil || got != want {
		t.Fatalf("%q %v", got, err)
	}
	duplicate, e := LinkHeader(Link{URI: "/first", Rel: "ALTERNATE", Type: "application/json"}, Link{URI: "/first", Rel: "ALTERNATE", Type: "application/json"})
	if e != nil || duplicate != `</first>; rel="ALTERNATE"; type="application/json", </first>; rel="ALTERNATE"; type="application/json"` {
		t.Fatal(duplicate, e)
	}
	if _, e := LinkHeader(Link{URI: "/", Rel: "https://example.org/relation", Title: "café"}); e != nil {
		t.Fatal(e)
	}
	if len(p) != 2 {
		t.Fatal("mutated")
	}
	if s, e := LinkHeader(); s != "" || e != nil {
		t.Fatal(s, e)
	}
	for _, l := range []Link{{URI: "/", Rel: ""}, {URI: "%x", Rel: "up"}, {URI: "/", Rel: "up", Params: Dictionary{"REL": "x"}}, {URI: "/", Rel: "up", Params: Dictionary{"a": 1}}, {URI: "/", Rel: "up", Params: Dictionary{"A": "x", "a": "y"}}, {URI: "/", Rel: "up", Title: "x\n"}, {URI: "/", Rel: "up", Type: "bad"}} {
		if _, e := LinkHeader(l); !errors.Is(e, ErrInvalidLink) {
			t.Errorf("accepted %+v", l)
		}
	}
}

func TestOpaqueLinkPolicy(t *testing.T) {
	for _, input := range []string{`mailto:a b`, `mailto:café`, `http:a b`, `mailto:a<b`, `mailto:a>b`, `mailto:a"b`, `mailto:a\b`, "mailto:a\nb"} {
		if _, err := LinkHeader(Link{URI: "/", Rel: input}); !errors.Is(err, ErrInvalidLink) {
			t.Errorf("accepted relation %q", input)
		}
		if got, err := LinkHeader(Link{URI: input, Rel: "up"}); !errors.Is(err, ErrInvalidLink) || got != "" {
			t.Errorf("accepted %q: %q %v", input, got, err)
		}
	}
	for _, input := range []string{`mailto:a%20b`, `mailto:caf%C3%A9`, `urn:example:item`, `mailto:a%2520b`, `mailto:a%3Cb%3E`} {
		got, err := LinkHeader(Link{URI: input, Rel: "up"})
		if _, err := LinkHeader(Link{URI: "/", Rel: input}); err != nil {
			t.Errorf("rejected relation %q: %v", input, err)
		}
		want := input
		want = "<" + input + ">; rel=\"up\""
		if err != nil || got != want {
			t.Errorf("%q: %q %v", input, got, err)
		}
	}
}
